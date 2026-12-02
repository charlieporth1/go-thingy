package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/matst80/go-thingy/ha"
	"github.com/matst80/go-thingy/thingy"
)

var (
	deviceName      = flag.String("name", "Office", "name of remote Thingy:52 BLE peripheral")
	mqttBroker      = flag.String("mqtt", "tcp://10.10.3.12:1883", "address of the MQTT broker")
	mqttUser        = flag.String("mqtt-user", "", "MQTT username (falls back to MQTT_USER env var)")
	mqttPass        = flag.String("mqtt-pass", "", "MQTT password (falls back to MQTT_PASS env var)")
	clientID        = flag.String("client-id", "", "MQTT client ID (defaults to go-thingy-<name>)")
	discoveryPrefix = flag.String("discovery-prefix", "homeassistant", "Home Assistant MQTT discovery prefix")
	topicPrefix     = flag.String("topic-prefix", "go-thingy", "base MQTT topic prefix for state and availability")
	haStatusTopic   = flag.String("ha-status-topic", "homeassistant/status", "Home Assistant birth/LWT topic for discovery re-publishing")
	sensorsFlag     = flag.String("sensors", "all", "comma-separated sensors or groups to enable (all, environment, battery, ui, motion, sound, or individual names; prefix with - to exclude)")
	minInterval     = flag.Duration("min-interval", time.Second, "minimum publish interval for high-frequency motion and sound sensors")
	connectTimeout  = flag.Duration("connect-timeout", 60*time.Second, "BLE connection timeout per attempt")
	reconnect       = flag.Bool("reconnect", true, "automatically reconnect if the BLE connection drops")
	reconnectDelay  = flag.Duration("reconnect-delay", 5*time.Second, "delay between BLE reconnect attempts")
)

type bridgeState struct {
	mu               sync.RWMutex
	cfg              ha.DeviceConfig
	discoveryPayload []byte
	online           bool
}

func (b *bridgeState) setDiscovery(cfg ha.DeviceConfig, payload []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cfg = cfg
	b.discoveryPayload = payload
}

func (b *bridgeState) setOnline(online bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.online = online
}

func (b *bridgeState) publishDiscoveryAndAvailability(client mqtt.Client) {
	b.mu.RLock()
	cfg := b.cfg
	payload := b.discoveryPayload
	online := b.online
	b.mu.RUnlock()

	if len(payload) > 0 {
		token := client.Publish(cfg.DiscoveryTopic(), 1, true, payload)
		token.Wait()
		if token.Error() != nil {
			log.Printf("failed to publish HA discovery: %v", token.Error())
		}
	}

	avail := ha.PayloadOffline
	if online {
		avail = ha.PayloadOnline
	}
	token := client.Publish(cfg.AvailabilityTopic(), 1, true, avail)
	token.Wait()
	if token.Error() != nil {
		log.Printf("failed to publish availability (%s): %v", avail, token.Error())
	}
}

type throttler struct {
	interval time.Duration
	last     map[string]time.Time
}

func newThrottler(interval time.Duration) *throttler {
	return &throttler{
		interval: interval,
		last:     make(map[string]time.Time),
	}
}

func (th *throttler) allow(key string) bool {
	if th.interval <= 0 {
		return true
	}
	now := time.Now()
	if prev, ok := th.last[key]; ok && now.Sub(prev) < th.interval {
		return false
	}
	th.last[key] = now
	return true
}

func roundTo(val float32, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(float64(val)*pow) / pow
}

func publishJSON(client mqtt.Client, topic string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		log.Printf("failed to marshal JSON for %s: %v", topic, err)
		return
	}
	client.Publish(topic, 0, false, data)
}

func connectMQTT(cfg ha.DeviceConfig, state *bridgeState) (mqtt.Client, error) {
	cid := *clientID
	if cid == "" {
		cid = fmt.Sprintf("go-thingy-%s", ha.SanitizeID(*deviceName))
	}

	user := *mqttUser
	if user == "" {
		user = os.Getenv("MQTT_USER")
	}
	pass := *mqttPass
	if pass == "" {
		pass = os.Getenv("MQTT_PASS")
	}

	opts := mqtt.NewClientOptions().
		AddBroker(*mqttBroker).
		SetClientID(cid).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(5*time.Second).
		SetCleanSession(true).
		SetWill(cfg.AvailabilityTopic(), ha.PayloadOffline, 1, true)

	if user != "" {
		opts.SetUsername(user)
		opts.SetPassword(pass)
	}

	opts.SetOnConnectHandler(func(c mqtt.Client) {
		log.Printf("connected to MQTT broker %s", *mqttBroker)
		if *haStatusTopic != "" {
			tok := c.Subscribe(*haStatusTopic, 1, func(cl mqtt.Client, msg mqtt.Message) {
				if string(msg.Payload()) == ha.PayloadOnline {
					log.Printf("Home Assistant birth message received on %s; re-publishing discovery", *haStatusTopic)
					state.publishDiscoveryAndAvailability(cl)
				}
			})
			tok.Wait()
			if tok.Error() != nil {
				log.Printf("failed to subscribe to %s: %v", *haStatusTopic, tok.Error())
			}
		}
		state.publishDiscoveryAndAvailability(c)
	})

	opts.SetConnectionLostHandler(func(_ mqtt.Client, err error) {
		log.Printf("MQTT connection lost: %v", err)
	})

	client := mqtt.NewClient(opts)
	token := client.Connect()
	token.Wait()
	if token.Error() != nil {
		return nil, token.Error()
	}
	return client, nil
}

func enableSensors(t *thingy.Thingy, requested map[string]bool) map[string]bool {
	enabled := make(map[string]bool)

	tryEnable := func(key string, fn func() error) {
		if !requested[key] {
			return
		}
		if err := fn(); err != nil {
			log.Printf("warning: failed to enable %s sensor: %v", key, err)
			return
		}
		enabled[key] = true
	}

	// Environment Service
	tryEnable(ha.SensorTemperature, t.TemperatureEnable)
	tryEnable(ha.SensorPressure, t.PressureEnable)
	tryEnable(ha.SensorHumidity, t.HumidityEnable)
	tryEnable(ha.SensorGas, t.GasEnable)
	tryEnable(ha.SensorColor, t.ColorEnable)

	// Battery Service
	tryEnable(ha.SensorBattery, t.BatteryEnable)

	// User Interface Service
	tryEnable(ha.SensorButton, t.ButtonEnable)

	// Motion Service
	tryEnable(ha.SensorTap, t.TapEnable)
	tryEnable(ha.SensorOrientation, t.OrientationEnable)
	tryEnable(ha.SensorStepCounter, t.StepCounterEnable)
	tryEnable(ha.SensorHeading, t.HeadingEnable)
	tryEnable(ha.SensorEuler, t.EulerEnable)
	tryEnable(ha.SensorGravity, t.GravityEnable)
	tryEnable(ha.SensorRawMotion, t.RawDataEnable)
	tryEnable(ha.SensorQuaternion, t.QuaternionEnable)
	tryEnable(ha.SensorRotationMatrix, t.RotationMatrixEnable)

	// Sound Service
	tryEnable(ha.SensorSpeakerStatus, t.SpeakerStatusEnable)
	tryEnable(ha.SensorMicrophone, t.MicrophoneEnable)

	return enabled
}

func runSession(ctx context.Context, t *thingy.Thingy, mqttClient mqtt.Client, cfg ha.DeviceConfig, enabled map[string]bool) {
	th := newThrottler(*minInterval)

	// Publish initial readings where readable so HA entities aren't unknown on startup.
	if enabled[ha.SensorBattery] {
		if level, err := t.ReadBatteryLevel(); err == nil {
			publishJSON(mqttClient, cfg.StateTopic("battery"), map[string]any{"battery": level})
		}
	}
	if enabled[ha.SensorButton] {
		publishJSON(mqttClient, cfg.StateTopic("button"), map[string]any{"button": "OFF"})
	}

	for {
		select {
		case <-ctx.Done():
			return

		case <-t.Disconnected():
			log.Printf("Thingy:52 (%s) disconnected", *deviceName)
			return

		case temp, ok := <-t.TempNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic("temperature"), map[string]any{
				"temperature": roundTo(temp, 2),
			})

		case press, ok := <-t.PressNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic("pressure"), map[string]any{
				"pressure": roundTo(press, 2),
			})

		case humid, ok := <-t.HumidNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic("humidity"), map[string]any{
				"humidity": humid,
			})

		case gas, ok := <-t.GasNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic("gas"), map[string]any{
				"eco2": gas.ECO2,
				"tvoc": gas.TVOC,
			})

		case color, ok := <-t.ColorNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic("color"), map[string]any{
				"red":   color.Red,
				"green": color.Green,
				"blue":  color.Blue,
				"clear": color.Clear,
			})

		case battery, ok := <-t.BatteryNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic("battery"), map[string]any{
				"battery": battery,
			})

		case pressed, ok := <-t.BtnNotif:
			if !ok {
				return
			}
			state := "OFF"
			if pressed {
				state = "ON"
			}
			publishJSON(mqttClient, cfg.StateTopic("button"), map[string]any{
				"button": state,
			})

		case tap, ok := <-t.TapNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic("tap"), map[string]any{
				"direction": tap.Direction.String(),
				"count":     tap.Count,
			})

		case ori, ok := <-t.OrientationNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic("orientation"), map[string]any{
				"orientation": ori.String(),
			})

		case steps, ok := <-t.StepCounterNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic("step_counter"), map[string]any{
				"steps":   steps.Steps,
				"time_ms": steps.TimeMs,
			})

		case heading, ok := <-t.HeadingNotif:
			if !ok {
				return
			}
			if !th.allow("heading") {
				continue
			}
			publishJSON(mqttClient, cfg.StateTopic("heading"), map[string]any{
				"heading": roundTo(heading, 1),
			})

		case euler, ok := <-t.EulerNotif:
			if !ok {
				return
			}
			if !th.allow("euler") {
				continue
			}
			publishJSON(mqttClient, cfg.StateTopic("euler"), map[string]any{
				"roll":  roundTo(euler.Roll, 2),
				"pitch": roundTo(euler.Pitch, 2),
				"yaw":   roundTo(euler.Yaw, 2),
			})

		case grav, ok := <-t.GravityNotif:
			if !ok {
				return
			}
			if !th.allow("gravity") {
				continue
			}
			publishJSON(mqttClient, cfg.StateTopic("gravity"), map[string]any{
				"x": roundTo(grav.X, 3),
				"y": roundTo(grav.Y, 3),
				"z": roundTo(grav.Z, 3),
			})

		case raw, ok := <-t.RawMotionNotif:
			if !ok {
				return
			}
			if !th.allow("raw") {
				continue
			}
			publishJSON(mqttClient, cfg.StateTopic("raw"), map[string]any{
				"accel_x":   roundTo(raw.Accelerometer.X, 3),
				"accel_y":   roundTo(raw.Accelerometer.Y, 3),
				"accel_z":   roundTo(raw.Accelerometer.Z, 3),
				"gyro_x":    roundTo(raw.Gyroscope.X, 2),
				"gyro_y":    roundTo(raw.Gyroscope.Y, 2),
				"gyro_z":    roundTo(raw.Gyroscope.Z, 2),
				"compass_x": roundTo(raw.Compass.X, 2),
				"compass_y": roundTo(raw.Compass.Y, 2),
				"compass_z": roundTo(raw.Compass.Z, 2),
			})

		case quat, ok := <-t.QuaternionNotif:
			if !ok {
				return
			}
			if !th.allow("quaternion") {
				continue
			}
			publishJSON(mqttClient, cfg.StateTopic("quaternion"), map[string]any{
				"w": roundTo(quat.W, 4),
				"x": roundTo(quat.X, 4),
				"y": roundTo(quat.Y, 4),
				"z": roundTo(quat.Z, 4),
			})

		case mat, ok := <-t.RotationMatrixNotif:
			if !ok {
				return
			}
			if !th.allow("rotation_matrix") {
				continue
			}
			vals := make([]float64, 9)
			for i, v := range mat.Values {
				vals[i] = roundTo(v, 4)
			}
			publishJSON(mqttClient, cfg.StateTopic("rotation_matrix"), map[string]any{
				"summary": fmt.Sprintf("[%.2f, %.2f, %.2f]", vals[0], vals[4], vals[8]),
				"matrix":  vals,
			})

		case status, ok := <-t.SpeakerStatusNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic("speaker_status"), map[string]any{
				"status": status.String(),
			})

		case mic, ok := <-t.MicNotif:
			if !ok {
				return
			}
			if !th.allow("microphone") {
				continue
			}
			publishJSON(mqttClient, cfg.StateTopic("microphone"), map[string]any{
				"level": roundTo(mic.Level, 1),
			})
		}
	}
}

func main() {
	flag.Parse()

	requestedSensors, err := ha.ParseSensorSelection(*sensorsFlag)
	if err != nil {
		log.Fatalf("invalid --sensors flag: %v", err)
	}
	if len(requestedSensors) == 0 {
		log.Fatal("no sensors selected; check --sensors flag")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	state := &bridgeState{}
	var mqttClient mqtt.Client

	defer func() {
		if mqttClient != nil && mqttClient.IsConnected() {
			state.setOnline(false)
			state.publishDiscoveryAndAvailability(mqttClient)
			mqttClient.Disconnect(250)
		}
	}()

	for {
		log.Printf("scanning for Thingy:52 matching %q (timeout %s)...", *deviceName, *connectTimeout)
		connCtx, cancel := context.WithTimeout(ctx, *connectTimeout)
		t, err := thingy.NewWithContext(connCtx, *deviceName)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				log.Println("shutting down")
				return
			}
			if !*reconnect {
				log.Fatalf("can't connect to Thingy:52: %v", err)
			}
			log.Printf("failed to connect to Thingy:52: %v; retrying in %s", err, *reconnectDelay)
			select {
			case <-ctx.Done():
				return
			case <-time.After(*reconnectDelay):
				continue
			}
		}

		fwStr := ""
		if fw, err := t.ReadFirmwareVersion(); err == nil {
			fwStr = fw.String()
			log.Printf("connected to Thingy:52 %q (id=%s, fw=%s)", *deviceName, t.MAC(), fwStr)
		} else {
			log.Printf("connected to Thingy:52 %q (id=%s)", *deviceName, t.MAC())
		}

		cfg := ha.DeviceConfig{
			DiscoveryPrefix: *discoveryPrefix,
			TopicPrefix:     *topicPrefix,
			DeviceName:      *deviceName,
			MAC:             t.MAC(),
			FormattedMAC:    t.FormattedMAC(),
			FirmwareVersion: fwStr,
		}

		enabled := enableSensors(t, requestedSensors)
		if len(enabled) == 0 {
			log.Printf("warning: no sensors could be enabled on Thingy:52 %q", *deviceName)
		} else {
			log.Printf("enabled %d sensor characteristics on Thingy:52 %q", len(enabled), *deviceName)
		}

		payload, err := ha.BuildDeviceDiscoveryPayload(cfg, enabled)
		if err != nil {
			t.Disconnect()
			log.Fatalf("failed to build Home Assistant discovery payload: %v", err)
		}
		state.setDiscovery(cfg, payload)
		state.setOnline(true)

		if mqttClient == nil {
			mqttClient, err = connectMQTT(cfg, state)
			if err != nil {
				t.Disconnect()
				log.Fatalf("failed to connect to MQTT broker: %v", err)
			}
		} else {
			state.publishDiscoveryAndAvailability(mqttClient)
		}

		runSession(ctx, t, mqttClient, cfg, enabled)

		t.Disconnect()
		state.setOnline(false)
		if mqttClient != nil && mqttClient.IsConnected() {
			state.publishDiscoveryAndAvailability(mqttClient)
		}

		if ctx.Err() != nil || !*reconnect {
			log.Println("shutting down")
			return
		}

		log.Printf("reconnecting to Thingy:52 in %s...", *reconnectDelay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(*reconnectDelay):
		}
	}
}

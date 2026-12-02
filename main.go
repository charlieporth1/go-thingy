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
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/matst80/go-thingy/ha"
	"github.com/matst80/go-thingy/thingy"
)

func envString(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

func defaultMQTTBroker() string {
	if broker := strings.TrimSpace(os.Getenv("MQTT_BROKER")); broker != "" {
		return broker
	}
	if host := strings.TrimSpace(os.Getenv("MQTT_HOST")); host != "" {
		port := envString("MQTT_PORT", "1883")
		scheme := envString("MQTT_SCHEME", "tcp")
		return fmt.Sprintf("%s://%s:%s", scheme, host, port)
	}
	return "tcp://localhost:1883"
}

var (
	deviceName      = flag.String("name", envString("THINGY_NAME", ""), "name filter of remote Thingy:52 BLE peripheral (empty = auto-discover any Thingy:52)")
	suggestedArea   = flag.String("area", envString("THINGY_AREA", ""), "optional Home Assistant area name (e.g. Office, Living Room)")
	mqttBroker      = flag.String("mqtt", defaultMQTTBroker(), "address of the MQTT broker (or set MQTT_BROKER / MQTT_HOST + MQTT_PORT)")
	mqttUser        = flag.String("mqtt-user", envString("MQTT_USER", ""), "MQTT username (or set MQTT_USER)")
	mqttPass        = flag.String("mqtt-pass", envString("MQTT_PASS", ""), "MQTT password (or set MQTT_PASS)")
	clientID        = flag.String("client-id", envString("MQTT_CLIENT_ID", ""), "MQTT client ID (defaults to go-thingy-<node_id>)")
	discoveryPrefix = flag.String("discovery-prefix", envString("HA_DISCOVERY_PREFIX", "homeassistant"), "Home Assistant MQTT discovery prefix")
	topicPrefix     = flag.String("topic-prefix", envString("MQTT_TOPIC_PREFIX", "homeassistant"), "base MQTT topic prefix for state and availability")
	haStatusTopic   = flag.String("ha-status-topic", envString("HA_STATUS_TOPIC", "homeassistant/status"), "Home Assistant birth/LWT topic for discovery re-publishing")
	sensorsFlag     = flag.String("sensors", envString("THINGY_SENSORS", "all"), "comma-separated sensors or groups to enable (all, environment, battery, ui, motion, sound, or individual names; prefix with - to exclude)")
	minInterval     = flag.Duration("min-interval", envDuration("THINGY_MIN_INTERVAL", time.Second), "minimum publish interval for high-frequency motion and sound sensors")
	retainState     = flag.Bool("retain-state", envBool("THINGY_RETAIN_STATE", true), "retain MQTT state messages so Home Assistant restores values immediately on restart")
	connectTimeout  = flag.Duration("connect-timeout", envDuration("THINGY_CONNECT_TIMEOUT", 60*time.Second), "BLE connection timeout per attempt")
	reconnect       = flag.Bool("reconnect", envBool("THINGY_RECONNECT", true), "automatically reconnect if the BLE connection drops")
	reconnectDelay  = flag.Duration("reconnect-delay", envDuration("THINGY_RECONNECT_DELAY", 5*time.Second), "delay between BLE reconnect attempts")
)

type bridgeState struct {
	mu            sync.RWMutex
	cfg           ha.DeviceConfig
	discoveryMsgs []ha.DiscoveryMessage
	online        bool
}

func (b *bridgeState) setDiscovery(cfg ha.DeviceConfig, msgs []ha.DiscoveryMessage) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cfg = cfg
	b.discoveryMsgs = msgs
}

func (b *bridgeState) setOnline(online bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.online = online
}

func (b *bridgeState) publishDiscoveryAndAvailability(client mqtt.Client) {
	b.mu.RLock()
	cfg := b.cfg
	msgs := b.discoveryMsgs
	online := b.online
	b.mu.RUnlock()

	for _, m := range msgs {
		token := client.Publish(m.Topic, 1, true, m.Payload)
		token.Wait()
		if token.Error() != nil {
			log.Printf("failed to publish HA config to %s: %v", m.Topic, token.Error())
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

func publishJSON(client mqtt.Client, topic string, retained bool, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		log.Printf("failed to marshal JSON for %s: %v", topic, err)
		return
	}
	client.Publish(topic, 0, retained, data)
}

func connectMQTT(cfg ha.DeviceConfig, state *bridgeState) (mqtt.Client, error) {
	cid := strings.TrimSpace(*clientID)
	if cid == "" {
		cid = fmt.Sprintf("go-thingy-%s", cfg.NodeID())
	}

	opts := mqtt.NewClientOptions().
		AddBroker(*mqttBroker).
		SetClientID(cid).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(5*time.Second).
		SetCleanSession(true).
		SetWill(cfg.AvailabilityTopic(), ha.PayloadOffline, 1, true)

	if *mqttUser != "" {
		opts.SetUsername(*mqttUser)
		opts.SetPassword(*mqttPass)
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

func resolveDeviceName(t *thingy.Thingy, configured string) string {
	if name := strings.TrimSpace(configured); name != "" {
		return name
	}
	if name := strings.TrimSpace(t.Name()); name != "" {
		return name
	}
	if name, err := t.ReadDeviceName(); err == nil && name != "" {
		return name
	}
	return ha.DeviceModel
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
	retain := *retainState

	// Publish initial readings where readable so HA entities aren't unknown on startup.
	if enabled[ha.SensorBattery] {
		if level, err := t.ReadBatteryLevel(); err == nil {
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "battery"), retain, map[string]any{"battery": level})
		}
	}
	if enabled[ha.SensorButton] {
		publishJSON(mqttClient, cfg.StateTopic(ha.PlatformBinarySensor, "button"), retain, map[string]any{"button": "OFF"})
	}

	for {
		select {
		case <-ctx.Done():
			return

		case <-t.Disconnected():
			log.Printf("Thingy:52 %q disconnected", cfg.DeviceName)
			return

		case temp, ok := <-t.TempNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "temperature"), retain, map[string]any{
				"temperature": roundTo(temp, 2),
			})

		case press, ok := <-t.PressNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "pressure"), retain, map[string]any{
				"pressure": roundTo(press, 2),
			})

		case humid, ok := <-t.HumidNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "humidity"), retain, map[string]any{
				"humidity": humid,
			})

		case gas, ok := <-t.GasNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "gas"), retain, map[string]any{
				"eco2": gas.ECO2,
				"tvoc": gas.TVOC,
			})

		case color, ok := <-t.ColorNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "color"), retain, map[string]any{
				"red":   color.Red,
				"green": color.Green,
				"blue":  color.Blue,
				"clear": color.Clear,
			})

		case battery, ok := <-t.BatteryNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "battery"), retain, map[string]any{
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
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformBinarySensor, "button"), retain, map[string]any{
				"button": state,
			})

		case tap, ok := <-t.TapNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "tap"), retain, map[string]any{
				"direction": tap.Direction.String(),
				"count":     tap.Count,
			})

		case ori, ok := <-t.OrientationNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "orientation"), retain, map[string]any{
				"orientation": ori.String(),
			})

		case steps, ok := <-t.StepCounterNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "step_counter"), retain, map[string]any{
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
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "heading"), retain, map[string]any{
				"heading": roundTo(heading, 1),
			})

		case euler, ok := <-t.EulerNotif:
			if !ok {
				return
			}
			if !th.allow("euler") {
				continue
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "euler"), retain, map[string]any{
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
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "gravity"), retain, map[string]any{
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
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "raw"), retain, map[string]any{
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
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "quaternion"), retain, map[string]any{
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
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "rotation_matrix"), retain, map[string]any{
				"summary": fmt.Sprintf("[%.2f, %.2f, %.2f]", vals[0], vals[4], vals[8]),
				"matrix":  vals,
			})

		case status, ok := <-t.SpeakerStatusNotif:
			if !ok {
				return
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "speaker_status"), retain, map[string]any{
				"status": status.String(),
			})

		case mic, ok := <-t.MicNotif:
			if !ok {
				return
			}
			if !th.allow("microphone") {
				continue
			}
			publishJSON(mqttClient, cfg.StateTopic(ha.PlatformSensor, "microphone"), retain, map[string]any{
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
		if strings.TrimSpace(*deviceName) == "" {
			log.Printf("auto-discovering nearby Thingy:52 over BLE (timeout %s)...", *connectTimeout)
		} else {
			log.Printf("scanning for Thingy:52 matching %q (timeout %s)...", *deviceName, *connectTimeout)
		}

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

		resolvedName := resolveDeviceName(t, *deviceName)
		fwStr := ""
		if fw, err := t.ReadFirmwareVersion(); err == nil {
			fwStr = fw.String()
			log.Printf("connected to Thingy:52 %q (id=%s, fw=%s)", resolvedName, t.MAC(), fwStr)
		} else {
			log.Printf("connected to Thingy:52 %q (id=%s)", resolvedName, t.MAC())
		}

		cfg := ha.DeviceConfig{
			DiscoveryPrefix: *discoveryPrefix,
			TopicPrefix:     *topicPrefix,
			DeviceName:      resolvedName,
			SuggestedArea:   *suggestedArea,
			MAC:             t.MAC(),
			FormattedMAC:    t.FormattedMAC(),
			FirmwareVersion: fwStr,
		}

		enabled := enableSensors(t, requestedSensors)
		if len(enabled) == 0 {
			log.Printf("warning: no sensors could be enabled on Thingy:52 %q", resolvedName)
		} else {
			log.Printf("enabled %d sensor characteristics on Thingy:52 %q", len(enabled), resolvedName)
		}

		msgs, err := ha.BuildEntityDiscoveryMessages(cfg, enabled)
		if err != nil {
			t.Disconnect()
			log.Fatalf("failed to build Home Assistant MQTT configs: %v", err)
		}
		state.setDiscovery(cfg, msgs)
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

package main

import (
	"context"
	"flag"
	"fmt"
	"log"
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
	deviceName     = flag.String("name", envString("THINGY_NAME", ""), "name filter of remote Thingy:52 BLE peripheral (empty = auto-discover any Thingy:52)")
	suggestedArea  = flag.String("area", envString("THINGY_AREA", ""), "optional Home Assistant area name (e.g. Office, Living Room)")
	mqttBroker     = flag.String("mqtt", defaultMQTTBroker(), "address of the MQTT broker (or set MQTT_BROKER / MQTT_HOST + MQTT_PORT)")
	mqttUser       = flag.String("mqtt-user", envString("MQTT_USER", ""), "MQTT username (or set MQTT_USER)")
	mqttPass       = flag.String("mqtt-pass", envString("MQTT_PASS", ""), "MQTT password (or set MQTT_PASS)")
	clientID       = flag.String("client-id", envString("MQTT_CLIENT_ID", ""), "MQTT client ID (defaults to go-thingy-<node_id>)")
	topicPrefix    = flag.String("topic-prefix", envString("MQTT_TOPIC_PREFIX", "homeassistant"), "base MQTT topic prefix (default: homeassistant)")
	haStatusTopic  = flag.String("ha-status-topic", envString("HA_STATUS_TOPIC", "homeassistant/status"), "Home Assistant birth/LWT topic for /config re-publishing")
	sensorsFlag    = flag.String("sensors", envString("THINGY_SENSORS", "all"), "comma-separated sensors or groups to enable (all, environment, battery, ui, motion, sound, or individual names; prefix with - to exclude)")
	minInterval    = flag.Duration("min-interval", envDuration("THINGY_MIN_INTERVAL", time.Second), "minimum publish interval for high-frequency motion and sound sensors")
	retainState    = flag.Bool("retain-state", envBool("THINGY_RETAIN_STATE", true), "retain MQTT sensor values on the broker")
	connectTimeout = flag.Duration("connect-timeout", envDuration("THINGY_CONNECT_TIMEOUT", 60*time.Second), "BLE connection timeout per attempt")
	reconnect      = flag.Bool("reconnect", envBool("THINGY_RECONNECT", true), "automatically reconnect if the BLE connection drops")
	reconnectDelay = flag.Duration("reconnect-delay", envDuration("THINGY_RECONNECT_DELAY", 5*time.Second), "delay between BLE reconnect attempts")
)

type bridgeState struct {
	mu            sync.RWMutex
	cfg           ha.DeviceConfig
	discoveryMsgs []ha.DiscoveryMessage
	online        bool
}

func (b *bridgeState) setConfig(cfg ha.DeviceConfig, msgs []ha.DiscoveryMessage) {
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

func (b *bridgeState) publishStatus(client mqtt.Client) {
	b.mu.RLock()
	cfg := b.cfg
	msgs := b.discoveryMsgs
	online := b.online
	b.mu.RUnlock()

	// Clear any legacy retained device-level discovery topic that could conflict with per-entity unique_ids.
	legacyDeviceTopic := fmt.Sprintf("%s/device/%s/config", strings.Trim(cfg.TopicPrefix, "/"), cfg.NodeID())
	if legacyDeviceTopic != "/device//config" {
		client.Publish(legacyDeviceTopic, 1, true, "")
	}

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

	if online {
		client.Publish(cfg.ModelTopic(), 0, true, ha.DeviceModel)
		if cfg.FirmwareVersion != "" {
			client.Publish(cfg.FirmwareTopic(), 0, true, cfg.FirmwareVersion)
		}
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

func publishPlain(client mqtt.Client, topic string, retained bool, value string) {
	client.Publish(topic, 0, retained, value)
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
					log.Printf("Home Assistant birth message received on %s; re-publishing /config topics", *haStatusTopic)
					state.publishStatus(cl)
				}
			})
			tok.Wait()
			if tok.Error() != nil {
				log.Printf("failed to subscribe to %s: %v", *haStatusTopic, tok.Error())
			}
		}
		state.publishStatus(c)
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
		// Small pacing delay between BLE CCCD writes prevents nRF52832 SoftDevice
		// from dropping concurrent sensor timer starts (e.g. HTS221 temp/humidity).
		time.Sleep(50 * time.Millisecond)
	}

	// Environment Service
	if requested[ha.SensorTemperature] || requested[ha.SensorPressure] || requested[ha.SensorHumidity] {
		if err := t.EnsureEnvironmentConfig(); err != nil {
			log.Printf("warning: failed to verify environment config: %v", err)
		}
	}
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

	pubSensor := func(key, value string) {
		publishPlain(mqttClient, cfg.StateTopic(ha.PlatformSensor, key), retain, value)
	}
	pubBinary := func(key, value string) {
		publishPlain(mqttClient, cfg.StateTopic(ha.PlatformBinarySensor, key), retain, value)
	}

	// Publish initial readings/defaults so HA entities and MQTT /state topics are populated immediately on startup.
	if enabled[ha.SensorBattery] {
		if level, err := t.ReadBatteryLevel(); err == nil {
			pubSensor("battery", strconv.FormatUint(uint64(level), 10))
		}
	}
	if enabled[ha.SensorButton] {
		pubBinary("button", "OFF")
	}
	if enabled[ha.SensorTap] {
		pubSensor("tap_direction", "unknown")
		pubSensor("tap_count", "0")
	}
	if enabled[ha.SensorOrientation] {
		pubSensor("orientation", "unknown")
	}
	if enabled[ha.SensorStepCounter] {
		pubSensor("steps", "0")
		pubSensor("step_time", "0")
	}
	if enabled[ha.SensorSpeakerStatus] {
		pubSensor("speaker_status", "finished")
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
			pubSensor("temperature", fmt.Sprintf("%.2f", temp))

		case press, ok := <-t.PressNotif:
			if !ok {
				return
			}
			pubSensor("pressure", fmt.Sprintf("%.2f", press))

		case humid, ok := <-t.HumidNotif:
			if !ok {
				return
			}
			pubSensor("humidity", strconv.FormatUint(uint64(humid), 10))

		case gas, ok := <-t.GasNotif:
			if !ok {
				return
			}
			pubSensor("eco2", strconv.FormatUint(uint64(gas.ECO2), 10))
			pubSensor("tvoc", strconv.FormatUint(uint64(gas.TVOC), 10))

		case color, ok := <-t.ColorNotif:
			if !ok {
				return
			}
			pubSensor("color_red", strconv.FormatUint(uint64(color.Red), 10))
			pubSensor("color_green", strconv.FormatUint(uint64(color.Green), 10))
			pubSensor("color_blue", strconv.FormatUint(uint64(color.Blue), 10))
			pubSensor("color_clear", strconv.FormatUint(uint64(color.Clear), 10))

		case battery, ok := <-t.BatteryNotif:
			if !ok {
				return
			}
			pubSensor("battery", strconv.FormatUint(uint64(battery), 10))

		case pressed, ok := <-t.BtnNotif:
			if !ok {
				return
			}
			if pressed {
				pubBinary("button", "ON")
			} else {
				pubBinary("button", "OFF")
			}

		case tap, ok := <-t.TapNotif:
			if !ok {
				return
			}
			pubSensor("tap_direction", tap.Direction.String())
			pubSensor("tap_count", strconv.FormatUint(uint64(tap.Count), 10))

		case ori, ok := <-t.OrientationNotif:
			if !ok {
				return
			}
			pubSensor("orientation", ori.String())

		case steps, ok := <-t.StepCounterNotif:
			if !ok {
				return
			}
			pubSensor("steps", strconv.FormatUint(uint64(steps.Steps), 10))
			pubSensor("step_time", strconv.FormatUint(uint64(steps.TimeMs), 10))

		case heading, ok := <-t.HeadingNotif:
			if !ok {
				return
			}
			if !th.allow("heading") {
				continue
			}
			pubSensor("heading", fmt.Sprintf("%.1f", heading))

		case euler, ok := <-t.EulerNotif:
			if !ok {
				return
			}
			if !th.allow("euler") {
				continue
			}
			pubSensor("euler_roll", fmt.Sprintf("%.2f", euler.Roll))
			pubSensor("euler_pitch", fmt.Sprintf("%.2f", euler.Pitch))
			pubSensor("euler_yaw", fmt.Sprintf("%.2f", euler.Yaw))

		case grav, ok := <-t.GravityNotif:
			if !ok {
				return
			}
			if !th.allow("gravity") {
				continue
			}
			pubSensor("gravity_x", fmt.Sprintf("%.3f", grav.X))
			pubSensor("gravity_y", fmt.Sprintf("%.3f", grav.Y))
			pubSensor("gravity_z", fmt.Sprintf("%.3f", grav.Z))

		case raw, ok := <-t.RawMotionNotif:
			if !ok {
				return
			}
			if !th.allow("raw") {
				continue
			}
			pubSensor("accel_x", fmt.Sprintf("%.3f", raw.Accelerometer.X))
			pubSensor("accel_y", fmt.Sprintf("%.3f", raw.Accelerometer.Y))
			pubSensor("accel_z", fmt.Sprintf("%.3f", raw.Accelerometer.Z))
			pubSensor("gyro_x", fmt.Sprintf("%.2f", raw.Gyroscope.X))
			pubSensor("gyro_y", fmt.Sprintf("%.2f", raw.Gyroscope.Y))
			pubSensor("gyro_z", fmt.Sprintf("%.2f", raw.Gyroscope.Z))
			pubSensor("compass_x", fmt.Sprintf("%.2f", raw.Compass.X))
			pubSensor("compass_y", fmt.Sprintf("%.2f", raw.Compass.Y))
			pubSensor("compass_z", fmt.Sprintf("%.2f", raw.Compass.Z))

		case quat, ok := <-t.QuaternionNotif:
			if !ok {
				return
			}
			if !th.allow("quaternion") {
				continue
			}
			pubSensor("quaternion_w", fmt.Sprintf("%.4f", quat.W))
			pubSensor("quaternion_x", fmt.Sprintf("%.4f", quat.X))
			pubSensor("quaternion_y", fmt.Sprintf("%.4f", quat.Y))
			pubSensor("quaternion_z", fmt.Sprintf("%.4f", quat.Z))

		case mat, ok := <-t.RotationMatrixNotif:
			if !ok {
				return
			}
			if !th.allow("rotation_matrix") {
				continue
			}
			parts := make([]string, 9)
			for i, v := range mat.Values {
				parts[i] = fmt.Sprintf("%.4f", v)
			}
			pubSensor("rotation_matrix", strings.Join(parts, ","))

		case status, ok := <-t.SpeakerStatusNotif:
			if !ok {
				return
			}
			pubSensor("speaker_status", status.String())

		case mic, ok := <-t.MicNotif:
			if !ok {
				return
			}
			if !th.allow("microphone") {
				continue
			}
			pubSensor("microphone_level", fmt.Sprintf("%.1f", mic.Level))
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
			state.publishStatus(mqttClient)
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
			log.Fatalf("failed to build Home Assistant /config messages: %v", err)
		}

		state.setConfig(cfg, msgs)
		state.setOnline(true)

		if mqttClient == nil {
			mqttClient, err = connectMQTT(cfg, state)
			if err != nil {
				t.Disconnect()
				log.Fatalf("failed to connect to MQTT broker: %v", err)
			}
		} else {
			state.publishStatus(mqttClient)
		}

		runSession(ctx, t, mqttClient, cfg, enabled)

		t.Disconnect()
		state.setOnline(false)
		if mqttClient != nil && mqttClient.IsConnected() {
			state.publishStatus(mqttClient)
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

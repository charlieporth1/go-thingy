package ha

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseSensorSelection(t *testing.T) {
	all, err := ParseSensorSelection("all")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(all) != len(AllSensors) {
		t.Fatalf("got %d sensors, want %d", len(all), len(AllSensors))
	}

	sub, err := ParseSensorSelection("all,-microphone,-raw")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sub[SensorMicrophone] || sub[SensorRawMotion] {
		t.Fatal("excluded sensors should not be enabled")
	}
	if !sub[SensorTemperature] || !sub[SensorBattery] {
		t.Fatal("non-excluded sensors should remain enabled")
	}

	envOnly, err := ParseSensorSelection("environment,battery")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(envOnly) != 6 || !envOnly[SensorColor] || !envOnly[SensorBattery] {
		t.Fatalf("unexpected environment+battery set: %+v", envOnly)
	}

	if _, err := ParseSensorSelection("invalid_sensor"); err == nil {
		t.Fatal("expected error for unknown sensor name")
	}
}

func TestBuildEntityDiscoveryMessages(t *testing.T) {
	enabled, err := ParseSensorSelection("all")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cfg := DeviceConfig{
		DiscoveryPrefix: "homeassistant",
		TopicPrefix:     "homeassistant",
		DeviceName:      "Living Room Thingy",
		SuggestedArea:   "Living Room",
		MAC:             "aabbccddeeff",
		FormattedMAC:    "aa:bb:cc:dd:ee:ff",
		FirmwareVersion: "2.2.0",
	}

	if got := cfg.AvailabilityTopic(); got != "homeassistant/sensor/thingy_aabbccddeeff/availability" {
		t.Fatalf("availability topic: got %q", got)
	}
	if got := cfg.StateTopic(PlatformSensor, "temperature"); got != "homeassistant/sensor/thingy_aabbccddeeff/temperature/state" {
		t.Fatalf("state topic: got %q", got)
	}
	if got := cfg.StateTopic(PlatformBinarySensor, "button"); got != "homeassistant/binary_sensor/thingy_aabbccddeeff/button/state" {
		t.Fatalf("button state topic: got %q", got)
	}

	msgs, err := BuildEntityDiscoveryMessages(cfg, enabled)
	if err != nil {
		t.Fatalf("BuildEntityDiscoveryMessages failed: %v", err)
	}

	byTopic := make(map[string]map[string]any, len(msgs))
	for _, m := range msgs {
		if strings.Contains(m.Topic, "/device/") {
			t.Fatalf("must not use device discovery topic: %s", m.Topic)
		}
		if strings.Contains(string(m.Payload), `"object_id"`) {
			t.Fatalf("payload for %s must not contain deprecated object_id", m.Topic)
		}
		var parsed map[string]any
		if err := json.Unmarshal(m.Payload, &parsed); err != nil {
			t.Fatalf("invalid JSON for %s: %v", m.Topic, err)
		}
		byTopic[m.Topic] = parsed
	}

	// Verify TVOC entity on regular homeassistant/sensor/.../config topic
	tvocTopic := "homeassistant/sensor/thingy_aabbccddeeff/tvoc/config"
	tvoc, ok := byTopic[tvocTopic]
	if !ok {
		t.Fatalf("missing %s", tvocTopic)
	}
	if tvoc["device_class"] != "volatile_organic_compounds_parts" ||
		tvoc["unit_of_measurement"] != "ppb" ||
		tvoc["value_template"] != "{{ value_json.tvoc }}" ||
		tvoc["state_topic"] != "homeassistant/sensor/thingy_aabbccddeeff/gas/state" {
		t.Fatalf("unexpected tvoc config: %+v", tvoc)
	}

	// Verify device metadata (model: Thingy:52, model_id, manufacturer, suggested_area)
	dev, ok := tvoc["device"].(map[string]any)
	if !ok {
		t.Fatal("missing device block")
	}
	if dev["manufacturer"] != "Nordic Semiconductor" ||
		dev["model"] != "Thingy:52" ||
		dev["model_id"] != "PCA20020" ||
		dev["sw_version"] != "2.2.0" ||
		dev["suggested_area"] != "Living Room" {
		t.Fatalf("unexpected device metadata: %+v", dev)
	}

	// Verify origin block
	origin, ok := tvoc["origin"].(map[string]any)
	if !ok || origin["name"] != AppName {
		t.Fatalf("missing or invalid origin block: %+v", origin)
	}

	// Verify pressure
	pressTopic := "homeassistant/sensor/thingy_aabbccddeeff/pressure/config"
	pressure, ok := byTopic[pressTopic]
	if !ok || pressure["device_class"] != "atmospheric_pressure" || pressure["state_class"] != "measurement" {
		t.Fatalf("unexpected pressure config: %+v", pressure)
	}

	// Verify button on regular homeassistant/binary_sensor/.../config topic
	btnTopic := "homeassistant/binary_sensor/thingy_aabbccddeeff/button/config"
	btn, ok := byTopic[btnTopic]
	if !ok || btn["payload_on"] != "ON" || btn["payload_off"] != "OFF" || btn["state_topic"] != "homeassistant/binary_sensor/thingy_aabbccddeeff/button/state" {
		t.Fatalf("unexpected button config: %+v", btn)
	}

	// Verify all expected entity topics exist
	expectedSensorKeys := []string{
		"temperature", "pressure", "humidity", "eco2", "tvoc",
		"color_red", "color_green", "color_blue", "color_clear",
		"battery",
		"tap_direction", "tap_count", "orientation", "steps", "step_time",
		"heading", "euler_roll", "euler_pitch", "euler_yaw",
		"gravity_x", "gravity_y", "gravity_z",
		"accel_x", "accel_y", "accel_z",
		"gyro_x", "gyro_y", "gyro_z",
		"compass_x", "compass_y", "compass_z",
		"quaternion_w", "quaternion_x", "quaternion_y", "quaternion_z",
		"rotation_matrix",
		"speaker_status", "microphone_level",
	}
	for _, k := range expectedSensorKeys {
		topic := cfg.EntityDiscoveryTopic(PlatformSensor, k)
		if _, exists := byTopic[topic]; !exists {
			t.Errorf("expected sensor discovery topic %q missing", topic)
		}
	}
	if _, exists := byTopic[btnTopic]; !exists {
		t.Errorf("expected binary_sensor discovery topic %q missing", btnTopic)
	}
}

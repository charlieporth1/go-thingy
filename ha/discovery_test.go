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

func TestBuildDeviceDiscoveryPayload(t *testing.T) {
	enabled, err := ParseSensorSelection("all")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cfg := DeviceConfig{
		DiscoveryPrefix: "homeassistant",
		TopicPrefix:     "go-thingy",
		DeviceName:      "Living Room Thingy",
		SuggestedArea:   "Living Room",
		MAC:             "aabbccddeeff",
		FormattedMAC:    "aa:bb:cc:dd:ee:ff",
		FirmwareVersion: "2.2.0",
	}

	if got := cfg.DiscoveryTopic(); got != "homeassistant/device/thingy_aabbccddeeff/config" {
		t.Fatalf("discovery topic: got %q", got)
	}
	if got := cfg.AvailabilityTopic(); got != "go-thingy/thingy_aabbccddeeff/availability" {
		t.Fatalf("availability topic: got %q", got)
	}

	raw, err := BuildDeviceDiscoveryPayload(cfg, enabled)
	if err != nil {
		t.Fatalf("BuildDeviceDiscoveryPayload failed: %v", err)
	}

	// Ensure deprecated object_id is never emitted (removed in HA 2026.4).
	if strings.Contains(string(raw), `"object_id"`) {
		t.Fatal("discovery payload must not contain deprecated object_id")
	}

	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if parsed["avty_t"] != "go-thingy/thingy_aabbccddeeff/availability" {
		t.Fatalf("unexpected avty_t: %v", parsed["avty_t"])
	}
	if parsed["pl_avail"] != "online" || parsed["pl_not_avail"] != "offline" {
		t.Fatalf("unexpected availability payloads: %v / %v", parsed["pl_avail"], parsed["pl_not_avail"])
	}

	dev, ok := parsed["dev"].(map[string]any)
	if !ok {
		t.Fatal("missing dev block")
	}
	if dev["manufacturer"] != "Nordic Semiconductor" ||
		dev["model"] != "Thingy:52" ||
		dev["model_id"] != "PCA20020" ||
		dev["sw_version"] != "2.2.0" ||
		dev["suggested_area"] != "Living Room" {
		t.Fatalf("unexpected dev metadata: %+v", dev)
	}

	origin, ok := parsed["o"].(map[string]any)
	if !ok || origin["name"] != AppName {
		t.Fatalf("missing or invalid origin block: %+v", origin)
	}

	cmps, ok := parsed["cmps"].(map[string]any)
	if !ok {
		t.Fatal("missing cmps block")
	}

	// Check key sensors & HA 2025/2026 schema compliance
	tvoc, ok := cmps["tvoc"].(map[string]any)
	if !ok {
		t.Fatal("missing tvoc component")
	}
	if tvoc["dev_cla"] != "volatile_organic_compounds_parts" || tvoc["unit_of_meas"] != "ppb" || tvoc["val_tpl"] != "{{ value_json.tvoc }}" {
		t.Fatalf("unexpected tvoc config: %+v", tvoc)
	}

	pressure, ok := cmps["pressure"].(map[string]any)
	if !ok || pressure["dev_cla"] != "atmospheric_pressure" || pressure["stat_cla"] != "measurement" {
		t.Fatalf("unexpected pressure config: %+v", pressure)
	}

	btn, ok := cmps["button"].(map[string]any)
	if !ok || btn["p"] != "binary_sensor" || btn["pl_on"] != "ON" || btn["pl_off"] != "OFF" {
		t.Fatalf("unexpected button config: %+v", btn)
	}

	steps, ok := cmps["steps"].(map[string]any)
	if !ok || steps["stat_cla"] != "total_increasing" {
		t.Fatalf("unexpected steps config: %+v", steps)
	}

	// Verify all expected components exist
	expectedKeys := []string{
		"temperature", "pressure", "humidity", "eco2", "tvoc",
		"color_red", "color_green", "color_blue", "color_clear",
		"battery", "button",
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
	for _, k := range expectedKeys {
		if _, exists := cmps[k]; !exists {
			t.Errorf("expected component %q missing from cmps", k)
		}
	}
}

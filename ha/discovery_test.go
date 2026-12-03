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

func TestDeviceTopicsAndConfigs(t *testing.T) {
	enabled, err := ParseSensorSelection("all")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cfg := DeviceConfig{
		TopicPrefix:     "homeassistant",
		DeviceName:      "Office",
		SuggestedArea:   "Office",
		MAC:             "aabbccddeeff",
		FormattedMAC:    "aa:bb:cc:dd:ee:ff",
		FirmwareVersion: "2.2.0",
	}

	if got := cfg.StateTopic(PlatformSensor, "temperature"); got != "homeassistant/sensor/Office/temperature/state" {
		t.Fatalf("state topic: got %q", got)
	}
	if got := cfg.ConfigTopic(PlatformSensor, "temperature"); got != "homeassistant/sensor/Office/temperature/config" {
		t.Fatalf("config topic: got %q", got)
	}
	if got := cfg.StateTopic(PlatformBinarySensor, "button"); got != "homeassistant/binary_sensor/Office/button/state" {
		t.Fatalf("button state topic: got %q", got)
	}
	if got := cfg.ConfigTopic(PlatformBinarySensor, "button"); got != "homeassistant/binary_sensor/Office/button/config" {
		t.Fatalf("button config topic: got %q", got)
	}
	if got := cfg.AvailabilityTopic(); got != "homeassistant/sensor/Office/availability" {
		t.Fatalf("availability topic: got %q", got)
	}

	msgs, err := BuildEntityDiscoveryMessages(cfg, enabled)
	if err != nil {
		t.Fatalf("BuildEntityDiscoveryMessages failed: %v", err)
	}

	byTopic := make(map[string]map[string]any, len(msgs))
	for _, m := range msgs {
		if !strings.HasSuffix(m.Topic, "/config") {
			t.Fatalf("expected /config suffix on %s", m.Topic)
		}
		if strings.Contains(m.Topic, "/device/") {
			t.Fatalf("must not use /device/ topic: %s", m.Topic)
		}
		if strings.Contains(string(m.Payload), `"object_id"`) {
			t.Fatalf("payload for %s must not contain deprecated object_id", m.Topic)
		}
		if strings.Contains(string(m.Payload), `"value_template"`) {
			t.Fatalf("payload for %s must not use value_template (state topics are raw values)", m.Topic)
		}
		var parsed map[string]any
		if err := json.Unmarshal(m.Payload, &parsed); err != nil {
			t.Fatalf("invalid JSON for %s: %v", m.Topic, err)
		}
		byTopic[m.Topic] = parsed
	}

	tempCfg, ok := byTopic["homeassistant/sensor/Office/temperature/config"]
	if !ok {
		t.Fatal("missing temperature /config")
	}
	if tempCfg["state_topic"] != "homeassistant/sensor/Office/temperature/state" ||
		tempCfg["device_class"] != "temperature" ||
		tempCfg["state_class"] != "measurement" ||
		tempCfg["unit_of_measurement"] != "°C" {
		t.Fatalf("unexpected temperature config: %+v", tempCfg)
	}

	humidCfg, ok := byTopic["homeassistant/sensor/Office/humidity/config"]
	if !ok {
		t.Fatal("missing humidity /config")
	}
	if humidCfg["state_topic"] != "homeassistant/sensor/Office/humidity/state" ||
		humidCfg["device_class"] != "humidity" ||
		humidCfg["state_class"] != "measurement" ||
		humidCfg["unit_of_measurement"] != "%" {
		t.Fatalf("unexpected humidity config: %+v", humidCfg)
	}

	dev, ok := tempCfg["device"].(map[string]any)
	if !ok || dev["model"] != "Thingy:52" || dev["model_id"] != "PCA20020" || dev["manufacturer"] != "Nordic Semiconductor" {
		t.Fatalf("unexpected device metadata: %+v", dev)
	}

	btnCfg, ok := byTopic["homeassistant/binary_sensor/Office/button/config"]
	if !ok || btnCfg["state_topic"] != "homeassistant/binary_sensor/Office/button/state" {
		t.Fatalf("unexpected button config: %+v", btnCfg)
	}
}

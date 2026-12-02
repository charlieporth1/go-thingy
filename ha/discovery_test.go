package ha

import "testing"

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

func TestDeviceTopics(t *testing.T) {
	cfg := DeviceConfig{
		TopicPrefix:     "homeassistant",
		DeviceName:      "Office",
		MAC:             "aabbccddeeff",
		FirmwareVersion: "2.2.0",
	}

	cases := []struct {
		got  string
		want string
	}{
		{cfg.Topic(PlatformSensor, "temperature"), "homeassistant/sensor/Office/temperature"},
		{cfg.Topic(PlatformSensor, "pressure"), "homeassistant/sensor/Office/pressure"},
		{cfg.Topic(PlatformSensor, "tvoc"), "homeassistant/sensor/Office/tvoc"},
		{cfg.Topic(PlatformBinarySensor, "button"), "homeassistant/binary_sensor/Office/button"},
		{cfg.AvailabilityTopic(), "homeassistant/sensor/Office/availability"},
		{cfg.ModelTopic(), "homeassistant/sensor/Office/model"},
		{cfg.FirmwareTopic(), "homeassistant/sensor/Office/firmware"},
	}

	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}

	// Empty prefix defaults to homeassistant
	cfgDefault := DeviceConfig{DeviceName: "Living Room", MAC: "aabbccddeeff"}
	if got := cfgDefault.Topic(PlatformSensor, "humidity"); got != "homeassistant/sensor/Living_Room/humidity" {
		t.Fatalf("default prefix topic: got %q", got)
	}
}

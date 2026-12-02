package ha

import (
	"fmt"
	"strings"
)

const (
	AppName       = "go-thingy"
	AppVersion    = "2.4.0"
	AppURL        = "https://github.com/matst80/go-thingy"
	DeviceModel   = "Thingy:52"
	DeviceModelID = "PCA20020"

	PayloadOnline  = "online"
	PayloadOffline = "offline"

	PlatformSensor       = "sensor"
	PlatformBinarySensor = "binary_sensor"
)

// Sensor keys supported by go-thingy.
const (
	SensorTemperature    = "temperature"
	SensorPressure       = "pressure"
	SensorHumidity       = "humidity"
	SensorGas            = "gas"
	SensorColor          = "color"
	SensorBattery        = "battery"
	SensorButton         = "button"
	SensorTap            = "tap"
	SensorOrientation    = "orientation"
	SensorStepCounter    = "step_counter"
	SensorHeading        = "heading"
	SensorEuler          = "euler"
	SensorGravity        = "gravity"
	SensorRawMotion      = "raw"
	SensorQuaternion     = "quaternion"
	SensorRotationMatrix = "rotation_matrix"
	SensorSpeakerStatus  = "speaker_status"
	SensorMicrophone     = "microphone"
)

// AllSensors lists every Thingy:52 sensor key supported by go-thingy.
var AllSensors = []string{
	SensorTemperature,
	SensorPressure,
	SensorHumidity,
	SensorGas,
	SensorColor,
	SensorBattery,
	SensorButton,
	SensorTap,
	SensorOrientation,
	SensorStepCounter,
	SensorHeading,
	SensorEuler,
	SensorGravity,
	SensorRawMotion,
	SensorQuaternion,
	SensorRotationMatrix,
	SensorSpeakerStatus,
	SensorMicrophone,
}

var sensorGroups = map[string][]string{
	"all": AllSensors,
	"environment": {
		SensorTemperature,
		SensorPressure,
		SensorHumidity,
		SensorGas,
		SensorColor,
	},
	"battery": {SensorBattery},
	"ui":      {SensorButton},
	"motion": {
		SensorTap,
		SensorOrientation,
		SensorStepCounter,
		SensorHeading,
		SensorEuler,
		SensorGravity,
		SensorRawMotion,
		SensorQuaternion,
		SensorRotationMatrix,
	},
	"sound": {
		SensorSpeakerStatus,
		SensorMicrophone,
	},
}

// ParseSensorSelection parses a comma-separated sensor/group selection string.
// Examples: "all", "environment,battery,button", "all,-microphone", "environment,motion,-raw".
func ParseSensorSelection(spec string) (map[string]bool, error) {
	validIndividual := make(map[string]bool, len(AllSensors))
	for _, s := range AllSensors {
		validIndividual[s] = true
	}

	selected := make(map[string]bool)
	spec = strings.TrimSpace(spec)
	if spec == "" {
		spec = "all"
	}

	parts := strings.Split(spec, ",")
	for _, raw := range parts {
		token := strings.ToLower(strings.TrimSpace(raw))
		if token == "" {
			continue
		}
		exclude := false
		if strings.HasPrefix(token, "-") {
			exclude = true
			token = strings.TrimPrefix(token, "-")
		}

		if group, ok := sensorGroups[token]; ok {
			for _, s := range group {
				if exclude {
					delete(selected, s)
				} else {
					selected[s] = true
				}
			}
			continue
		}

		if validIndividual[token] {
			if exclude {
				delete(selected, token)
			} else {
				selected[token] = true
			}
			continue
		}

		return nil, fmt.Errorf("unknown sensor or group %q", token)
	}

	return selected, nil
}

// SanitizeID converts an arbitrary string into a lowercase MQTT-safe identifier
// containing only ASCII alphanumeric characters, underscores, and hyphens.
func SanitizeID(s string) string {
	return strings.ToLower(SanitizeTopicSegment(s))
}

// SanitizeTopicSegment converts a string into an MQTT topic segment
// containing only [a-zA-Z0-9_-], preserving case (e.g., "Office", "Living_Room").
func SanitizeTopicSegment(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_")
	if res == "" {
		return "unknown"
	}
	return res
}

// DeviceConfig holds metadata for building Home Assistant MQTT topic paths.
type DeviceConfig struct {
	TopicPrefix     string
	DeviceName      string
	MAC             string
	FirmwareVersion string
}

func (c DeviceConfig) topicPrefix() string {
	prefix := strings.Trim(c.TopicPrefix, "/")
	if prefix == "" {
		return "homeassistant"
	}
	return prefix
}

// NodeID returns the stable unique hardware identifier for this Thingy:52 (based on MAC).
func (c DeviceConfig) NodeID() string {
	return "thingy_" + SanitizeID(c.MAC)
}

// DeviceSlug returns the MQTT topic segment for this device (based on DeviceName,
// falling back to NodeID if DeviceName is empty), e.g. "Office".
func (c DeviceConfig) DeviceSlug() string {
	if strings.TrimSpace(c.DeviceName) != "" {
		return SanitizeTopicSegment(c.DeviceName)
	}
	return c.NodeID()
}

// Topic returns the raw-value MQTT topic for a sensor or binary_sensor:
// <topic_prefix>/<platform>/<device_slug>/<sensor>
// Example: homeassistant/sensor/Office/temperature
func (c DeviceConfig) Topic(platform, sensor string) string {
	return fmt.Sprintf("%s/%s/%s/%s", c.topicPrefix(), platform, c.DeviceSlug(), SanitizeID(sensor))
}

// AvailabilityTopic returns the MQTT availability topic:
// <topic_prefix>/sensor/<device_slug>/availability
func (c DeviceConfig) AvailabilityTopic() string {
	return c.Topic(PlatformSensor, "availability")
}

// ModelTopic returns the MQTT topic publishing the device model ("Thingy:52"):
// <topic_prefix>/sensor/<device_slug>/model
func (c DeviceConfig) ModelTopic() string {
	return c.Topic(PlatformSensor, "model")
}

// FirmwareTopic returns the MQTT topic publishing the Thingy:52 firmware version:
// <topic_prefix>/sensor/<device_slug>/firmware
func (c DeviceConfig) FirmwareTopic() string {
	return c.Topic(PlatformSensor, "firmware")
}

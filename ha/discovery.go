package ha

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const (
	AppName       = "go-thingy"
	AppVersion    = "2.6.0"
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

// DeviceConfig holds metadata for building Home Assistant MQTT topic paths and /config payloads.
type DeviceConfig struct {
	TopicPrefix     string
	DeviceName      string
	SuggestedArea   string
	MAC             string
	FormattedMAC    string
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

// Topic returns the base MQTT topic for a sensor or binary_sensor:
// <topic_prefix>/<platform>/<device_slug>/<sensor>
// Example: homeassistant/sensor/Office/temperature
func (c DeviceConfig) Topic(platform, sensor string) string {
	return fmt.Sprintf("%s/%s/%s/%s", c.topicPrefix(), platform, c.DeviceSlug(), SanitizeID(sensor))
}

// StateTopic returns the raw-value MQTT /state topic for a sensor or binary_sensor:
// <topic_prefix>/<platform>/<device_slug>/<sensor>/state
// Example: homeassistant/sensor/Office/temperature/state
func (c DeviceConfig) StateTopic(platform, sensor string) string {
	return c.Topic(platform, sensor) + "/state"
}

// ConfigTopic returns the Home Assistant MQTT discovery /config topic for an entity:
// <topic_prefix>/<platform>/<device_slug>/<sensor>/config
// Example: homeassistant/sensor/Office/temperature/config
func (c DeviceConfig) ConfigTopic(platform, sensor string) string {
	return c.Topic(platform, sensor) + "/config"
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

// DiscoveryMessage represents a single per-entity Home Assistant MQTT /config message.
type DiscoveryMessage struct {
	Topic   string
	Payload []byte
}

type deviceBlock struct {
	Identifiers   []string   `json:"identifiers"`
	Connections   [][]string `json:"connections,omitempty"`
	Name          string     `json:"name"`
	Manufacturer  string     `json:"manufacturer"`
	Model         string     `json:"model"`
	ModelID       string     `json:"model_id,omitempty"`
	SWVersion     string     `json:"sw_version,omitempty"`
	SuggestedArea string     `json:"suggested_area,omitempty"`
}

type originBlock struct {
	Name       string `json:"name"`
	SWVersion  string `json:"sw_version,omitempty"`
	SupportURL string `json:"support_url,omitempty"`
}

type entityPayload struct {
	Name                      string      `json:"name"`
	UniqueID                  string      `json:"unique_id"`
	StateTopic                string      `json:"state_topic"`
	DeviceClass               string      `json:"device_class,omitempty"`
	StateClass                string      `json:"state_class,omitempty"`
	UnitOfMeasurement         string      `json:"unit_of_measurement,omitempty"`
	EntityCategory            string      `json:"entity_category,omitempty"`
	Icon                      string      `json:"icon,omitempty"`
	Options                   []string    `json:"options,omitempty"`
	PayloadOn                 string      `json:"payload_on,omitempty"`
	PayloadOff                string      `json:"payload_off,omitempty"`
	SuggestedDisplayPrecision *int        `json:"suggested_display_precision,omitempty"`
	AvailabilityTopic         string      `json:"availability_topic"`
	PayloadAvailable          string      `json:"payload_available"`
	PayloadNotAvailable       string      `json:"payload_not_available"`
	Device                    deviceBlock `json:"device"`
	Origin                    originBlock `json:"origin"`
}

func intPtr(v int) *int {
	return &v
}

// BuildEntityDiscoveryMessages builds per-entity Home Assistant /config messages on
// <topic_prefix>/<platform>/<device_slug>/<sensor>/config where each entity reads its
// plain raw value directly from <topic_prefix>/<platform>/<device_slug>/<sensor>.
func BuildEntityDiscoveryMessages(cfg DeviceConfig, enabled map[string]bool) ([]DiscoveryMessage, error) {
	nodeID := cfg.NodeID()
	uid := func(key string) string {
		return fmt.Sprintf("%s_%s", nodeID, key)
	}

	dev := deviceBlock{
		Identifiers:   []string{nodeID},
		Name:          cfg.DeviceName,
		Manufacturer:  "Nordic Semiconductor",
		Model:         DeviceModel,
		ModelID:       DeviceModelID,
		SWVersion:     cfg.FirmwareVersion,
		SuggestedArea: strings.TrimSpace(cfg.SuggestedArea),
	}
	if cfg.FormattedMAC != "" {
		dev.Connections = [][]string{{"mac", cfg.FormattedMAC}}
	}

	origin := originBlock{
		Name:       AppName,
		SWVersion:  AppVersion,
		SupportURL: AppURL,
	}

	availTopic := cfg.AvailabilityTopic()

	var msgs []DiscoveryMessage
	add := func(platform, key string, p entityPayload) error {
		p.UniqueID = uid(key)
		p.StateTopic = cfg.StateTopic(platform, key)
		p.AvailabilityTopic = availTopic
		p.PayloadAvailable = PayloadOnline
		p.PayloadNotAvailable = PayloadOffline
		p.Device = dev
		p.Origin = origin

		raw, err := json.Marshal(p)
		if err != nil {
			return fmt.Errorf("marshal %s/%s: %w", platform, key, err)
		}
		msgs = append(msgs, DiscoveryMessage{
			Topic:   cfg.ConfigTopic(platform, key),
			Payload: raw,
		})
		return nil
	}

	// --- Environment Service ---
	if enabled[SensorTemperature] {
		if err := add(PlatformSensor, "temperature", entityPayload{
			Name:                      "Temperature",
			DeviceClass:               "temperature",
			StateClass:                "measurement",
			UnitOfMeasurement:         "°C",
			SuggestedDisplayPrecision: intPtr(2),
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorPressure] {
		if err := add(PlatformSensor, "pressure", entityPayload{
			Name:                      "Pressure",
			DeviceClass:               "atmospheric_pressure",
			StateClass:                "measurement",
			UnitOfMeasurement:         "hPa",
			SuggestedDisplayPrecision: intPtr(2),
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorHumidity] {
		if err := add(PlatformSensor, "humidity", entityPayload{
			Name:              "Humidity",
			DeviceClass:       "humidity",
			StateClass:        "measurement",
			UnitOfMeasurement: "%",
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorGas] {
		if err := add(PlatformSensor, "eco2", entityPayload{
			Name:              "eCO2",
			DeviceClass:       "carbon_dioxide",
			StateClass:        "measurement",
			UnitOfMeasurement: "ppm",
		}); err != nil {
			return nil, err
		}
		if err := add(PlatformSensor, "tvoc", entityPayload{
			Name:              "TVOC",
			DeviceClass:       "volatile_organic_compounds_parts",
			StateClass:        "measurement",
			UnitOfMeasurement: "ppb",
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorColor] {
		for _, ch := range []struct {
			key, name, icon string
		}{
			{"color_red", "Color Red", "mdi:palette"},
			{"color_green", "Color Green", "mdi:palette"},
			{"color_blue", "Color Blue", "mdi:palette"},
			{"color_clear", "Color Clear", "mdi:brightness-6"},
		} {
			if err := add(PlatformSensor, ch.key, entityPayload{
				Name:       ch.name,
				StateClass: "measurement",
				Icon:       ch.icon,
			}); err != nil {
				return nil, err
			}
		}
	}

	// --- Battery Service ---
	if enabled[SensorBattery] {
		if err := add(PlatformSensor, "battery", entityPayload{
			Name:              "Battery",
			DeviceClass:       "battery",
			StateClass:        "measurement",
			UnitOfMeasurement: "%",
			EntityCategory:    "diagnostic",
		}); err != nil {
			return nil, err
		}
	}

	// --- User Interface Service ---
	if enabled[SensorButton] {
		if err := add(PlatformBinarySensor, "button", entityPayload{
			Name:       "Button",
			PayloadOn:  "ON",
			PayloadOff: "OFF",
			Icon:       "mdi:gesture-tap-button",
		}); err != nil {
			return nil, err
		}
	}

	// --- Motion Service ---
	if enabled[SensorTap] {
		if err := add(PlatformSensor, "tap_direction", entityPayload{
			Name:        "Tap Direction",
			DeviceClass: "enum",
			Options:     []string{"x_up", "x_down", "y_up", "y_down", "z_up", "z_down", "unknown"},
			Icon:        "mdi:gesture-tap",
		}); err != nil {
			return nil, err
		}
		if err := add(PlatformSensor, "tap_count", entityPayload{
			Name:       "Tap Count",
			StateClass: "measurement",
			Icon:       "mdi:counter",
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorOrientation] {
		if err := add(PlatformSensor, "orientation", entityPayload{
			Name:        "Orientation",
			DeviceClass: "enum",
			Options:     []string{"portrait", "landscape", "reverse_portrait", "reverse_landscape", "unknown"},
			Icon:        "mdi:screen-rotation",
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorStepCounter] {
		if err := add(PlatformSensor, "steps", entityPayload{
			Name:              "Step Counter",
			StateClass:        "total_increasing",
			UnitOfMeasurement: "steps",
			Icon:              "mdi:walk",
		}); err != nil {
			return nil, err
		}
		if err := add(PlatformSensor, "step_time", entityPayload{
			Name:              "Step Counter Duration",
			DeviceClass:       "duration",
			StateClass:        "total_increasing",
			UnitOfMeasurement: "ms",
			EntityCategory:    "diagnostic",
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorHeading] {
		if err := add(PlatformSensor, "heading", entityPayload{
			Name:                      "Heading",
			StateClass:                "measurement",
			UnitOfMeasurement:         "°",
			Icon:                      "mdi:compass",
			SuggestedDisplayPrecision: intPtr(1),
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorEuler] {
		for _, axis := range []struct {
			key, name string
		}{
			{"euler_roll", "Euler Roll"},
			{"euler_pitch", "Euler Pitch"},
			{"euler_yaw", "Euler Yaw"},
		} {
			if err := add(PlatformSensor, axis.key, entityPayload{
				Name:                      axis.name,
				StateClass:                "measurement",
				UnitOfMeasurement:         "°",
				Icon:                      "mdi:axis-arrow",
				SuggestedDisplayPrecision: intPtr(2),
			}); err != nil {
				return nil, err
			}
		}
	}

	if enabled[SensorGravity] {
		for _, axis := range []struct {
			key, name string
		}{
			{"gravity_x", "Gravity X"},
			{"gravity_y", "Gravity Y"},
			{"gravity_z", "Gravity Z"},
		} {
			if err := add(PlatformSensor, axis.key, entityPayload{
				Name:                      axis.name,
				StateClass:                "measurement",
				UnitOfMeasurement:         "m/s²",
				Icon:                      "mdi:earth",
				SuggestedDisplayPrecision: intPtr(3),
			}); err != nil {
				return nil, err
			}
		}
	}

	if enabled[SensorRawMotion] {
		for _, item := range []struct {
			key, name, unit, icon string
			precision             int
		}{
			{"accel_x", "Accelerometer X", "g", "mdi:axis-arrow", 3},
			{"accel_y", "Accelerometer Y", "g", "mdi:axis-arrow", 3},
			{"accel_z", "Accelerometer Z", "g", "mdi:axis-arrow", 3},
			{"gyro_x", "Gyroscope X", "°/s", "mdi:rotate-3d", 2},
			{"gyro_y", "Gyroscope Y", "°/s", "mdi:rotate-3d", 2},
			{"gyro_z", "Gyroscope Z", "°/s", "mdi:rotate-3d", 2},
			{"compass_x", "Compass X", "µT", "mdi:magnet", 2},
			{"compass_y", "Compass Y", "µT", "mdi:magnet", 2},
			{"compass_z", "Compass Z", "µT", "mdi:magnet", 2},
		} {
			if err := add(PlatformSensor, item.key, entityPayload{
				Name:                      item.name,
				StateClass:                "measurement",
				UnitOfMeasurement:         item.unit,
				Icon:                      item.icon,
				SuggestedDisplayPrecision: intPtr(item.precision),
			}); err != nil {
				return nil, err
			}
		}
	}

	if enabled[SensorQuaternion] {
		for _, axis := range []struct {
			key, name string
		}{
			{"quaternion_w", "Quaternion W"},
			{"quaternion_x", "Quaternion X"},
			{"quaternion_y", "Quaternion Y"},
			{"quaternion_z", "Quaternion Z"},
		} {
			if err := add(PlatformSensor, axis.key, entityPayload{
				Name:                      axis.name,
				StateClass:                "measurement",
				EntityCategory:            "diagnostic",
				Icon:                      "mdi:rotate-orbit",
				SuggestedDisplayPrecision: intPtr(4),
			}); err != nil {
				return nil, err
			}
		}
	}

	if enabled[SensorRotationMatrix] {
		if err := add(PlatformSensor, "rotation_matrix", entityPayload{
			Name:           "Rotation Matrix",
			EntityCategory: "diagnostic",
			Icon:           "mdi:matrix",
		}); err != nil {
			return nil, err
		}
	}

	// --- Sound Service ---
	if enabled[SensorSpeakerStatus] {
		if err := add(PlatformSensor, "speaker_status", entityPayload{
			Name:           "Speaker Status",
			DeviceClass:    "enum",
			Options:        []string{"finished", "buffer_warning", "buffer_ready", "packet_disregarded", "invalid_command", "unknown"},
			EntityCategory: "diagnostic",
			Icon:           "mdi:speaker",
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorMicrophone] {
		if err := add(PlatformSensor, "microphone_level", entityPayload{
			Name:                      "Microphone Activity",
			StateClass:                "measurement",
			UnitOfMeasurement:         "%",
			Icon:                      "mdi:microphone",
			SuggestedDisplayPrecision: intPtr(1),
		}); err != nil {
			return nil, err
		}
	}

	sort.Slice(msgs, func(i, j int) bool {
		return msgs[i].Topic < msgs[j].Topic
	})

	return msgs, nil
}

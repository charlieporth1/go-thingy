package ha

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const (
	AppName       = "go-thingy"
	AppVersion    = "2.2.0"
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

// SanitizeID converts an arbitrary string into a Home Assistant MQTT-safe slug
// containing only ASCII alphanumeric characters, underscores, and hyphens.
func SanitizeID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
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

// DeviceConfig holds metadata for building Home Assistant MQTT topic paths and payloads.
type DeviceConfig struct {
	DiscoveryPrefix string
	TopicPrefix     string
	DeviceName      string
	SuggestedArea   string
	MAC             string
	FormattedMAC    string
	FirmwareVersion string
}

func (c DeviceConfig) discoveryPrefix() string {
	prefix := strings.Trim(c.DiscoveryPrefix, "/")
	if prefix == "" {
		return "homeassistant"
	}
	return prefix
}

func (c DeviceConfig) topicPrefix() string {
	prefix := strings.Trim(c.TopicPrefix, "/")
	if prefix == "" {
		return c.discoveryPrefix()
	}
	return prefix
}

// NodeID returns the Home Assistant node identifier for this Thingy:52.
func (c DeviceConfig) NodeID() string {
	return "thingy_" + SanitizeID(c.MAC)
}

// EntityDiscoveryTopic returns the regular Home Assistant per-entity config topic:
// <discovery_prefix>/<platform>/<node_id>/<entity_key>/config
func (c DeviceConfig) EntityDiscoveryTopic(platform, entityKey string) string {
	return fmt.Sprintf("%s/%s/%s/%s/config", c.discoveryPrefix(), platform, c.NodeID(), SanitizeID(entityKey))
}

// AvailabilityTopic returns the MQTT availability topic under the regular Home Assistant topic prefix:
// <topic_prefix>/sensor/<node_id>/availability
func (c DeviceConfig) AvailabilityTopic() string {
	return fmt.Sprintf("%s/%s/%s/availability", c.topicPrefix(), PlatformSensor, c.NodeID())
}

// StateTopic returns the MQTT state topic for a given sensor/characteristic under the regular Home Assistant topic prefix:
// <topic_prefix>/<platform>/<node_id>/<key>/state
func (c DeviceConfig) StateTopic(platform, key string) string {
	return fmt.Sprintf("%s/%s/%s/%s/state", c.topicPrefix(), platform, c.NodeID(), SanitizeID(key))
}

// DiscoveryMessage represents a single per-entity Home Assistant MQTT config message.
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
	ValueTemplate             string      `json:"value_template"`
	JSONAttributesTopic       string      `json:"json_attributes_topic,omitempty"`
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

// BuildEntityDiscoveryMessages builds regular per-entity Home Assistant MQTT discovery messages
// on <discovery_prefix>/<platform>/<node_id>/<entity>/config for all enabled Thingy:52 sensors.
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
			Topic:   cfg.EntityDiscoveryTopic(platform, key),
			Payload: raw,
		})
		return nil
	}

	// --- Environment Service ---
	if enabled[SensorTemperature] {
		if err := add(PlatformSensor, "temperature", entityPayload{
			Name:                      "Temperature",
			StateTopic:                cfg.StateTopic(PlatformSensor, "temperature"),
			ValueTemplate:             "{{ value_json.temperature }}",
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
			StateTopic:                cfg.StateTopic(PlatformSensor, "pressure"),
			ValueTemplate:             "{{ value_json.pressure }}",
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
			StateTopic:        cfg.StateTopic(PlatformSensor, "humidity"),
			ValueTemplate:     "{{ value_json.humidity }}",
			DeviceClass:       "humidity",
			StateClass:        "measurement",
			UnitOfMeasurement: "%",
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorGas] {
		gasTopic := cfg.StateTopic(PlatformSensor, "gas")
		if err := add(PlatformSensor, "eco2", entityPayload{
			Name:              "eCO2",
			StateTopic:        gasTopic,
			ValueTemplate:     "{{ value_json.eco2 }}",
			DeviceClass:       "carbon_dioxide",
			StateClass:        "measurement",
			UnitOfMeasurement: "ppm",
		}); err != nil {
			return nil, err
		}
		if err := add(PlatformSensor, "tvoc", entityPayload{
			Name:              "TVOC",
			StateTopic:        gasTopic,
			ValueTemplate:     "{{ value_json.tvoc }}",
			DeviceClass:       "volatile_organic_compounds_parts",
			StateClass:        "measurement",
			UnitOfMeasurement: "ppb",
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorColor] {
		colorTopic := cfg.StateTopic(PlatformSensor, "color")
		for _, ch := range []struct {
			key, name, field, icon string
		}{
			{"color_red", "Color Red", "red", "mdi:palette"},
			{"color_green", "Color Green", "green", "mdi:palette"},
			{"color_blue", "Color Blue", "blue", "mdi:palette"},
			{"color_clear", "Color Clear", "clear", "mdi:brightness-6"},
		} {
			if err := add(PlatformSensor, ch.key, entityPayload{
				Name:          ch.name,
				StateTopic:    colorTopic,
				ValueTemplate: fmt.Sprintf("{{ value_json.%s }}", ch.field),
				StateClass:    "measurement",
				Icon:          ch.icon,
			}); err != nil {
				return nil, err
			}
		}
	}

	// --- Battery Service ---
	if enabled[SensorBattery] {
		if err := add(PlatformSensor, "battery", entityPayload{
			Name:              "Battery",
			StateTopic:        cfg.StateTopic(PlatformSensor, "battery"),
			ValueTemplate:     "{{ value_json.battery }}",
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
			Name:          "Button",
			StateTopic:    cfg.StateTopic(PlatformBinarySensor, "button"),
			ValueTemplate: "{{ value_json.button }}",
			PayloadOn:     "ON",
			PayloadOff:    "OFF",
			Icon:          "mdi:gesture-tap-button",
		}); err != nil {
			return nil, err
		}
	}

	// --- Motion Service ---
	if enabled[SensorTap] {
		tapTopic := cfg.StateTopic(PlatformSensor, "tap")
		if err := add(PlatformSensor, "tap_direction", entityPayload{
			Name:          "Tap Direction",
			StateTopic:    tapTopic,
			ValueTemplate: "{{ value_json.direction }}",
			DeviceClass:   "enum",
			Options:       []string{"x_up", "x_down", "y_up", "y_down", "z_up", "z_down", "unknown"},
			Icon:          "mdi:gesture-tap",
		}); err != nil {
			return nil, err
		}
		if err := add(PlatformSensor, "tap_count", entityPayload{
			Name:          "Tap Count",
			StateTopic:    tapTopic,
			ValueTemplate: "{{ value_json.count }}",
			StateClass:    "measurement",
			Icon:          "mdi:counter",
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorOrientation] {
		if err := add(PlatformSensor, "orientation", entityPayload{
			Name:          "Orientation",
			StateTopic:    cfg.StateTopic(PlatformSensor, "orientation"),
			ValueTemplate: "{{ value_json.orientation }}",
			DeviceClass:   "enum",
			Options:       []string{"portrait", "landscape", "reverse_portrait", "reverse_landscape", "unknown"},
			Icon:          "mdi:screen-rotation",
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorStepCounter] {
		stepTopic := cfg.StateTopic(PlatformSensor, "step_counter")
		if err := add(PlatformSensor, "steps", entityPayload{
			Name:              "Step Counter",
			StateTopic:        stepTopic,
			ValueTemplate:     "{{ value_json.steps }}",
			StateClass:        "total_increasing",
			UnitOfMeasurement: "steps",
			Icon:              "mdi:walk",
		}); err != nil {
			return nil, err
		}
		if err := add(PlatformSensor, "step_time", entityPayload{
			Name:              "Step Counter Duration",
			StateTopic:        stepTopic,
			ValueTemplate:     "{{ value_json.time_ms }}",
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
			StateTopic:                cfg.StateTopic(PlatformSensor, "heading"),
			ValueTemplate:             "{{ value_json.heading }}",
			StateClass:                "measurement",
			UnitOfMeasurement:         "°",
			Icon:                      "mdi:compass",
			SuggestedDisplayPrecision: intPtr(1),
		}); err != nil {
			return nil, err
		}
	}

	if enabled[SensorEuler] {
		eulerTopic := cfg.StateTopic(PlatformSensor, "euler")
		for _, axis := range []struct {
			key, name, field string
		}{
			{"euler_roll", "Euler Roll", "roll"},
			{"euler_pitch", "Euler Pitch", "pitch"},
			{"euler_yaw", "Euler Yaw", "yaw"},
		} {
			if err := add(PlatformSensor, axis.key, entityPayload{
				Name:                      axis.name,
				StateTopic:                eulerTopic,
				ValueTemplate:             fmt.Sprintf("{{ value_json.%s }}", axis.field),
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
		gravTopic := cfg.StateTopic(PlatformSensor, "gravity")
		for _, axis := range []struct {
			key, name, field string
		}{
			{"gravity_x", "Gravity X", "x"},
			{"gravity_y", "Gravity Y", "y"},
			{"gravity_z", "Gravity Z", "z"},
		} {
			if err := add(PlatformSensor, axis.key, entityPayload{
				Name:                      axis.name,
				StateTopic:                gravTopic,
				ValueTemplate:             fmt.Sprintf("{{ value_json.%s }}", axis.field),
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
		rawTopic := cfg.StateTopic(PlatformSensor, "raw")
		for _, item := range []struct {
			key, name, field, unit, icon string
			precision                    int
		}{
			{"accel_x", "Accelerometer X", "accel_x", "g", "mdi:axis-arrow", 3},
			{"accel_y", "Accelerometer Y", "accel_y", "g", "mdi:axis-arrow", 3},
			{"accel_z", "Accelerometer Z", "accel_z", "g", "mdi:axis-arrow", 3},
			{"gyro_x", "Gyroscope X", "gyro_x", "°/s", "mdi:rotate-3d", 2},
			{"gyro_y", "Gyroscope Y", "gyro_y", "°/s", "mdi:rotate-3d", 2},
			{"gyro_z", "Gyroscope Z", "gyro_z", "°/s", "mdi:rotate-3d", 2},
			{"compass_x", "Compass X", "compass_x", "µT", "mdi:magnet", 2},
			{"compass_y", "Compass Y", "compass_y", "µT", "mdi:magnet", 2},
			{"compass_z", "Compass Z", "compass_z", "µT", "mdi:magnet", 2},
		} {
			if err := add(PlatformSensor, item.key, entityPayload{
				Name:                      item.name,
				StateTopic:                rawTopic,
				ValueTemplate:             fmt.Sprintf("{{ value_json.%s }}", item.field),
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
		quatTopic := cfg.StateTopic(PlatformSensor, "quaternion")
		for _, axis := range []struct {
			key, name, field string
		}{
			{"quaternion_w", "Quaternion W", "w"},
			{"quaternion_x", "Quaternion X", "x"},
			{"quaternion_y", "Quaternion Y", "y"},
			{"quaternion_z", "Quaternion Z", "z"},
		} {
			if err := add(PlatformSensor, axis.key, entityPayload{
				Name:                      axis.name,
				StateTopic:                quatTopic,
				ValueTemplate:             fmt.Sprintf("{{ value_json.%s }}", axis.field),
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
		rotTopic := cfg.StateTopic(PlatformSensor, "rotation_matrix")
		if err := add(PlatformSensor, "rotation_matrix", entityPayload{
			Name:                "Rotation Matrix",
			StateTopic:          rotTopic,
			ValueTemplate:       "{{ value_json.summary }}",
			JSONAttributesTopic: rotTopic,
			EntityCategory:      "diagnostic",
			Icon:                "mdi:matrix",
		}); err != nil {
			return nil, err
		}
	}

	// --- Sound Service ---
	if enabled[SensorSpeakerStatus] {
		if err := add(PlatformSensor, "speaker_status", entityPayload{
			Name:           "Speaker Status",
			StateTopic:     cfg.StateTopic(PlatformSensor, "speaker_status"),
			ValueTemplate:  "{{ value_json.status }}",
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
			StateTopic:                cfg.StateTopic(PlatformSensor, "microphone"),
			ValueTemplate:             "{{ value_json.level }}",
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

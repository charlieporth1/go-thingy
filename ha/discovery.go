package ha

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	AppName       = "go-thingy"
	AppVersion    = "2.1.0"
	AppURL        = "https://github.com/matst80/go-thingy"
	DeviceModel   = "Thingy:52"
	DeviceModelID = "PCA20020"

	PayloadOnline  = "online"
	PayloadOffline = "offline"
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

// SanitizeID converts an arbitrary string into a Home Assistant MQTT discovery-safe slug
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

// DeviceConfig holds metadata for building Home Assistant MQTT Device-Based Discovery payloads.
type DeviceConfig struct {
	DiscoveryPrefix string
	TopicPrefix     string
	DeviceName      string
	SuggestedArea   string
	MAC             string
	FormattedMAC    string
	FirmwareVersion string
}

// NodeID returns the Home Assistant discovery node identifier for this Thingy:52.
func (c DeviceConfig) NodeID() string {
	return "thingy_" + SanitizeID(c.MAC)
}

// DiscoveryTopic returns the Home Assistant Device-Based Discovery config topic.
// Format: <discovery_prefix>/device/<node_id>/config
func (c DeviceConfig) DiscoveryTopic() string {
	prefix := strings.Trim(c.DiscoveryPrefix, "/")
	if prefix == "" {
		prefix = "homeassistant"
	}
	return fmt.Sprintf("%s/device/%s/config", prefix, c.NodeID())
}

// AvailabilityTopic returns the MQTT availability topic for this Thingy:52.
func (c DeviceConfig) AvailabilityTopic() string {
	prefix := strings.Trim(c.TopicPrefix, "/")
	if prefix == "" {
		prefix = "go-thingy"
	}
	return fmt.Sprintf("%s/%s/availability", prefix, c.NodeID())
}

// StateTopic returns the MQTT state topic for a given sensor/characteristic key.
func (c DeviceConfig) StateTopic(key string) string {
	prefix := strings.Trim(c.TopicPrefix, "/")
	if prefix == "" {
		prefix = "go-thingy"
	}
	return fmt.Sprintf("%s/%s/state/%s", prefix, c.NodeID(), SanitizeID(key))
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
	SWVersion  string `json:"sw,omitempty"`
	SupportURL string `json:"url,omitempty"`
}

type component struct {
	Platform                  string   `json:"p"`
	Name                      string   `json:"name"`
	UniqueID                  string   `json:"uniq_id"`
	StateTopic                string   `json:"stat_t"`
	ValueTemplate             string   `json:"val_tpl"`
	JSONAttributesTopic       string   `json:"json_attr_t,omitempty"`
	DeviceClass               string   `json:"dev_cla,omitempty"`
	StateClass                string   `json:"stat_cla,omitempty"`
	UnitOfMeasurement         string   `json:"unit_of_meas,omitempty"`
	EntityCategory            string   `json:"ent_cat,omitempty"`
	Icon                      string   `json:"ic,omitempty"`
	Options                   []string `json:"ops,omitempty"`
	PayloadOn                 string   `json:"pl_on,omitempty"`
	PayloadOff                string   `json:"pl_off,omitempty"`
	SuggestedDisplayPrecision *int     `json:"suggested_display_precision,omitempty"`
}

type deviceDiscoveryPayload struct {
	Device              deviceBlock          `json:"dev"`
	Origin              originBlock          `json:"o"`
	AvailabilityTopic   string               `json:"avty_t"`
	PayloadAvailable    string               `json:"pl_avail"`
	PayloadNotAvailable string               `json:"pl_not_avail"`
	Components          map[string]component `json:"cmps"`
}

func intPtr(v int) *int {
	return &v
}

// BuildDeviceDiscoveryPayload builds the Home Assistant 2025/2026+ Device-Based MQTT Discovery JSON payload
// containing all enabled Thingy:52 sensors.
func BuildDeviceDiscoveryPayload(cfg DeviceConfig, enabled map[string]bool) ([]byte, error) {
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

	cmps := make(map[string]component)

	// --- Environment Service ---
	if enabled[SensorTemperature] {
		cmps["temperature"] = component{
			Platform:                  "sensor",
			Name:                      "Temperature",
			UniqueID:                  uid("temperature"),
			StateTopic:                cfg.StateTopic("temperature"),
			ValueTemplate:             "{{ value_json.temperature }}",
			DeviceClass:               "temperature",
			StateClass:                "measurement",
			UnitOfMeasurement:         "°C",
			SuggestedDisplayPrecision: intPtr(2),
		}
	}

	if enabled[SensorPressure] {
		cmps["pressure"] = component{
			Platform:                  "sensor",
			Name:                      "Pressure",
			UniqueID:                  uid("pressure"),
			StateTopic:                cfg.StateTopic("pressure"),
			ValueTemplate:             "{{ value_json.pressure }}",
			DeviceClass:               "atmospheric_pressure",
			StateClass:                "measurement",
			UnitOfMeasurement:         "hPa",
			SuggestedDisplayPrecision: intPtr(2),
		}
	}

	if enabled[SensorHumidity] {
		cmps["humidity"] = component{
			Platform:          "sensor",
			Name:              "Humidity",
			UniqueID:          uid("humidity"),
			StateTopic:        cfg.StateTopic("humidity"),
			ValueTemplate:     "{{ value_json.humidity }}",
			DeviceClass:       "humidity",
			StateClass:        "measurement",
			UnitOfMeasurement: "%",
		}
	}

	if enabled[SensorGas] {
		gasTopic := cfg.StateTopic("gas")
		cmps["eco2"] = component{
			Platform:          "sensor",
			Name:              "eCO2",
			UniqueID:          uid("eco2"),
			StateTopic:        gasTopic,
			ValueTemplate:     "{{ value_json.eco2 }}",
			DeviceClass:       "carbon_dioxide",
			StateClass:        "measurement",
			UnitOfMeasurement: "ppm",
		}
		cmps["tvoc"] = component{
			Platform:          "sensor",
			Name:              "TVOC",
			UniqueID:          uid("tvoc"),
			StateTopic:        gasTopic,
			ValueTemplate:     "{{ value_json.tvoc }}",
			DeviceClass:       "volatile_organic_compounds_parts",
			StateClass:        "measurement",
			UnitOfMeasurement: "ppb",
		}
	}

	if enabled[SensorColor] {
		colorTopic := cfg.StateTopic("color")
		cmps["color_red"] = component{
			Platform:      "sensor",
			Name:          "Color Red",
			UniqueID:      uid("color_red"),
			StateTopic:    colorTopic,
			ValueTemplate: "{{ value_json.red }}",
			StateClass:    "measurement",
			Icon:          "mdi:palette",
		}
		cmps["color_green"] = component{
			Platform:      "sensor",
			Name:          "Color Green",
			UniqueID:      uid("color_green"),
			StateTopic:    colorTopic,
			ValueTemplate: "{{ value_json.green }}",
			StateClass:    "measurement",
			Icon:          "mdi:palette",
		}
		cmps["color_blue"] = component{
			Platform:      "sensor",
			Name:          "Color Blue",
			UniqueID:      uid("color_blue"),
			StateTopic:    colorTopic,
			ValueTemplate: "{{ value_json.blue }}",
			StateClass:    "measurement",
			Icon:          "mdi:palette",
		}
		cmps["color_clear"] = component{
			Platform:      "sensor",
			Name:          "Color Clear",
			UniqueID:      uid("color_clear"),
			StateTopic:    colorTopic,
			ValueTemplate: "{{ value_json.clear }}",
			StateClass:    "measurement",
			Icon:          "mdi:brightness-6",
		}
	}

	// --- Battery Service ---
	if enabled[SensorBattery] {
		cmps["battery"] = component{
			Platform:          "sensor",
			Name:              "Battery",
			UniqueID:          uid("battery"),
			StateTopic:        cfg.StateTopic("battery"),
			ValueTemplate:     "{{ value_json.battery }}",
			DeviceClass:       "battery",
			StateClass:        "measurement",
			UnitOfMeasurement: "%",
			EntityCategory:    "diagnostic",
		}
	}

	// --- User Interface Service ---
	if enabled[SensorButton] {
		cmps["button"] = component{
			Platform:      "binary_sensor",
			Name:          "Button",
			UniqueID:      uid("button"),
			StateTopic:    cfg.StateTopic("button"),
			ValueTemplate: "{{ value_json.button }}",
			PayloadOn:     "ON",
			PayloadOff:    "OFF",
			Icon:          "mdi:gesture-tap-button",
		}
	}

	// --- Motion Service ---
	if enabled[SensorTap] {
		tapTopic := cfg.StateTopic("tap")
		cmps["tap_direction"] = component{
			Platform:      "sensor",
			Name:          "Tap Direction",
			UniqueID:      uid("tap_direction"),
			StateTopic:    tapTopic,
			ValueTemplate: "{{ value_json.direction }}",
			DeviceClass:   "enum",
			Options:       []string{"x_up", "x_down", "y_up", "y_down", "z_up", "z_down", "unknown"},
			Icon:          "mdi:gesture-tap",
		}
		cmps["tap_count"] = component{
			Platform:      "sensor",
			Name:          "Tap Count",
			UniqueID:      uid("tap_count"),
			StateTopic:    tapTopic,
			ValueTemplate: "{{ value_json.count }}",
			StateClass:    "measurement",
			Icon:          "mdi:counter",
		}
	}

	if enabled[SensorOrientation] {
		cmps["orientation"] = component{
			Platform:      "sensor",
			Name:          "Orientation",
			UniqueID:      uid("orientation"),
			StateTopic:    cfg.StateTopic("orientation"),
			ValueTemplate: "{{ value_json.orientation }}",
			DeviceClass:   "enum",
			Options:       []string{"portrait", "landscape", "reverse_portrait", "reverse_landscape", "unknown"},
			Icon:          "mdi:screen-rotation",
		}
	}

	if enabled[SensorStepCounter] {
		stepTopic := cfg.StateTopic("step_counter")
		cmps["steps"] = component{
			Platform:          "sensor",
			Name:              "Step Counter",
			UniqueID:          uid("steps"),
			StateTopic:        stepTopic,
			ValueTemplate:     "{{ value_json.steps }}",
			StateClass:        "total_increasing",
			UnitOfMeasurement: "steps",
			Icon:              "mdi:walk",
		}
		cmps["step_time"] = component{
			Platform:          "sensor",
			Name:              "Step Counter Duration",
			UniqueID:          uid("step_time"),
			StateTopic:        stepTopic,
			ValueTemplate:     "{{ value_json.time_ms }}",
			DeviceClass:       "duration",
			StateClass:        "total_increasing",
			UnitOfMeasurement: "ms",
			EntityCategory:    "diagnostic",
		}
	}

	if enabled[SensorHeading] {
		cmps["heading"] = component{
			Platform:                  "sensor",
			Name:                      "Heading",
			UniqueID:                  uid("heading"),
			StateTopic:                cfg.StateTopic("heading"),
			ValueTemplate:             "{{ value_json.heading }}",
			StateClass:                "measurement",
			UnitOfMeasurement:         "°",
			Icon:                      "mdi:compass",
			SuggestedDisplayPrecision: intPtr(1),
		}
	}

	if enabled[SensorEuler] {
		eulerTopic := cfg.StateTopic("euler")
		for _, axis := range []struct {
			key, name, field string
		}{
			{"euler_roll", "Euler Roll", "roll"},
			{"euler_pitch", "Euler Pitch", "pitch"},
			{"euler_yaw", "Euler Yaw", "yaw"},
		} {
			cmps[axis.key] = component{
				Platform:                  "sensor",
				Name:                      axis.name,
				UniqueID:                  uid(axis.key),
				StateTopic:                eulerTopic,
				ValueTemplate:             fmt.Sprintf("{{ value_json.%s }}", axis.field),
				StateClass:                "measurement",
				UnitOfMeasurement:         "°",
				Icon:                      "mdi:axis-arrow",
				SuggestedDisplayPrecision: intPtr(2),
			}
		}
	}

	if enabled[SensorGravity] {
		gravTopic := cfg.StateTopic("gravity")
		for _, axis := range []struct {
			key, name, field string
		}{
			{"gravity_x", "Gravity X", "x"},
			{"gravity_y", "Gravity Y", "y"},
			{"gravity_z", "Gravity Z", "z"},
		} {
			cmps[axis.key] = component{
				Platform:                  "sensor",
				Name:                      axis.name,
				UniqueID:                  uid(axis.key),
				StateTopic:                gravTopic,
				ValueTemplate:             fmt.Sprintf("{{ value_json.%s }}", axis.field),
				StateClass:                "measurement",
				UnitOfMeasurement:         "m/s²",
				Icon:                      "mdi:earth",
				SuggestedDisplayPrecision: intPtr(3),
			}
		}
	}

	if enabled[SensorRawMotion] {
		rawTopic := cfg.StateTopic("raw")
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
			cmps[item.key] = component{
				Platform:                  "sensor",
				Name:                      item.name,
				UniqueID:                  uid(item.key),
				StateTopic:                rawTopic,
				ValueTemplate:             fmt.Sprintf("{{ value_json.%s }}", item.field),
				StateClass:                "measurement",
				UnitOfMeasurement:         item.unit,
				Icon:                      item.icon,
				SuggestedDisplayPrecision: intPtr(item.precision),
			}
		}
	}

	if enabled[SensorQuaternion] {
		quatTopic := cfg.StateTopic("quaternion")
		for _, axis := range []struct {
			key, name, field string
		}{
			{"quaternion_w", "Quaternion W", "w"},
			{"quaternion_x", "Quaternion X", "x"},
			{"quaternion_y", "Quaternion Y", "y"},
			{"quaternion_z", "Quaternion Z", "z"},
		} {
			cmps[axis.key] = component{
				Platform:                  "sensor",
				Name:                      axis.name,
				UniqueID:                  uid(axis.key),
				StateTopic:                quatTopic,
				ValueTemplate:             fmt.Sprintf("{{ value_json.%s }}", axis.field),
				StateClass:                "measurement",
				EntityCategory:            "diagnostic",
				Icon:                      "mdi:rotate-orbit",
				SuggestedDisplayPrecision: intPtr(4),
			}
		}
	}

	if enabled[SensorRotationMatrix] {
		rotTopic := cfg.StateTopic("rotation_matrix")
		cmps["rotation_matrix"] = component{
			Platform:            "sensor",
			Name:                "Rotation Matrix",
			UniqueID:            uid("rotation_matrix"),
			StateTopic:          rotTopic,
			ValueTemplate:       "{{ value_json.summary }}",
			JSONAttributesTopic: rotTopic,
			EntityCategory:      "diagnostic",
			Icon:                "mdi:matrix",
		}
	}

	// --- Sound Service ---
	if enabled[SensorSpeakerStatus] {
		cmps["speaker_status"] = component{
			Platform:       "sensor",
			Name:           "Speaker Status",
			UniqueID:       uid("speaker_status"),
			StateTopic:     cfg.StateTopic("speaker_status"),
			ValueTemplate:  "{{ value_json.status }}",
			DeviceClass:    "enum",
			Options:        []string{"finished", "buffer_warning", "buffer_ready", "packet_disregarded", "invalid_command", "unknown"},
			EntityCategory: "diagnostic",
			Icon:           "mdi:speaker",
		}
	}

	if enabled[SensorMicrophone] {
		cmps["microphone_level"] = component{
			Platform:                  "sensor",
			Name:                      "Microphone Activity",
			UniqueID:                  uid("microphone_level"),
			StateTopic:                cfg.StateTopic("microphone"),
			ValueTemplate:             "{{ value_json.level }}",
			StateClass:                "measurement",
			UnitOfMeasurement:         "%",
			Icon:                      "mdi:microphone",
			SuggestedDisplayPrecision: intPtr(1),
		}
	}

	payload := deviceDiscoveryPayload{
		Device: dev,
		Origin: originBlock{
			Name:       AppName,
			SWVersion:  AppVersion,
			SupportURL: AppURL,
		},
		AvailabilityTopic:   cfg.AvailabilityTopic(),
		PayloadAvailable:    PayloadOnline,
		PayloadNotAvailable: PayloadOffline,
		Components:          cmps,
	}

	return json.Marshal(payload)
}

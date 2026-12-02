package thingy

import (
	"encoding/binary"
	"fmt"
	"math"
)

// GasData represents air quality measurements from the Environment Service.
type GasData struct {
	ECO2 uint16 // Equivalent CO2 in ppm
	TVOC uint16 // Total Volatile Organic Compounds in ppb
}

// ColorData represents RGBC light intensity values from the Environment Service.
type ColorData struct {
	Red   uint16
	Green uint16
	Blue  uint16
	Clear uint16
}

// FirmwareVersion represents the Thingy:52 firmware version from the Configuration Service.
type FirmwareVersion struct {
	Major uint8
	Minor uint8
	Patch uint8
}

// String returns the semantic version string (e.g. "2.2.0").
func (f FirmwareVersion) String() string {
	return fmt.Sprintf("%d.%d.%d", f.Major, f.Minor, f.Patch)
}

// TapDirection represents the axis and direction of a detected tap.
type TapDirection uint8

const (
	TapXUp   TapDirection = 0x01
	TapXDown TapDirection = 0x02
	TapYUp   TapDirection = 0x03
	TapYDown TapDirection = 0x04
	TapZUp   TapDirection = 0x05
	TapZDown TapDirection = 0x06
)

// String returns a lowercase snake_case name suitable for Home Assistant enum sensors.
func (d TapDirection) String() string {
	switch d {
	case TapXUp:
		return "x_up"
	case TapXDown:
		return "x_down"
	case TapYUp:
		return "y_up"
	case TapYDown:
		return "y_down"
	case TapZUp:
		return "z_up"
	case TapZDown:
		return "z_down"
	default:
		return "unknown"
	}
}

// TapData represents a tap event from the Motion Service.
type TapData struct {
	Direction TapDirection
	Count     uint8
}

// Orientation represents the physical orientation of the Thingy:52.
type Orientation uint8

const (
	OrientationPortrait         Orientation = 0x00
	OrientationLandscape        Orientation = 0x01
	OrientationReversePortrait  Orientation = 0x02
	OrientationReverseLandscape Orientation = 0x03
)

// String returns a lowercase snake_case name suitable for Home Assistant enum sensors.
func (o Orientation) String() string {
	switch o {
	case OrientationPortrait:
		return "portrait"
	case OrientationLandscape:
		return "landscape"
	case OrientationReversePortrait:
		return "reverse_portrait"
	case OrientationReverseLandscape:
		return "reverse_landscape"
	default:
		return "unknown"
	}
}

// QuaternionData represents 3D orientation as a normalized quaternion (2Q30 fixed-point decoded).
type QuaternionData struct {
	W float32
	X float32
	Y float32
	Z float32
}

// StepCounterData represents pedometer data from the Motion Service.
type StepCounterData struct {
	Steps  uint32 // Step count
	TimeMs uint32 // Duration in milliseconds
}

// Vector3 represents a 3-axis floating point measurement.
type Vector3 struct {
	X float32
	Y float32
	Z float32
}

// RawMotionData represents 9-axis raw IMU measurements from the Motion Service.
type RawMotionData struct {
	Accelerometer Vector3 // G (6Q10)
	Gyroscope     Vector3 // deg/s (11Q5)
	Compass       Vector3 // uT (12Q4)
}

// EulerData represents Euler angles in degrees (16Q16 fixed-point decoded).
type EulerData struct {
	Roll  float32 // degrees
	Pitch float32 // degrees
	Yaw   float32 // degrees
}

// RotationMatrixData represents a 3x3 rotation matrix in row-major order (2Q14 fixed-point decoded).
type RotationMatrixData struct {
	Values [9]float32
}

// GravityData represents the gravity vector in m/s^2 (IEEE-754 float32).
type GravityData struct {
	X float32
	Y float32
	Z float32
}

// SpeakerStatus represents the Thingy:52 speaker status notification value.
type SpeakerStatus uint8

const (
	SpeakerStatusFinished          SpeakerStatus = 0x00
	SpeakerStatusBufferWarning     SpeakerStatus = 0x01
	SpeakerStatusBufferReady       SpeakerStatus = 0x02
	SpeakerStatusPacketDisregarded SpeakerStatus = 0x10
	SpeakerStatusInvalidCommand    SpeakerStatus = 0x11
)

// String returns a lowercase snake_case name suitable for Home Assistant enum sensors.
func (s SpeakerStatus) String() string {
	switch s {
	case SpeakerStatusFinished:
		return "finished"
	case SpeakerStatusBufferWarning:
		return "buffer_warning"
	case SpeakerStatusBufferReady:
		return "buffer_ready"
	case SpeakerStatusPacketDisregarded:
		return "packet_disregarded"
	case SpeakerStatusInvalidCommand:
		return "invalid_command"
	default:
		return "unknown"
	}
}

// MicData represents a microphone packet from the Sound Service.
type MicData struct {
	Raw   []byte  // Raw ADPCM/audio packet bytes
	Level float32 // Normalized activity level (0-100%) derived from packet energy
}

const (
	scale2Q30 = 1073741824.0 // 2^30
	scale16Q16 = 65536.0     // 2^16
	scale2Q14 = 16384.0      // 2^14
	scale6Q10 = 1024.0       // 2^10
	scale11Q5 = 32.0         // 2^5
	scale12Q4 = 16.0         // 2^4
)

// ParseTemperature parses the 2-byte TES temperature characteristic (int8 integer + uint8 decimal).
func ParseTemperature(data []byte) (float32, error) {
	if len(data) < 2 {
		return 0, fmt.Errorf("temperature payload too short: got %d bytes, want >= 2", len(data))
	}
	integer := int8(data[0])
	decimal := uint8(data[1])
	if integer < 0 {
		return float32(integer) - float32(decimal)/100.0, nil
	}
	return float32(integer) + float32(decimal)/100.0, nil
}

// ParsePressure parses the 5-byte TES pressure characteristic (int32 integer + uint8 decimal, in hPa).
func ParsePressure(data []byte) (float32, error) {
	if len(data) < 5 {
		return 0, fmt.Errorf("pressure payload too short: got %d bytes, want >= 5", len(data))
	}
	integer := int32(binary.LittleEndian.Uint32(data[0:4]))
	decimal := uint8(data[4])
	if integer < 0 {
		return float32(integer) - float32(decimal)/100.0, nil
	}
	return float32(integer) + float32(decimal)/100.0, nil
}

// ParseHumidity parses the 1-byte TES humidity characteristic (uint8, 0-100%).
func ParseHumidity(data []byte) (uint8, error) {
	if len(data) < 1 {
		return 0, fmt.Errorf("humidity payload too short: got %d bytes, want >= 1", len(data))
	}
	return data[0], nil
}

// ParseGas parses the 4-byte TES air quality characteristic (uint16 eCO2 ppm + uint16 TVOC ppb).
func ParseGas(data []byte) (GasData, error) {
	if len(data) < 4 {
		return GasData{}, fmt.Errorf("gas payload too short: got %d bytes, want >= 4", len(data))
	}
	return GasData{
		ECO2: binary.LittleEndian.Uint16(data[0:2]),
		TVOC: binary.LittleEndian.Uint16(data[2:4]),
	}, nil
}

// ParseColor parses the 8-byte TES color/light characteristic (4x uint16: R, G, B, Clear).
func ParseColor(data []byte) (ColorData, error) {
	if len(data) < 8 {
		return ColorData{}, fmt.Errorf("color payload too short: got %d bytes, want >= 8", len(data))
	}
	return ColorData{
		Red:   binary.LittleEndian.Uint16(data[0:2]),
		Green: binary.LittleEndian.Uint16(data[2:4]),
		Blue:  binary.LittleEndian.Uint16(data[4:6]),
		Clear: binary.LittleEndian.Uint16(data[6:8]),
	}, nil
}

// ParseButton parses the 1-byte UIS button characteristic (0 = released, 1 = pressed).
func ParseButton(data []byte) (bool, error) {
	if len(data) < 1 {
		return false, fmt.Errorf("button payload too short: got %d bytes, want >= 1", len(data))
	}
	return data[0] == 1, nil
}

// ParseBattery parses the 1-byte standard BLE Battery Level characteristic (0-100%).
func ParseBattery(data []byte) (uint8, error) {
	if len(data) < 1 {
		return 0, fmt.Errorf("battery payload too short: got %d bytes, want >= 1", len(data))
	}
	return data[0], nil
}

// ParseFirmwareVersion parses the 3-byte TCS firmware version characteristic.
func ParseFirmwareVersion(data []byte) (FirmwareVersion, error) {
	if len(data) < 3 {
		return FirmwareVersion{}, fmt.Errorf("firmware version payload too short: got %d bytes, want >= 3", len(data))
	}
	return FirmwareVersion{
		Major: data[0],
		Minor: data[1],
		Patch: data[2],
	}, nil
}

// ParseTap parses the 2-byte TMS tap characteristic (uint8 direction + uint8 count).
func ParseTap(data []byte) (TapData, error) {
	if len(data) < 2 {
		return TapData{}, fmt.Errorf("tap payload too short: got %d bytes, want >= 2", len(data))
	}
	return TapData{
		Direction: TapDirection(data[0]),
		Count:     data[1],
	}, nil
}

// ParseOrientation parses the 1-byte TMS orientation characteristic.
func ParseOrientation(data []byte) (Orientation, error) {
	if len(data) < 1 {
		return 0, fmt.Errorf("orientation payload too short: got %d bytes, want >= 1", len(data))
	}
	return Orientation(data[0]), nil
}

// ParseQuaternion parses the 16-byte TMS quaternion characteristic (4x int32 in 2Q30 format).
func ParseQuaternion(data []byte) (QuaternionData, error) {
	if len(data) < 16 {
		return QuaternionData{}, fmt.Errorf("quaternion payload too short: got %d bytes, want >= 16", len(data))
	}
	w := int32(binary.LittleEndian.Uint32(data[0:4]))
	x := int32(binary.LittleEndian.Uint32(data[4:8]))
	y := int32(binary.LittleEndian.Uint32(data[8:12]))
	z := int32(binary.LittleEndian.Uint32(data[12:16]))
	return QuaternionData{
		W: float32(float64(w) / scale2Q30),
		X: float32(float64(x) / scale2Q30),
		Y: float32(float64(y) / scale2Q30),
		Z: float32(float64(z) / scale2Q30),
	}, nil
}

// ParseStepCounter parses the 8-byte TMS step counter characteristic (uint32 steps + uint32 time ms).
func ParseStepCounter(data []byte) (StepCounterData, error) {
	if len(data) < 8 {
		return StepCounterData{}, fmt.Errorf("step counter payload too short: got %d bytes, want >= 8", len(data))
	}
	return StepCounterData{
		Steps:  binary.LittleEndian.Uint32(data[0:4]),
		TimeMs: binary.LittleEndian.Uint32(data[4:8]),
	}, nil
}

// ParseRawMotion parses the 18-byte TMS raw data characteristic (accel 6Q10, gyro 11Q5, compass 12Q4).
func ParseRawMotion(data []byte) (RawMotionData, error) {
	if len(data) < 18 {
		return RawMotionData{}, fmt.Errorf("raw motion payload too short: got %d bytes, want >= 18", len(data))
	}
	readI16 := func(offset int) int16 {
		return int16(binary.LittleEndian.Uint16(data[offset : offset+2]))
	}
	return RawMotionData{
		Accelerometer: Vector3{
			X: float32(float64(readI16(0)) / scale6Q10),
			Y: float32(float64(readI16(2)) / scale6Q10),
			Z: float32(float64(readI16(4)) / scale6Q10),
		},
		Gyroscope: Vector3{
			X: float32(float64(readI16(6)) / scale11Q5),
			Y: float32(float64(readI16(8)) / scale11Q5),
			Z: float32(float64(readI16(10)) / scale11Q5),
		},
		Compass: Vector3{
			X: float32(float64(readI16(12)) / scale12Q4),
			Y: float32(float64(readI16(14)) / scale12Q4),
			Z: float32(float64(readI16(16)) / scale12Q4),
		},
	}, nil
}

// ParseEuler parses the 12-byte TMS Euler angles characteristic (3x int32 in 16Q16 format, degrees).
func ParseEuler(data []byte) (EulerData, error) {
	if len(data) < 12 {
		return EulerData{}, fmt.Errorf("euler payload too short: got %d bytes, want >= 12", len(data))
	}
	roll := int32(binary.LittleEndian.Uint32(data[0:4]))
	pitch := int32(binary.LittleEndian.Uint32(data[4:8]))
	yaw := int32(binary.LittleEndian.Uint32(data[8:12]))
	return EulerData{
		Roll:  float32(float64(roll) / scale16Q16),
		Pitch: float32(float64(pitch) / scale16Q16),
		Yaw:   float32(float64(yaw) / scale16Q16),
	}, nil
}

// ParseRotationMatrix parses the 18-byte TMS rotation matrix characteristic (9x int16 in 2Q14 format).
func ParseRotationMatrix(data []byte) (RotationMatrixData, error) {
	if len(data) < 18 {
		return RotationMatrixData{}, fmt.Errorf("rotation matrix payload too short: got %d bytes, want >= 18", len(data))
	}
	var out RotationMatrixData
	for i := 0; i < 9; i++ {
		raw := int16(binary.LittleEndian.Uint16(data[i*2 : i*2+2]))
		out.Values[i] = float32(float64(raw) / scale2Q14)
	}
	return out, nil
}

// ParseHeading parses the 4-byte TMS heading characteristic (int32 in 16Q16 format, degrees).
func ParseHeading(data []byte) (float32, error) {
	if len(data) < 4 {
		return 0, fmt.Errorf("heading payload too short: got %d bytes, want >= 4", len(data))
	}
	raw := int32(binary.LittleEndian.Uint32(data[0:4]))
	return float32(float64(raw) / scale16Q16), nil
}

// ParseGravity parses the 12-byte TMS gravity vector characteristic (3x IEEE-754 float32, m/s^2).
func ParseGravity(data []byte) (GravityData, error) {
	if len(data) < 12 {
		return GravityData{}, fmt.Errorf("gravity payload too short: got %d bytes, want >= 12", len(data))
	}
	return GravityData{
		X: math.Float32frombits(binary.LittleEndian.Uint32(data[0:4])),
		Y: math.Float32frombits(binary.LittleEndian.Uint32(data[4:8])),
		Z: math.Float32frombits(binary.LittleEndian.Uint32(data[8:12])),
	}, nil
}

// ParseSpeakerStatus parses the 1-byte TSS speaker status characteristic.
func ParseSpeakerStatus(data []byte) (SpeakerStatus, error) {
	if len(data) < 1 {
		return 0, fmt.Errorf("speaker status payload too short: got %d bytes, want >= 1", len(data))
	}
	return SpeakerStatus(data[0]), nil
}

// ParseMic parses a TSS microphone ADPCM packet and computes a normalized activity level (0-100%).
func ParseMic(data []byte) (MicData, error) {
	if len(data) == 0 {
		return MicData{}, fmt.Errorf("microphone payload is empty")
	}
	buf := make([]byte, len(data))
	copy(buf, data)

	// Each byte carries two 4-bit IMA-ADPCM magnitude nibbles (bits 0-2 = delta magnitude 0..7).
	// Compute RMS of the 3-bit magnitudes normalized to 0..100%.
	var sumSq float64
	samples := 0
	for _, b := range buf {
		lo := float64(b & 0x07)
		hi := float64((b >> 4) & 0x07)
		sumSq += lo*lo + hi*hi
		samples += 2
	}
	rms := math.Sqrt(sumSq / float64(samples))
	level := float32(math.Min(100.0, (rms/7.0)*100.0))

	return MicData{
		Raw:   buf,
		Level: level,
	}, nil
}

package thingy

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/go-ble/ble"
)

func almostEqual(a, b, tol float32) bool {
	return float32(math.Abs(float64(a-b))) <= tol
}

func TestParseTemperature(t *testing.T) {
	// Positive: 23.45 C
	v, err := ParseTemperature([]byte{23, 45})
	if err != nil || !almostEqual(v, 23.45, 0.001) {
		t.Fatalf("got (%v, %v), want 23.45", v, err)
	}

	// Negative: -5.25 C (int8(-5) = 0xFB, decimal = 25)
	v, err = ParseTemperature([]byte{0xFB, 25})
	if err != nil || !almostEqual(v, -5.25, 0.001) {
		t.Fatalf("got (%v, %v), want -5.25", v, err)
	}

	// Short payload
	if _, err := ParseTemperature([]byte{23}); err == nil {
		t.Fatal("expected error for short temperature payload")
	}
}

func TestParsePressure(t *testing.T) {
	buf := make([]byte, 5)
	binary.LittleEndian.PutUint32(buf[0:4], 1013)
	buf[4] = 25
	v, err := ParsePressure(buf)
	if err != nil || !almostEqual(v, 1013.25, 0.001) {
		t.Fatalf("got (%v, %v), want 1013.25", v, err)
	}
	if _, err := ParsePressure(buf[:4]); err == nil {
		t.Fatal("expected error for short pressure payload")
	}
}

func TestParseHumidityAndBatteryAndButton(t *testing.T) {
	if h, err := ParseHumidity([]byte{55}); err != nil || h != 55 {
		t.Fatalf("humidity: got (%v, %v), want 55", h, err)
	}
	if _, err := ParseHumidity(nil); err == nil {
		t.Fatal("expected error for empty humidity payload")
	}

	if b, err := ParseBattery([]byte{87}); err != nil || b != 87 {
		t.Fatalf("battery: got (%v, %v), want 87", b, err)
	}
	if _, err := ParseBattery(nil); err == nil {
		t.Fatal("expected error for empty battery payload")
	}

	if pressed, err := ParseButton([]byte{1}); err != nil || !pressed {
		t.Fatalf("button pressed: got (%v, %v), want true", pressed, err)
	}
	if pressed, err := ParseButton([]byte{0}); err != nil || pressed {
		t.Fatalf("button released: got (%v, %v), want false", pressed, err)
	}
	if _, err := ParseButton(nil); err == nil {
		t.Fatal("expected error for empty button payload")
	}
}

func TestParseGasAndColor(t *testing.T) {
	gasBuf := make([]byte, 4)
	binary.LittleEndian.PutUint16(gasBuf[0:2], 450)
	binary.LittleEndian.PutUint16(gasBuf[2:4], 12)
	g, err := ParseGas(gasBuf)
	if err != nil || g.ECO2 != 450 || g.TVOC != 12 {
		t.Fatalf("gas: got (%+v, %v)", g, err)
	}
	if _, err := ParseGas(gasBuf[:3]); err == nil {
		t.Fatal("expected error for short gas payload")
	}

	colBuf := make([]byte, 8)
	binary.LittleEndian.PutUint16(colBuf[0:2], 100)
	binary.LittleEndian.PutUint16(colBuf[2:4], 200)
	binary.LittleEndian.PutUint16(colBuf[4:6], 300)
	binary.LittleEndian.PutUint16(colBuf[6:8], 600)
	c, err := ParseColor(colBuf)
	if err != nil || c.Red != 100 || c.Green != 200 || c.Blue != 300 || c.Clear != 600 {
		t.Fatalf("color: got (%+v, %v)", c, err)
	}
	if _, err := ParseColor(colBuf[:7]); err == nil {
		t.Fatal("expected error for short color payload")
	}
}

func TestParseFirmwareVersion(t *testing.T) {
	fw, err := ParseFirmwareVersion([]byte{2, 2, 0})
	if err != nil || fw.String() != "2.2.0" {
		t.Fatalf("firmware: got (%+v, %v), want 2.2.0", fw, err)
	}
	if _, err := ParseFirmwareVersion([]byte{2, 2}); err == nil {
		t.Fatal("expected error for short firmware payload")
	}
}

func TestParseTapAndOrientation(t *testing.T) {
	tap, err := ParseTap([]byte{byte(TapZUp), 2})
	if err != nil || tap.Direction != TapZUp || tap.Direction.String() != "z_up" || tap.Count != 2 {
		t.Fatalf("tap: got (%+v, %v)", tap, err)
	}
	if _, err := ParseTap([]byte{1}); err == nil {
		t.Fatal("expected error for short tap payload")
	}

	ori, err := ParseOrientation([]byte{byte(OrientationLandscape)})
	if err != nil || ori != OrientationLandscape || ori.String() != "landscape" {
		t.Fatalf("orientation: got (%v, %v)", ori, err)
	}
	if _, err := ParseOrientation(nil); err == nil {
		t.Fatal("expected error for empty orientation payload")
	}
}

func TestParseQuaternion(t *testing.T) {
	buf := make([]byte, 16)
	// W = 1.0 (1<<30), X = -0.5 (-(1<<29)), Y = 0.25 (1<<28), Z = 0.0
	wVal := int32(1 << 30)
	xVal := int32(-(1 << 29))
	yVal := int32(1 << 28)
	binary.LittleEndian.PutUint32(buf[0:4], uint32(wVal))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(xVal))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(yVal))
	binary.LittleEndian.PutUint32(buf[12:16], 0)

	q, err := ParseQuaternion(buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !almostEqual(q.W, 1.0, 0.0001) || !almostEqual(q.X, -0.5, 0.0001) || !almostEqual(q.Y, 0.25, 0.0001) || !almostEqual(q.Z, 0.0, 0.0001) {
		t.Fatalf("quaternion: got %+v", q)
	}
	if _, err := ParseQuaternion(buf[:15]); err == nil {
		t.Fatal("expected error for short quaternion payload")
	}
}

func TestParseStepCounter(t *testing.T) {
	buf := make([]byte, 8)
	binary.LittleEndian.PutUint32(buf[0:4], 1234)
	binary.LittleEndian.PutUint32(buf[4:8], 567890)
	s, err := ParseStepCounter(buf)
	if err != nil || s.Steps != 1234 || s.TimeMs != 567890 {
		t.Fatalf("step counter: got (%+v, %v)", s, err)
	}
	if _, err := ParseStepCounter(buf[:7]); err == nil {
		t.Fatal("expected error for short step counter payload")
	}
}

func TestParseRawMotion(t *testing.T) {
	buf := make([]byte, 18)
	putI16 := func(offset int, v int16) {
		binary.LittleEndian.PutUint16(buf[offset:offset+2], uint16(v))
	}
	// Accel 6Q10: X=1.0g (1024), Y=-0.5g (-512), Z=0.0g (0)
	putI16(0, 1024)
	putI16(2, -512)
	putI16(4, 0)
	// Gyro 11Q5: X=10.0 (320), Y=-5.5 (-176), Z=1.0 (32)
	putI16(6, 320)
	putI16(8, -176)
	putI16(10, 32)
	// Compass 12Q4: X=25.0 (400), Y=-12.5 (-200), Z=40.0 (640)
	putI16(12, 400)
	putI16(14, -200)
	putI16(16, 640)

	r, err := ParseRawMotion(buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !almostEqual(r.Accelerometer.X, 1.0, 0.001) || !almostEqual(r.Accelerometer.Y, -0.5, 0.001) {
		t.Fatalf("accel: got %+v", r.Accelerometer)
	}
	if !almostEqual(r.Gyroscope.X, 10.0, 0.001) || !almostEqual(r.Gyroscope.Y, -5.5, 0.001) || !almostEqual(r.Gyroscope.Z, 1.0, 0.001) {
		t.Fatalf("gyro: got %+v", r.Gyroscope)
	}
	if !almostEqual(r.Compass.X, 25.0, 0.001) || !almostEqual(r.Compass.Y, -12.5, 0.001) || !almostEqual(r.Compass.Z, 40.0, 0.001) {
		t.Fatalf("compass: got %+v", r.Compass)
	}
	if _, err := ParseRawMotion(buf[:17]); err == nil {
		t.Fatal("expected error for short raw motion payload")
	}
}

func TestParseEulerAndHeading(t *testing.T) {
	buf := make([]byte, 12)
	// Roll = 45.5, Pitch = -12.25, Yaw = 180.0 (16Q16)
	rollVal := int32(45.5 * 65536)
	pitchVal := int32(-12.25 * 65536)
	yawVal := int32(180.0 * 65536)
	binary.LittleEndian.PutUint32(buf[0:4], uint32(rollVal))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(pitchVal))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(yawVal))
	e, err := ParseEuler(buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !almostEqual(e.Roll, 45.5, 0.001) || !almostEqual(e.Pitch, -12.25, 0.001) || !almostEqual(e.Yaw, 180.0, 0.001) {
		t.Fatalf("euler: got %+v", e)
	}
	if _, err := ParseEuler(buf[:11]); err == nil {
		t.Fatal("expected error for short euler payload")
	}

	hBuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(hBuf, uint32(int32(270.75*65536)))
	h, err := ParseHeading(hBuf)
	if err != nil || !almostEqual(h, 270.75, 0.001) {
		t.Fatalf("heading: got (%v, %v), want 270.75", h, err)
	}
	if _, err := ParseHeading(hBuf[:3]); err == nil {
		t.Fatal("expected error for short heading payload")
	}
}

func TestParseRotationMatrix(t *testing.T) {
	buf := make([]byte, 18)
	// Identity matrix in 2Q14 (1.0 = 16384)
	vals := [9]int16{16384, 0, 0, 0, 16384, 0, 0, 0, -16384}
	for i, v := range vals {
		binary.LittleEndian.PutUint16(buf[i*2:i*2+2], uint16(v))
	}
	m, err := ParseRotationMatrix(buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !almostEqual(m.Values[0], 1.0, 0.001) || !almostEqual(m.Values[4], 1.0, 0.001) || !almostEqual(m.Values[8], -1.0, 0.001) {
		t.Fatalf("rotation matrix: got %+v", m)
	}
	if _, err := ParseRotationMatrix(buf[:17]); err == nil {
		t.Fatal("expected error for short rotation matrix payload")
	}
}

func TestParseGravity(t *testing.T) {
	buf := make([]byte, 12)
	binary.LittleEndian.PutUint32(buf[0:4], math.Float32bits(0.12))
	binary.LittleEndian.PutUint32(buf[4:8], math.Float32bits(-0.34))
	binary.LittleEndian.PutUint32(buf[8:12], math.Float32bits(9.81))
	g, err := ParseGravity(buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !almostEqual(g.X, 0.12, 0.001) || !almostEqual(g.Y, -0.34, 0.001) || !almostEqual(g.Z, 9.81, 0.001) {
		t.Fatalf("gravity: got %+v", g)
	}
	if _, err := ParseGravity(buf[:11]); err == nil {
		t.Fatal("expected error for short gravity payload")
	}
}

func TestParseSpeakerStatusAndMic(t *testing.T) {
	s, err := ParseSpeakerStatus([]byte{byte(SpeakerStatusBufferReady)})
	if err != nil || s != SpeakerStatusBufferReady || s.String() != "buffer_ready" {
		t.Fatalf("speaker status: got (%v, %v)", s, err)
	}
	if _, err := ParseSpeakerStatus(nil); err == nil {
		t.Fatal("expected error for empty speaker status payload")
	}

	// Silence (all zeros)
	m, err := ParseMic([]byte{0x00, 0x00, 0x00, 0x00})
	if err != nil || m.Level != 0 {
		t.Fatalf("mic silence: got (%+v, %v)", m, err)
	}
	// Max magnitude nibbles (0x77)
	m, err = ParseMic([]byte{0x77, 0x77})
	if err != nil || !almostEqual(m.Level, 100.0, 0.01) {
		t.Fatalf("mic max: got (%+v, %v)", m, err)
	}
	if _, err := ParseMic(nil); err == nil {
		t.Fatal("expected error for empty mic payload")
	}
}

func TestFormattedMAC(t *testing.T) {
	th := &Thingy{mac: "aabbccddeeff"}
	if got := th.FormattedMAC(); got != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("got %q, want aa:bb:cc:dd:ee:ff", got)
	}
	// CoreBluetooth UUID on macOS should return empty string
	thUUID := &Thingy{mac: "1234567890abcdef1234567890abcdef"}
	if got := thUUID.FormattedMAC(); got != "" {
		t.Fatalf("got %q, want empty string for UUID", got)
	}
}

type fakeAdvertisement struct {
	name     string
	services []ble.UUID
}

func (f fakeAdvertisement) LocalName() string                   { return f.name }
func (f fakeAdvertisement) ManufacturerData() []byte            { return nil }
func (f fakeAdvertisement) ServiceData() []ble.ServiceData      { return nil }
func (f fakeAdvertisement) Services() []ble.UUID                { return f.services }
func (f fakeAdvertisement) OverflowService() []ble.UUID         { return nil }
func (f fakeAdvertisement) TxPowerLevel() int                   { return 0 }
func (f fakeAdvertisement) Connectable() bool                   { return true }
func (f fakeAdvertisement) SolicitedService() []ble.UUID        { return nil }
func (f fakeAdvertisement) RSSI() int                           { return -50 }
func (f fakeAdvertisement) Addr() ble.Addr                      { return ble.NewAddr("aa:bb:cc:dd:ee:ff") }

func TestIsThingyAdvertisement(t *testing.T) {
	// Matches by TCS service UUID even with a custom device name
	advByUUID := fakeAdvertisement{
		name:     "Office Sensor",
		services: []ble.UUID{ble.MustParse(TCS_UUID)},
	}
	if !IsThingyAdvertisement(advByUUID) {
		t.Fatal("expected advertisement with TCS_UUID to match Thingy:52")
	}

	// Matches by default Thingy name
	advByName := fakeAdvertisement{name: "Thingy"}
	if !IsThingyAdvertisement(advByName) {
		t.Fatal("expected advertisement named Thingy to match Thingy:52")
	}

	// Unrelated BLE peripheral should not match
	other := fakeAdvertisement{
		name:     "Random Beacon",
		services: []ble.UUID{ble.MustParse("180f")},
	}
	if IsThingyAdvertisement(other) {
		t.Fatal("unrelated BLE device should not match Thingy:52")
	}
}

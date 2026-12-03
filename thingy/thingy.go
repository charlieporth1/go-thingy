package thingy

import (
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/go-ble/ble"
	"github.com/go-ble/ble/examples/lib/dev"
)

const (
	// Standard Bluetooth SIG Battery Service
	BAS_UUID               = "180f"
	BAS_BATTERY_LEVEL_UUID = "2a19"

	// Thingy Configuration Service (TCS)
	TCS_UUID             = "ef6801009b3549339b1052ffa9740042"
	TCS_DEVICE_NAME_UUID = "ef6801019b3549339b1052ffa9740042"
	TCS_ADV_PARAMS_UUID  = "ef6801029b3549339b1052ffa9740042"
	TCS_CONN_PARAMS_UUID = "ef6801049b3549339b1052ffa9740042"
	TCS_EDDYSTONE_UUID   = "ef6801059b3549339b1052ffa9740042"
	TCS_CLOUD_TOKEN_UUID = "ef6801069b3549339b1052ffa9740042"
	TCS_FW_VERSION_UUID  = "ef6801079b3549339b1052ffa9740042"
	TCS_MTU_UUID         = "ef6801089b3549339b1052ffa9740042"

	// Thingy Environment Service (TES)
	TES_UUID       = "ef6802009b3549339b1052ffa9740042"
	TES_TEMP_UUID  = "ef6802019b3549339b1052ffa9740042"
	TES_PRESS_UUID = "ef6802029b3549339b1052ffa9740042"
	TES_HUMID_UUID = "ef6802039b3549339b1052ffa9740042"
	TES_GAS_UUID   = "ef6802049b3549339b1052ffa9740042"
	TES_COLOR_UUID = "ef6802059b3549339b1052ffa9740042"
	TES_CONF_UUID  = "ef6802069b3549339b1052ffa9740042"

	// Thingy User Interface Service (UIS)
	UIS_UUID     = "ef6803009b3549339b1052ffa9740042"
	UIS_LED_UUID = "ef6803019b3549339b1052ffa9740042"
	UIS_BTN_UUID = "ef6803029b3549339b1052ffa9740042"
	UIS_PIN_UUID = "ef6803039b3549339b1052ffa9740042"

	// Thingy Motion Service (TMS)
	TMS_UUID              = "ef6804009b3549339b1052ffa9740042"
	TMS_CONF_UUID         = "ef6804019b3549339b1052ffa9740042"
	TMS_TAP_UUID          = "ef6804029b3549339b1052ffa9740042"
	TMS_ORIENTATION_UUID  = "ef6804039b3549339b1052ffa9740042"
	TMS_QUATERNION_UUID   = "ef6804049b3549339b1052ffa9740042"
	TMS_STEP_COUNTER_UUID = "ef6804059b3549339b1052ffa9740042"
	TMS_RAW_DATA_UUID     = "ef6804069b3549339b1052ffa9740042"
	TMS_EULER_UUID        = "ef6804079b3549339b1052ffa9740042"
	TMS_ROTATION_UUID     = "ef6804089b3549339b1052ffa9740042"
	TMS_HEADING_UUID      = "ef6804099b3549339b1052ffa9740042"
	TMS_GRAVITY_UUID      = "ef68040a9b3549339b1052ffa9740042"

	// Thingy Sound Service (TSS)
	TSS_UUID              = "ef6805009b3549339b1052ffa9740042"
	TSS_CONF_UUID         = "ef6805019b3549339b1052ffa9740042"
	TSS_SPEAKER_DATA_UUID = "ef6805029b3549339b1052ffa9740042"
	TSS_SPEAKER_STAT_UUID = "ef6805039b3549339b1052ffa9740042"
	TSS_MIC_UUID          = "ef6805049b3549339b1052ffa9740042"
)

var (
	initBLEOnce sync.Once
	initBLEErr  error
)

func ensureBLEDevice() error {
	initBLEOnce.Do(func() {
		d, err := dev.NewDevice("default")
		if err != nil {
			initBLEErr = err
			return
		}
		ble.SetDefaultDevice(d)
	})
	return initBLEErr
}

// Thingy represents a connected Nordic Thingy:52 BLE peripheral.
type Thingy struct {
	cln     ble.Client
	profile *ble.Profile
	name    string
	rawAddr string
	mac     string

	mu     sync.RWMutex
	closed bool

	// Environment Service notifications
	TempNotif  chan float32
	PressNotif chan float32
	HumidNotif chan uint8
	GasNotif   chan GasData
	ColorNotif chan ColorData

	// User Interface Service notifications
	BtnNotif chan bool

	// Battery Service notifications
	BatteryNotif chan uint8

	// Motion Service notifications
	TapNotif            chan TapData
	OrientationNotif    chan Orientation
	QuaternionNotif     chan QuaternionData
	StepCounterNotif    chan StepCounterData
	RawMotionNotif      chan RawMotionData
	EulerNotif          chan EulerData
	RotationMatrixNotif chan RotationMatrixData
	HeadingNotif        chan float32
	GravityNotif        chan GravityData

	// Sound Service notifications
	SpeakerStatusNotif chan SpeakerStatus
	MicNotif           chan MicData
}

var tcsServiceUUID = ble.MustParse(TCS_UUID)

// IsThingyAdvertisement reports whether a BLE advertisement belongs to a Nordic Thingy:52
// by checking for the Thingy Configuration Service UUID or a "Thingy" local name.
func IsThingyAdvertisement(a ble.Advertisement) bool {
	for _, svc := range a.Services() {
		if svc.Equal(tcsServiceUUID) {
			return true
		}
	}
	return strings.Contains(strings.ToUpper(a.LocalName()), "THINGY")
}

// New connects to a Thingy:52 peripheral whose advertised local name contains deviceName,
// or auto-discovers any nearby Thingy:52 when deviceName is empty, using a 60-second timeout.
func New(deviceName string) (*Thingy, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return NewWithContext(ctx, deviceName)
}

// NewWithContext connects to a Thingy:52 peripheral whose advertised local name contains deviceName.
// If deviceName is empty, it auto-discovers any nearby Thingy:52 advertising the Thingy Configuration Service.
func NewWithContext(ctx context.Context, deviceName string) (*Thingy, error) {
	if err := ensureBLEDevice(); err != nil {
		return nil, fmt.Errorf("failed to initialize BLE device: %w", err)
	}

	target := strings.TrimSpace(deviceName)
	var discoveredName string
	var nameMu sync.Mutex

	filter := func(a ble.Advertisement) bool {
		matched := false
		if target == "" {
			matched = IsThingyAdvertisement(a)
		} else {
			matched = strings.Contains(strings.ToUpper(a.LocalName()), strings.ToUpper(target))
		}
		if matched {
			nameMu.Lock()
			discoveredName = strings.TrimSpace(a.LocalName())
			nameMu.Unlock()
		}
		return matched
	}

	cln, err := ble.Connect(ctx, filter)
	if err != nil {
		return nil, err
	}

	p, err := cln.DiscoverProfile(true)
	if err != nil {
		_ = cln.CancelConnection()
		return nil, err
	}

	rawAddr := strings.ToLower(cln.Addr().String())
	mac := strings.ReplaceAll(rawAddr, ":", "")
	mac = strings.ReplaceAll(mac, "-", "")

	nameMu.Lock()
	advName := discoveredName
	nameMu.Unlock()
	if advName == "" {
		advName = strings.TrimSpace(cln.Name())
	}

	t := &Thingy{
		cln:     cln,
		profile: p,
		name:    advName,
		rawAddr: rawAddr,
		mac:     mac,

		TempNotif:  make(chan float32, 16),
		PressNotif: make(chan float32, 16),
		HumidNotif: make(chan uint8, 16),
		GasNotif:   make(chan GasData, 16),
		ColorNotif: make(chan ColorData, 16),

		BtnNotif: make(chan bool, 16),

		BatteryNotif: make(chan uint8, 16),

		TapNotif:            make(chan TapData, 16),
		OrientationNotif:    make(chan Orientation, 16),
		QuaternionNotif:     make(chan QuaternionData, 16),
		StepCounterNotif:    make(chan StepCounterData, 16),
		RawMotionNotif:      make(chan RawMotionData, 16),
		EulerNotif:          make(chan EulerData, 16),
		RotationMatrixNotif: make(chan RotationMatrixData, 16),
		HeadingNotif:        make(chan float32, 16),
		GravityNotif:        make(chan GravityData, 16),

		SpeakerStatusNotif: make(chan SpeakerStatus, 16),
		MicNotif:           make(chan MicData, 16),
	}

	go func() {
		<-cln.Disconnected()
		t.closeChannels()
	}()

	return t, nil
}

func (t *Thingy) closeChannels() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.closed = true
	close(t.TempNotif)
	close(t.PressNotif)
	close(t.HumidNotif)
	close(t.GasNotif)
	close(t.ColorNotif)
	close(t.BtnNotif)
	close(t.BatteryNotif)
	close(t.TapNotif)
	close(t.OrientationNotif)
	close(t.QuaternionNotif)
	close(t.StepCounterNotif)
	close(t.RawMotionNotif)
	close(t.EulerNotif)
	close(t.RotationMatrixNotif)
	close(t.HeadingNotif)
	close(t.GravityNotif)
	close(t.SpeakerStatusNotif)
	close(t.MicNotif)
}

func sendNonBlocking[T any](t *Thingy, ch chan T, val T) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.closed {
		return
	}
	select {
	case ch <- val:
	default:
		// Drop oldest and enqueue latest if buffer is full, keeping BLE callback non-blocking.
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- val:
		default:
		}
	}
}

// Name returns the advertised BLE local name of the Thingy:52, if available.
func (t *Thingy) Name() string {
	return t.name
}

// MAC returns the separator-free address identifier of the Thingy:52 (e.g. "aabbccddeeff").
func (t *Thingy) MAC() string {
	return t.mac
}

// FormattedMAC returns the colon-separated 6-byte MAC address if the BLE peripheral address
// is a standard 48-bit MAC (e.g. Linux BlueZ), or empty string if it is a platform UUID (e.g. macOS CoreBluetooth).
func (t *Thingy) FormattedMAC() string {
	if len(t.mac) != 12 {
		return ""
	}
	for _, r := range t.mac {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return ""
		}
	}
	return fmt.Sprintf("%s:%s:%s:%s:%s:%s",
		t.mac[0:2], t.mac[2:4], t.mac[4:6], t.mac[6:8], t.mac[8:10], t.mac[10:12])
}

// Disconnected returns a channel that is closed when the BLE connection drops.
func (t *Thingy) Disconnected() <-chan struct{} {
	return t.cln.Disconnected()
}

// Disconnect cancels the BLE connection.
func (t *Thingy) Disconnect() {
	_ = t.cln.CancelConnection()
}

func (t *Thingy) getCharacteristic(serviceUUID, charUUID string) (*ble.Characteristic, error) {
	sUUID := ble.MustParse(serviceUUID)
	cUUID := ble.MustParse(charUUID)

	for _, s := range t.profile.Services {
		if s.UUID.Equal(sUUID) {
			for _, c := range s.Characteristics {
				if c.UUID.Equal(cUUID) {
					return c, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("characteristic %s not found in service %s", charUUID, serviceUUID)
}

func (t *Thingy) subscribe(serviceUUID, charUUID string, handler ble.NotificationHandler) error {
	c, err := t.getCharacteristic(serviceUUID, charUUID)
	if err != nil {
		return err
	}
	return t.cln.Subscribe(c, false, handler)
}

func (t *Thingy) unsubscribe(serviceUUID, charUUID string) error {
	c, err := t.getCharacteristic(serviceUUID, charUUID)
	if err != nil {
		return err
	}
	return t.cln.Unsubscribe(c, false)
}

// --- Configuration Service Reads ---

// ReadDeviceName reads the configured device name from the Thingy Configuration Service.
func (t *Thingy) ReadDeviceName() (string, error) {
	c, err := t.getCharacteristic(TCS_UUID, TCS_DEVICE_NAME_UUID)
	if err != nil {
		return "", err
	}
	data, err := t.cln.ReadCharacteristic(c)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(strings.TrimSpace(string(data)), "\x00"), nil
}

// ReadFirmwareVersion reads the Thingy:52 firmware version from the Configuration Service.
func (t *Thingy) ReadFirmwareVersion() (FirmwareVersion, error) {
	c, err := t.getCharacteristic(TCS_UUID, TCS_FW_VERSION_UUID)
	if err != nil {
		return FirmwareVersion{}, err
	}
	data, err := t.cln.ReadCharacteristic(c)
	if err != nil {
		return FirmwareVersion{}, err
	}
	return ParseFirmwareVersion(data)
}

// --- Battery Service ---

// ReadBatteryLevel reads the current battery percentage (0-100%) from the Battery Service.
func (t *Thingy) ReadBatteryLevel() (uint8, error) {
	c, err := t.getCharacteristic(BAS_UUID, BAS_BATTERY_LEVEL_UUID)
	if err != nil {
		return 0, err
	}
	data, err := t.cln.ReadCharacteristic(c)
	if err != nil {
		return 0, err
	}
	return ParseBattery(data)
}

func (t *Thingy) onBatteryNotif(data []byte) {
	v, err := ParseBattery(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.BatteryNotif, v)
}

func (t *Thingy) BatteryEnable() error {
	return t.subscribe(BAS_UUID, BAS_BATTERY_LEVEL_UUID, t.onBatteryNotif)
}

func (t *Thingy) BatteryDisable() error {
	return t.unsubscribe(BAS_UUID, BAS_BATTERY_LEVEL_UUID)
}

// --- Environment Service ---

// EnsureEnvironmentConfig reads the Thingy:52 Environment Configuration characteristic
// and ensures temperature, pressure, and humidity notification intervals are within 100..10000ms (default 2000ms).
func (t *Thingy) EnsureEnvironmentConfig() error {
	c, err := t.getCharacteristic(TES_UUID, TES_CONF_UUID)
	if err != nil {
		return err
	}
	data, err := t.cln.ReadCharacteristic(c)
	if err != nil {
		return err
	}
	if len(data) < 6 {
		return fmt.Errorf("environment config too short: %d bytes", len(data))
	}
	updated := make([]byte, len(data))
	copy(updated, data)

	tempMs := binary.LittleEndian.Uint16(updated[0:2])
	pressMs := binary.LittleEndian.Uint16(updated[2:4])
	humidMs := binary.LittleEndian.Uint16(updated[4:6])
	log.Printf("thingy: TES_CONF intervals: temp=%dms press=%dms humid=%dms", tempMs, pressMs, humidMs)

	changed := false
	if tempMs < 100 || tempMs > 10000 {
		binary.LittleEndian.PutUint16(updated[0:2], 2000)
		changed = true
	}
	if pressMs < 50 || pressMs > 10000 {
		binary.LittleEndian.PutUint16(updated[2:4], 2000)
		changed = true
	}
	if humidMs < 100 || humidMs > 10000 {
		binary.LittleEndian.PutUint16(updated[4:6], 2000)
		changed = true
	}
	if !changed {
		return nil
	}
	log.Printf("thingy: updating TES_CONF intervals to 2000ms for out-of-range environment sensors")
	return t.cln.WriteCharacteristic(c, updated, false)
}

func (t *Thingy) onTempNotif(data []byte) {
	v, err := ParseTemperature(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.TempNotif, v)
}

func (t *Thingy) onPressNotif(data []byte) {
	v, err := ParsePressure(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.PressNotif, v)
}

func (t *Thingy) onHumidNotif(data []byte) {
	v, err := ParseHumidity(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.HumidNotif, v)
}

func (t *Thingy) onGasNotif(data []byte) {
	v, err := ParseGas(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.GasNotif, v)
}

func (t *Thingy) onColorNotif(data []byte) {
	v, err := ParseColor(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.ColorNotif, v)
}

func (t *Thingy) TemperatureEnable() error {
	return t.subscribe(TES_UUID, TES_TEMP_UUID, t.onTempNotif)
}

func (t *Thingy) TemperatureDisable() error {
	return t.unsubscribe(TES_UUID, TES_TEMP_UUID)
}

func (t *Thingy) PressureEnable() error {
	return t.subscribe(TES_UUID, TES_PRESS_UUID, t.onPressNotif)
}

func (t *Thingy) PressureDisable() error {
	return t.unsubscribe(TES_UUID, TES_PRESS_UUID)
}

func (t *Thingy) HumidityEnable() error {
	return t.subscribe(TES_UUID, TES_HUMID_UUID, t.onHumidNotif)
}

func (t *Thingy) HumidityDisable() error {
	return t.unsubscribe(TES_UUID, TES_HUMID_UUID)
}

func (t *Thingy) GasEnable() error {
	return t.subscribe(TES_UUID, TES_GAS_UUID, t.onGasNotif)
}

func (t *Thingy) GasDisable() error {
	return t.unsubscribe(TES_UUID, TES_GAS_UUID)
}

func (t *Thingy) ColorEnable() error {
	return t.subscribe(TES_UUID, TES_COLOR_UUID, t.onColorNotif)
}

func (t *Thingy) ColorDisable() error {
	return t.unsubscribe(TES_UUID, TES_COLOR_UUID)
}

// --- User Interface Service ---

func (t *Thingy) onBtnNotif(data []byte) {
	v, err := ParseButton(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.BtnNotif, v)
}

func (t *Thingy) ButtonEnable() error {
	return t.subscribe(UIS_UUID, UIS_BTN_UUID, t.onBtnNotif)
}

func (t *Thingy) ButtonDisable() error {
	return t.unsubscribe(UIS_UUID, UIS_BTN_UUID)
}

// --- Motion Service ---

func (t *Thingy) onTapNotif(data []byte) {
	v, err := ParseTap(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.TapNotif, v)
}

func (t *Thingy) onOrientationNotif(data []byte) {
	v, err := ParseOrientation(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.OrientationNotif, v)
}

func (t *Thingy) onQuaternionNotif(data []byte) {
	v, err := ParseQuaternion(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.QuaternionNotif, v)
}

func (t *Thingy) onStepCounterNotif(data []byte) {
	v, err := ParseStepCounter(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.StepCounterNotif, v)
}

func (t *Thingy) onRawMotionNotif(data []byte) {
	v, err := ParseRawMotion(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.RawMotionNotif, v)
}

func (t *Thingy) onEulerNotif(data []byte) {
	v, err := ParseEuler(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.EulerNotif, v)
}

func (t *Thingy) onRotationMatrixNotif(data []byte) {
	v, err := ParseRotationMatrix(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.RotationMatrixNotif, v)
}

func (t *Thingy) onHeadingNotif(data []byte) {
	v, err := ParseHeading(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.HeadingNotif, v)
}

func (t *Thingy) onGravityNotif(data []byte) {
	v, err := ParseGravity(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.GravityNotif, v)
}

func (t *Thingy) TapEnable() error {
	return t.subscribe(TMS_UUID, TMS_TAP_UUID, t.onTapNotif)
}

func (t *Thingy) TapDisable() error {
	return t.unsubscribe(TMS_UUID, TMS_TAP_UUID)
}

func (t *Thingy) OrientationEnable() error {
	return t.subscribe(TMS_UUID, TMS_ORIENTATION_UUID, t.onOrientationNotif)
}

func (t *Thingy) OrientationDisable() error {
	return t.unsubscribe(TMS_UUID, TMS_ORIENTATION_UUID)
}

func (t *Thingy) QuaternionEnable() error {
	return t.subscribe(TMS_UUID, TMS_QUATERNION_UUID, t.onQuaternionNotif)
}

func (t *Thingy) QuaternionDisable() error {
	return t.unsubscribe(TMS_UUID, TMS_QUATERNION_UUID)
}

func (t *Thingy) StepCounterEnable() error {
	return t.subscribe(TMS_UUID, TMS_STEP_COUNTER_UUID, t.onStepCounterNotif)
}

func (t *Thingy) StepCounterDisable() error {
	return t.unsubscribe(TMS_UUID, TMS_STEP_COUNTER_UUID)
}

func (t *Thingy) RawDataEnable() error {
	return t.subscribe(TMS_UUID, TMS_RAW_DATA_UUID, t.onRawMotionNotif)
}

func (t *Thingy) RawDataDisable() error {
	return t.unsubscribe(TMS_UUID, TMS_RAW_DATA_UUID)
}

func (t *Thingy) EulerEnable() error {
	return t.subscribe(TMS_UUID, TMS_EULER_UUID, t.onEulerNotif)
}

func (t *Thingy) EulerDisable() error {
	return t.unsubscribe(TMS_UUID, TMS_EULER_UUID)
}

func (t *Thingy) RotationMatrixEnable() error {
	return t.subscribe(TMS_UUID, TMS_ROTATION_UUID, t.onRotationMatrixNotif)
}

func (t *Thingy) RotationMatrixDisable() error {
	return t.unsubscribe(TMS_UUID, TMS_ROTATION_UUID)
}

func (t *Thingy) HeadingEnable() error {
	return t.subscribe(TMS_UUID, TMS_HEADING_UUID, t.onHeadingNotif)
}

func (t *Thingy) HeadingDisable() error {
	return t.unsubscribe(TMS_UUID, TMS_HEADING_UUID)
}

func (t *Thingy) GravityEnable() error {
	return t.subscribe(TMS_UUID, TMS_GRAVITY_UUID, t.onGravityNotif)
}

func (t *Thingy) GravityDisable() error {
	return t.unsubscribe(TMS_UUID, TMS_GRAVITY_UUID)
}

// --- Sound Service ---

func (t *Thingy) onSpeakerStatusNotif(data []byte) {
	v, err := ParseSpeakerStatus(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.SpeakerStatusNotif, v)
}

func (t *Thingy) onMicNotif(data []byte) {
	v, err := ParseMic(data)
	if err != nil {
		log.Printf("thingy: %v", err)
		return
	}
	sendNonBlocking(t, t.MicNotif, v)
}

func (t *Thingy) SpeakerStatusEnable() error {
	return t.subscribe(TSS_UUID, TSS_SPEAKER_STAT_UUID, t.onSpeakerStatusNotif)
}

func (t *Thingy) SpeakerStatusDisable() error {
	return t.unsubscribe(TSS_UUID, TSS_SPEAKER_STAT_UUID)
}

func (t *Thingy) MicrophoneEnable() error {
	return t.subscribe(TSS_UUID, TSS_MIC_UUID, t.onMicNotif)
}

func (t *Thingy) MicrophoneDisable() error {
	return t.unsubscribe(TSS_UUID, TSS_MIC_UUID)
}

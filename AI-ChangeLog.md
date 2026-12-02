# AI ChangeLog

All notable changes made to modernize `go-thingy` for full Nordic Thingy:52 sensor support and compatibility with the latest Home Assistant MQTT Discovery protocol (2025/2026+).

## [2.0.0] - 2026-12-01

### Added

#### Full Nordic Thingy:52 Sensor Support (`thingy/parsers.go`, `thingy/thingy.go`)
- **Battery Service (Standard BLE `0x180F` / `0x2A19`)**:
  - Added `BatteryNotif`, `BatteryEnable()`, `BatteryDisable()`, and `ReadBatteryLevel()`.
- **Thingy Configuration Service (TCS `ef680100-...`)**:
  - Added TCS characteristic UUID constants and `ReadFirmwareVersion()` (`FirmwareVersion` struct) to populate Home Assistant's `sw_version` device metadata.
- **Thingy Environment Service (TES `ef680200-...`)**:
  - Wired `Color` (Red, Green, Blue, Clear) into the MQTT bridge (previously only in the library).
  - Replaced anonymous structs with exported `GasData` and `ColorData` types.
- **Thingy User Interface Service (UIS `ef680300-...`)**:
  - Wired `Button` into the MQTT bridge as a Home Assistant `binary_sensor`.
- **Thingy Motion Service (TMS `ef680400-...`)**:
  - Added **Tap** (`TapNotif`, `TapEnable/Disable`, `TapData`, `TapDirection` enum).
  - Added **Orientation** (`OrientationNotif`, `OrientationEnable/Disable`, `Orientation` enum).
  - Added **Quaternion** (`QuaternionNotif`, `QuaternionEnable/Disable`, `QuaternionData`, 2Q30 fixed-point).
  - Added **Step Counter / Pedometer** (`StepCounterNotif`, `StepCounterEnable/Disable`, `StepCounterData`).
  - Added **Raw IMU Data** (`RawMotionNotif`, `RawDataEnable/Disable`, `RawMotionData` with Accelerometer 6Q10 in `g`, Gyroscope 11Q5 in `°/s`, Compass 12Q4 in `µT`).
  - Added **Euler Angles** (`EulerNotif`, `EulerEnable/Disable`, `EulerData` Roll/Pitch/Yaw 16Q16 in `°`).
  - Added **Rotation Matrix** (`RotationMatrixNotif`, `RotationMatrixEnable/Disable`, `RotationMatrixData` 3×3 2Q14).
  - Added **Heading** (`HeadingNotif`, `HeadingEnable/Disable`, 16Q16 in `°`).
  - Added **Gravity Vector** (`GravityNotif`, `GravityEnable/Disable`, `GravityData` IEEE-754 float32 in `m/s²`).
- **Thingy Sound Service (TSS `ef680500-...`)**:
  - Added **Speaker Status** (`SpeakerStatusNotif`, `SpeakerStatusEnable/Disable`, `SpeakerStatus` enum).
  - Added **Microphone** (`MicNotif`, `MicrophoneEnable/Disable`, `MicData` with normalized activity level).
- **BLE Lifecycle & Safety**:
  - Added `NewWithContext(ctx, deviceName)`, `FormattedMAC()`, and `Disconnected()`.
  - Wrapped BLE adapter initialization in `sync.Once` so reconnections do not fail attempting to re-open the HCI device.
  - Added payload length validation to every binary parser and non-blocking mutex-guarded channel delivery so BLE callbacks cannot panic on disconnect or deadlock on full channels.

#### Modern Home Assistant MQTT Integration (`ha/discovery.go`, `main.go`)
- **Device-Based MQTT Discovery (`homeassistant/device/<node_id>/config`)**:
  - Migrated from legacy per-entity discovery topics to Home Assistant's unified Device-Based Discovery payload (`dev`, `o`, `avty_t`, `cmps`), published with `QoS 1` and `retain: true`.
  - Added `origin` (`o`) metadata block (`name`, `sw`, `url`).
  - Added device `connections` (`[["mac", "..."]]` when a 48-bit MAC is available) and `sw_version` from Thingy:52 firmware.
  - Ensured full compliance with Home Assistant 2026.x by omitting the removed `object_id` option and using short entity names under `dev`.
- **Availability & Birth Handling**:
  - Added MQTT Last Will and Testament (LWT) on `<topic_prefix>/<node_id>/availability` (`online`/`offline`).
  - Subscribed to Home Assistant's birth topic (`homeassistant/status`, configurable via `--ha-status-topic`) and MQTT `OnConnect` handler to automatically re-publish discovery and availability after Home Assistant or broker restarts.
- **Long-Term Statistics & Modern Device Classes**:
  - Added `state_class` (`measurement` / `total_increasing`) to all numeric sensors for Home Assistant Long-Term Statistics.
  - Added `device_class: "enum"` with explicit `options` (`ops`) for Orientation, Tap Direction, and Speaker Status.
  - Added `entity_category: "diagnostic"` for diagnostic sensors (Battery, Step Counter Duration, Quaternion, Rotation Matrix, Speaker Status) and `suggested_display_precision` for floating-point sensors.
  - Exposed Rotation Matrix elements via `json_attributes_topic` with a concise summary state to stay well under Home Assistant's 255-character state limit.
- **Dedicated Per-Characteristic State Topics**:
  - Separated state topics (`<topic_prefix>/<node_id>/state/<sensor>`) so publishing one sensor no longer triggers missing-key Jinja template warnings in Home Assistant for unrelated sensors.
- **CLI & Operational Improvements**:
  - Added `--mqtt-user`, `--mqtt-pass` (with `MQTT_USER` / `MQTT_PASS` env fallbacks), `--client-id`, `--discovery-prefix`, `--topic-prefix`, `--ha-status-topic`, `--sensors`, `--min-interval`, `--connect-timeout`, `--reconnect`, and `--reconnect-delay`.
  - Added throttling (`--min-interval`, default `1s`) for high-frequency continuous motion/sound sensors while keeping instant events (button, tap, orientation) unthrottled.
  - Replaced stdin blocking (`bufio.NewReader(os.Stdin).ReadBytes`) with `SIGINT`/`SIGTERM` signal handling so `go-thingy` runs cleanly as a systemd service or container.
  - Made individual sensor subscription failures non-fatal warnings so the bridge continues operating with all available sensors.

#### Testing & Documentation
- Added unit tests in `thingy/thingy_test.go` covering every Thingy:52 binary sensor parser, negative values, short-payload error handling, and MAC formatting.
- Added unit tests in `ha/discovery_test.go` validating Home Assistant Device-Based Discovery JSON structure, sensor selection parsing, modern device/state classes, and absence of deprecated `object_id`.
- Updated `README.md` with full sensor tables, CLI flag documentation, and updated library examples.

### Fixed
- **TVOC Discovery Mismatch**: Fixed `main.go` registering TVOC under key `"number"` while publishing state under `"tvoc"`, and updated `device_class` from `"volatile_organic_compounds"` (which requires `µg/m³`) to `"volatile_organic_compounds_parts"` (which supports `ppb`).
- **Pressure Device Class**: Updated barometric pressure `device_class` from `"pressure"` to `"atmospheric_pressure"`.
- **Negative Temperature Decoding**: Fixed `ParseTemperature` subtracting fractional hundredths when the signed integer part is negative (e.g., `-5` and `25` now correctly decodes to `-5.25°C` instead of `-4.75°C`).
- **Discovery Retention**: Changed MQTT discovery publishing from `retained=false` to `retained=true` so Home Assistant retains entities across restarts.
- **Topic Sanitization**: Sanitized MQTT topic slugs and client IDs so device names containing spaces or special characters work reliably with Home Assistant MQTT discovery.

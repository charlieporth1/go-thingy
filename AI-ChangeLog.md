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

## [2.1.0] - 2026-12-02

### Added

#### Plug-and-Play Home Assistant Deployment
- **BLE Auto-Discovery (`thingy/thingy.go`)**:
  - Added `IsThingyAdvertisement(a ble.Advertisement)` matching any Nordic Thingy:52 advertising the Thingy Configuration Service UUID (`ef680100-...`) or `"Thingy"` local name.
  - Made `--name` default to `""` (empty) so `go-thingy` automatically discovers nearby Thingy:52 devices without requiring manual BLE name configuration.
  - Added `t.Name()` and `t.ReadDeviceName()` (from `TCS_DEVICE_NAME_UUID`) to automatically populate the Home Assistant device name from the Thingy:52 itself.
- **Home Assistant Add-on (`repository.yaml`, `addon/config.yaml`, `addon/Dockerfile`, `addon/run.sh`, `addon/DOCS.md`)**:
  - Added a ready-to-install Home Assistant OS / Supervised Add-on with `host_network: true`, `host_dbus: true`, `NET_ADMIN`/`NET_RAW`, and `services: [mqtt:want]`.
  - Automatically discovers Home Assistant's Mosquitto MQTT broker host, port, username, and password via `bashio::services mqtt` with zero manual MQTT configuration.
- **Docker, Docker Compose & Systemd (`Dockerfile`, `docker-compose.yml`, `deploy/go-thingy.service`)**:
  - Added a multi-stage `Dockerfile` and plug-and-play `docker-compose.yml` configured for host Bluetooth access.
  - Added a `systemd` service unit with `CAP_NET_RAW` and `CAP_NET_ADMIN` ambient capabilities for Linux / Raspberry Pi deployments.
- **Full Environment Variable & Area Support (`main.go`, `ha/discovery.go`)**:
  - Added environment variable fallbacks for all CLI flags (`THINGY_NAME`, `THINGY_AREA`, `MQTT_BROKER`, `MQTT_HOST` + `MQTT_PORT`, `MQTT_USER`, `MQTT_PASS`, `MQTT_CLIENT_ID`, `HA_DISCOVERY_PREFIX`, `MQTT_TOPIC_PREFIX`, `HA_STATUS_TOPIC`, `THINGY_SENSORS`, `THINGY_MIN_INTERVAL`, `THINGY_RETAIN_STATE`, `THINGY_CONNECT_TIMEOUT`, `THINGY_RECONNECT`, `THINGY_RECONNECT_DELAY`).
  - Added `--area` / `THINGY_AREA` flag mapped to Home Assistant's `suggested_area` device metadata.
  - Added `--retain-state` / `THINGY_RETAIN_STATE` (default `true`) so Home Assistant restores the last known sensor values immediately after a restart instead of showing `Unknown`.

### Changed
- **Explicit Device Model Metadata (`ha/discovery.go`)**:
  - Updated the Home Assistant MQTT discovery `dev` block to emit explicit full keys including `"model": "Thingy:52"`, `"model_id": "PCA20020"`, `"manufacturer": "Nordic Semiconductor"`, `"sw_version"`, `"connections"`, and optional `"suggested_area"`.
- **Sensible Plug-and-Play Defaults (`main.go`)**:
  - Replaced hardcoded author-specific defaults (`--name "Office"`, `--mqtt "tcp://10.10.3.12:1883"`) with `--name ""` (auto-discover) and `--mqtt "tcp://localhost:1883"`.
  - Default MQTT client ID now uses the device's unique `NodeID` (`go-thingy-<node_id>`) to avoid broker client ID collisions when running multiple Thingy:52 devices.

### Tests & Documentation
- Added `TestIsThingyAdvertisement` in `thingy/thingy_test.go` and updated `TestBuildDeviceDiscoveryPayload` in `ha/discovery_test.go` to verify `model: "Thingy:52"`, `model_id: "PCA20020"`, and `suggested_area`.
- Updated `README.md` with Plug-and-Play Quick Start guides for the Home Assistant Add-on, Docker Compose, and Systemd.

## [2.2.0] - 2026-12-02

### Changed
- **Switched from `homeassistant/device/...` Discovery to Regular Home Assistant MQTT Topics (`ha/discovery.go`, `main.go`)**:
  - Replaced unified `homeassistant/device/<node_id>/config` (`cmps`) discovery with regular per-entity Home Assistant topics:
    - Sensor config: `homeassistant/sensor/<node_id>/<entity>/config`
    - Binary sensor config: `homeassistant/binary_sensor/<node_id>/button/config`
    - State topics: `homeassistant/sensor/<node_id>/<sensor>/state` and `homeassistant/binary_sensor/<node_id>/button/state`
    - Availability topic: `homeassistant/sensor/<node_id>/availability`
  - Changed default `--topic-prefix` from `"go-thingy"` to `"homeassistant"` so all config, state, and availability messages stay under the standard `homeassistant/` topic tree.
  - Preserved all modern Home Assistant compatibility: full readable JSON keys, `"model": "Thingy:52"`, `"model_id": "PCA20020"`, `origin`, `state_class`, `device_class`, retained configs/states, LWT availability, HA birth re-publishing, and no deprecated `object_id`.
- **Tests & Documentation (`ha/discovery_test.go`, `README.md`, `addon/`)**:
  - Updated unit tests to verify per-entity `homeassistant/sensor/...` and `homeassistant/binary_sensor/...` topics and assert no `/device/` discovery topic is emitted.
  - Updated `README.md`, `addon/config.yaml`, and `addon/DOCS.md`.

## [2.3.0] - 2026-12-02

### Changed
- **Plain Non-JSON State Payloads on Classic `homeassistant/*` Topics (`ha/discovery.go`, `main.go`)**:
  - Removed JSON wrapping from all sensor state publishes and removed `value_template` / `json_attributes_topic` from entity configs. Every sensor now publishes its raw value directly as a plain string (e.g., `23.45`, `1013.25`, `55`, `ON`/`OFF`, `portrait`) to its own topic:
    - `homeassistant/sensor/<device_name>/<entity>/state`
    - `homeassistant/binary_sensor/<device_name>/button/state`
    - `homeassistant/sensor/<device_name>/availability`
  - Restored classic device-name topic segments (`DeviceSlug()`, e.g., `homeassistant/sensor/Office/temperature/config` and `homeassistant/sensor/Office/temperature/state`) matching the original `go-thingy` topic layout while keeping hardware MAC-based `unique_id` and `device.identifiers`.
- **Tests & Documentation (`ha/discovery_test.go`, `README.md`, `addon/config.yaml`)**:
  - Updated unit tests to verify classic `homeassistant/sensor/<device_name>/<entity>/state` topics and assert no `value_template` is emitted.
  - Updated `README.md` and bumped add-on version to `2.3.0`.

## [2.4.0] - 2026-12-02

### Changed
- **Removed All `/config` Discovery Topics & JSON Payloads (`ha/discovery.go`, `main.go`)**:
  - Removed all MQTT `/config` discovery publishing so `go-thingy` publishes **only** plain raw sensor values directly to `homeassistant/*` topics:
    - Sensors: `homeassistant/sensor/<device>/<sensor>` (e.g., `homeassistant/sensor/Office/temperature` -> `23.45`)
    - Button: `homeassistant/binary_sensor/<device>/button` -> `ON` / `OFF`
    - Device metadata: `homeassistant/sensor/<device>/model` -> `Thingy:52`, `homeassistant/sensor/<device>/firmware` -> `<version>`, `homeassistant/sensor/<device>/availability` -> `online` / `offline` (with MQTT LWT).
  - Removed `--discovery-prefix`, `--ha-status-topic`, and `--area` flags that were only used for JSON `/config` payloads.
- **Tests, Add-on & Documentation (`ha/discovery_test.go`, `addon/`, `docker-compose.yml`, `deploy/go-thingy.service`, `README.md`)**:
  - Updated unit tests to validate direct `homeassistant/sensor/<device>/<sensor>` and `homeassistant/binary_sensor/<device>/button` topics.
  - Updated `README.md` with the full raw-value topic table and a ready-to-paste Home Assistant `configuration.yaml` example.
  - Updated add-on manifest (`2.4.0`), `docker-compose.yml`, and `systemd` service environment variables.

## [2.5.0] - 2026-12-03

### Added
- **Re-added Per-Entity `/config` Topics for Plug-and-Play Home Assistant Auto-Discovery (`ha/discovery.go`, `main.go`)**:
  - Publishes retained `/config` messages on `homeassistant/sensor/<device>/<sensor>/config` and `homeassistant/binary_sensor/<device>/button/config` for every enabled Thingy:52 sensor.
  - Each `/config` points `state_topic` directly at the plain raw-value topic (`homeassistant/sensor/<device>/<sensor>` / `homeassistant/binary_sensor/<device>/button`) with no `value_template` and no JSON on state topics.
  - Restored `--area` (`THINGY_AREA`) and `--ha-status-topic` (`HA_STATUS_TOPIC`, default `homeassistant/status`) to automatically re-publish `/config` topics when Home Assistant restarts.
  - Updated `ha/discovery_test.go`, `README.md`, and `addon/config.yaml` (`2.5.0`).

## [2.6.0] - 2026-12-03

### Changed
- **Added `/state` Suffix to All Sensor & Binary Sensor State Topics (`ha/discovery.go`, `main.go`)**:
  - Updated all sensor state topics to `homeassistant/sensor/<device>/<sensor>/state` and button state topic to `homeassistant/binary_sensor/<device>/button/state` (still publishing plain raw values with no JSON).
  - Updated every `/config` payload's `state_topic` to match the `/state` suffix.
  - Updated unit tests in `ha/discovery_test.go`.

## [2.6.1] - 2026-12-03

### Fixed
- **Initial `/state` Values for Event-Driven Sensors (`main.go`)**:
  - Published initial `/state` values on connect for `tap_direction` (`unknown`), `tap_count` (`0`), `orientation` (`unknown`), `steps` (`0`), `step_time` (`0`), and `speaker_status` (`finished`) so their MQTT `/state` topics and Home Assistant entities are populated immediately instead of waiting for a physical tap/step/rotation event.
- **Environment Service Interval Check (`thingy/thingy.go`, `main.go`)**:
  - Added `EnsureEnvironmentConfig()` to read `TES_CONF_UUID` (`ef680206-...`) on connect and ensure temperature, pressure, and humidity notification intervals are non-zero (defaulting to `2000ms` if `0`), guaranteeing temperature and humidity notifications fire reliably.

## [2.6.2] - 2026-12-03

### Fixed
- **Stale Device Discovery Conflict (`main.go`)**:
  - Automatically clears any legacy retained `<topic_prefix>/device/<node_id>/config` topic on connect so Home Assistant does not experience duplicate `unique_id` conflicts with the per-entity `/config` topics.
- **BLE CCCD Pacing & Environment Interval Enforcement (`thingy/thingy.go`, `main.go`)**:
  - Added a `50ms` pacing delay between BLE characteristic subscriptions in `enableSensors()` to prevent nRF52832 SoftDevice GATT congestion when subscribing to all sensors.
  - Updated `EnsureEnvironmentConfig()` to log current `TES_CONF` intervals and clamp out-of-range/slow temperature, pressure, and humidity intervals (`< 100ms` or `> 10000ms`) to `2000ms`.

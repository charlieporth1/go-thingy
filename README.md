# Go Thingy

A plug-and-play Go application, Home Assistant Add-on, and library to interact with **Nordic Thingy:52** devices over Bluetooth LE. It automatically discovers nearby Thingy:52 devices, reads all sensor data, and publishes plain raw values directly to `homeassistant/sensor/<device>/<sensor>` and `homeassistant/binary_sensor/<device>/button` MQTT topics (no `/config` topics, no JSON payloads).

## Quick Start

### Option 1: Home Assistant Add-on (HAOS / Supervised)
1. Ensure the **Mosquitto broker** add-on is installed in Home Assistant.
2. Add this repository URL in **Settings → Apps / Add-ons → Add-on Store → Repositories** (uses `repository.yaml` and `addon/`).
3. Install and start **Go Thingy:52** — MQTT credentials are automatically discovered from the Home Assistant Supervisor, and nearby Thingy:52 devices are auto-discovered over BLE.

### Option 2: Docker Compose
```sh
docker compose up -d
```
Edit [docker-compose.yml](docker-compose.yml) to point `MQTT_BROKER` (and optional `MQTT_USER` / `MQTT_PASS`) at your broker. Leave `THINGY_NAME` empty to auto-discover any nearby Thingy:52.

### Option 3: Standalone Binary / Systemd (Linux & macOS)
```sh
go build .
# Auto-discover any nearby Thingy:52 and publish to local MQTT broker:
sudo ./go-thingy --mqtt "tcp://your-broker:1883" --mqtt-user "mqtt" --mqtt-pass "secret"
```
For Raspberry Pi / Linux background operation, copy [deploy/go-thingy.service](deploy/go-thingy.service) to `/etc/systemd/system/go-thingy.service`, adjust environment variables, and run:
```sh
sudo systemctl enable --now go-thingy
```

## Published MQTT Topics (Plain Raw Values)

All topics default to `homeassistant/*` with plain string payloads (no `/config` topics, no JSON):

| Service | MQTT Topic (`<device>` = BLE name, e.g. `Office`) | Example Payload |
| :--- | :--- | :--- |
| **Status / Metadata** | `homeassistant/sensor/<device>/availability`<br>`homeassistant/sensor/<device>/model`<br>`homeassistant/sensor/<device>/firmware` | `online` / `offline`<br>`Thingy:52`<br>`2.2.0` |
| **Environment (TES)** | `homeassistant/sensor/<device>/temperature`<br>`homeassistant/sensor/<device>/pressure`<br>`homeassistant/sensor/<device>/humidity`<br>`homeassistant/sensor/<device>/eco2`<br>`homeassistant/sensor/<device>/tvoc`<br>`homeassistant/sensor/<device>/color_red` (and `color_green`, `color_blue`, `color_clear`) | `23.45`<br>`1013.25`<br>`55`<br>`450`<br>`12`<br>`100` |
| **Battery (BAS)** | `homeassistant/sensor/<device>/battery` | `87` |
| **User Interface (UIS)** | `homeassistant/binary_sensor/<device>/button` | `ON` / `OFF` |
| **Motion (TMS)** | `homeassistant/sensor/<device>/tap_direction`, `tap_count`<br>`homeassistant/sensor/<device>/orientation`<br>`homeassistant/sensor/<device>/steps`, `step_time`<br>`homeassistant/sensor/<device>/heading`<br>`homeassistant/sensor/<device>/euler_roll`, `euler_pitch`, `euler_yaw`<br>`homeassistant/sensor/<device>/gravity_x`, `gravity_y`, `gravity_z`<br>`homeassistant/sensor/<device>/accel_x`, `accel_y`, `accel_z`<br>`homeassistant/sensor/<device>/gyro_x`, `gyro_y`, `gyro_z`<br>`homeassistant/sensor/<device>/compass_x`, `compass_y`, `compass_z`<br>`homeassistant/sensor/<device>/quaternion_w`, `quaternion_x`, `quaternion_y`, `quaternion_z`<br>`homeassistant/sensor/<device>/rotation_matrix` | `z_up`, `2`<br>`portrait`<br>`1234`, `567890`<br>`270.8`<br>`45.50`<br>`9.810`<br>`1.000`<br>`10.00`<br>`25.00`<br>`1.0000`<br>`1.0000,0.0000,...` |
| **Sound (TSS)** | `homeassistant/sensor/<device>/speaker_status`<br>`homeassistant/sensor/<device>/microphone_level` | `buffer_ready`<br>`12.5` |

## Example Home Assistant `configuration.yaml`

```yaml
mqtt:
  sensor:
    - name: "Thingy:52 Temperature"
      state_topic: "homeassistant/sensor/Office/temperature"
      availability_topic: "homeassistant/sensor/Office/availability"
      unit_of_measurement: "°C"
      device_class: temperature
      state_class: measurement
    - name: "Thingy:52 Humidity"
      state_topic: "homeassistant/sensor/Office/humidity"
      availability_topic: "homeassistant/sensor/Office/availability"
      unit_of_measurement: "%"
      device_class: humidity
      state_class: measurement
    - name: "Thingy:52 Pressure"
      state_topic: "homeassistant/sensor/Office/pressure"
      availability_topic: "homeassistant/sensor/Office/availability"
      unit_of_measurement: "hPa"
      device_class: atmospheric_pressure
      state_class: measurement
    - name: "Thingy:52 eCO2"
      state_topic: "homeassistant/sensor/Office/eco2"
      availability_topic: "homeassistant/sensor/Office/availability"
      unit_of_measurement: "ppm"
      device_class: carbon_dioxide
      state_class: measurement
    - name: "Thingy:52 TVOC"
      state_topic: "homeassistant/sensor/Office/tvoc"
      availability_topic: "homeassistant/sensor/Office/availability"
      unit_of_measurement: "ppb"
      device_class: volatile_organic_compounds_parts
      state_class: measurement
    - name: "Thingy:52 Battery"
      state_topic: "homeassistant/sensor/Office/battery"
      availability_topic: "homeassistant/sensor/Office/availability"
      unit_of_measurement: "%"
      device_class: battery
      state_class: measurement
  binary_sensor:
    - name: "Thingy:52 Button"
      state_topic: "homeassistant/binary_sensor/Office/button"
      availability_topic: "homeassistant/sensor/Office/availability"
      payload_on: "ON"
      payload_off: "OFF"
```

## Configuration (CLI Flags & Environment Variables)

| Flag | Environment Variable | Default | Description |
| :--- | :--- | :--- | :--- |
| `--name` | `THINGY_NAME` | `""` | BLE peripheral name filter. Leave empty to auto-discover any nearby Thingy:52. |
| `--mqtt` | `MQTT_BROKER` (or `MQTT_HOST` + `MQTT_PORT`) | `"tcp://localhost:1883"` | MQTT broker URI. |
| `--mqtt-user` | `MQTT_USER` | `""` | MQTT username. |
| `--mqtt-pass` | `MQTT_PASS` | `""` | MQTT password. |
| `--client-id` | `MQTT_CLIENT_ID` | `"go-thingy-<node_id>"` | MQTT client ID. |
| `--topic-prefix` | `MQTT_TOPIC_PREFIX` | `"homeassistant"` | Base MQTT topic prefix. |
| `--sensors` | `THINGY_SENSORS` | `"all"` | Comma-separated sensor groups (`all`, `environment`, `battery`, `ui`, `motion`, `sound`) or individual names; prefix with `-` to exclude. |
| `--min-interval` | `THINGY_MIN_INTERVAL` | `"1s"` | Minimum publish interval for high-frequency motion/sound sensors. Instant events (button, tap, orientation) are never throttled. |
| `--retain-state` | `THINGY_RETAIN_STATE` | `true` | Retain sensor values on the MQTT broker. |
| `--connect-timeout` | `THINGY_CONNECT_TIMEOUT` | `"60s"` | BLE connection timeout per attempt. |
| `--reconnect` | `THINGY_RECONNECT` | `true` | Automatically reconnect if the BLE connection drops. |
| `--reconnect-delay` | `THINGY_RECONNECT_DELAY` | `"5s"` | Delay between BLE reconnect attempts. |

## Library Usage

```go
package main

import (
	"fmt"
	"log"

	"github.com/matst80/go-thingy/thingy"
)

func main() {
	// Pass "" to auto-discover any nearby Thingy:52, or a name substring like "Office".
	t, err := thingy.New("")
	if err != nil {
		log.Fatalf("Failed to connect to Thingy: %s", err)
	}
	defer t.Disconnect()

	if fw, err := t.ReadFirmwareVersion(); err == nil {
		fmt.Printf("Firmware: %s\n", fw)
	}

	if err := t.TemperatureEnable(); err != nil {
		log.Fatalf("Failed to enable temperature notifications: %s", err)
	}
	if err := t.BatteryEnable(); err != nil {
		log.Fatalf("Failed to enable battery notifications: %s", err)
	}

	for {
		select {
		case temp, ok := <-t.TempNotif:
			if !ok {
				return
			}
			fmt.Printf("Temperature: %.2f°C\n", temp)
		case batt, ok := <-t.BatteryNotif:
			if !ok {
				return
			}
			fmt.Printf("Battery: %d%%\n", batt)
		}
	}
}
```

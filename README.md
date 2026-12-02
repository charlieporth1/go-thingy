# Go Thingy

A plug-and-play Go application, Home Assistant Add-on, and library to interact with **Nordic Thingy:52** devices over Bluetooth LE. It automatically discovers nearby Thingy:52 devices, reads all sensor data, and publishes it to Home Assistant using standard `homeassistant/sensor/...` and `homeassistant/binary_sensor/...` MQTT topics.

## Plug-and-Play Quick Start

### Option 1: Home Assistant Add-on (HAOS / Supervised)
1. Ensure the **Mosquitto broker** add-on and **MQTT** integration are installed in Home Assistant.
2. Add this repository URL in **Settings → Apps / Add-ons → Add-on Store → Repositories** (uses `repository.yaml` and `addon/`).
3. Install and start **Go Thingy:52** — MQTT credentials are automatically discovered from the Home Assistant Supervisor, and nearby Thingy:52 devices are auto-discovered over BLE with zero manual configuration.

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

## Supported Thingy:52 Sensors

| Service | Characteristics / Sensors | Home Assistant Entities |
| :--- | :--- | :--- |
| **Environment (TES)** | Temperature, Pressure, Humidity, Gas (eCO2 & TVOC), Color/Light (R, G, B, Clear) | Temperature (`°C`), Pressure (`hPa`, `atmospheric_pressure`), Humidity (`%`), eCO2 (`ppm`), TVOC (`ppb`, `volatile_organic_compounds_parts`), Color Red/Green/Blue/Clear |
| **Battery (BAS)** | Standard BLE Battery Level (`0x180F` / `0x2A19`) | Battery (`%`, diagnostic) |
| **User Interface (UIS)** | Button | Button (`binary_sensor`) |
| **Motion (TMS)** | Tap, Orientation, Step Counter, Heading, Euler Angles, Gravity Vector, Raw IMU (Accelerometer, Gyroscope, Compass), Quaternion, Rotation Matrix | Tap Direction (`enum`), Tap Count, Orientation (`enum`), Step Counter (`total_increasing`), Step Counter Duration (`ms`), Heading (`°`), Euler Roll/Pitch/Yaw (`°`), Gravity X/Y/Z (`m/s²`), Accelerometer X/Y/Z (`g`), Gyroscope X/Y/Z (`°/s`), Compass X/Y/Z (`µT`), Quaternion W/X/Y/Z (diagnostic), Rotation Matrix (diagnostic + JSON attributes) |
| **Sound (TSS)** | Speaker Status, Microphone (ADPCM activity level) | Speaker Status (`enum`, diagnostic), Microphone Activity (`%`) |
| **Configuration (TCS)** | Device Name, Firmware Version | Auto-populates Home Assistant device `name` and `sw_version` |

## Configuration (CLI Flags & Environment Variables)

Every CLI flag can also be configured via its corresponding environment variable:

| Flag | Environment Variable | Default | Description |
| :--- | :--- | :--- | :--- |
| `--name` | `THINGY_NAME` | `""` | BLE peripheral name filter. Leave empty to auto-discover any nearby Thingy:52. |
| `--area` | `THINGY_AREA` | `""` | Optional Home Assistant `suggested_area` (e.g., `"Office"`). |
| `--mqtt` | `MQTT_BROKER` (or `MQTT_HOST` + `MQTT_PORT`) | `"tcp://localhost:1883"` | MQTT broker URI. |
| `--mqtt-user` | `MQTT_USER` | `""` | MQTT username. |
| `--mqtt-pass` | `MQTT_PASS` | `""` | MQTT password. |
| `--client-id` | `MQTT_CLIENT_ID` | `"go-thingy-<node_id>"` | MQTT client ID. |
| `--discovery-prefix` | `HA_DISCOVERY_PREFIX` | `"homeassistant"` | Home Assistant MQTT discovery prefix. |
| `--topic-prefix` | `MQTT_TOPIC_PREFIX` | `"homeassistant"` | Base MQTT topic prefix for state and availability. |
| `--ha-status-topic` | `HA_STATUS_TOPIC` | `"homeassistant/status"` | Home Assistant birth topic for automatic discovery re-publishing. |
| `--sensors` | `THINGY_SENSORS` | `"all"` | Comma-separated sensor groups (`all`, `environment`, `battery`, `ui`, `motion`, `sound`) or individual names; prefix with `-` to exclude. |
| `--min-interval` | `THINGY_MIN_INTERVAL` | `"1s"` | Minimum publish interval for high-frequency motion/sound sensors. Instant events (button, tap, orientation) are never throttled. |
| `--retain-state` | `THINGY_RETAIN_STATE` | `true` | Retain sensor state messages on the MQTT broker so HA restores values immediately on reboot. |
| `--connect-timeout` | `THINGY_CONNECT_TIMEOUT` | `"60s"` | BLE connection timeout per attempt. |
| `--reconnect` | `THINGY_RECONNECT` | `true` | Automatically reconnect if the BLE connection drops. |
| `--reconnect-delay` | `THINGY_RECONNECT_DELAY` | `"5s"` | Delay between BLE reconnect attempts. |

## Home Assistant Integration

`go-thingy` uses standard `homeassistant/*` MQTT topics with **plain raw values** (no JSON payloads on state topics, no `value_template`):

- Entity config topics: `homeassistant/sensor/<device_name>/<entity>/config` and `homeassistant/binary_sensor/<device_name>/button/config`
- Entity state topics (plain values): `homeassistant/sensor/<device_name>/<entity>/state` (e.g., `23.45`, `1013.25`, `55`) and `homeassistant/binary_sensor/<device_name>/button/state` (`ON` / `OFF`)
- Availability topic: `homeassistant/sensor/<device_name>/availability` (`online` / `offline`)
- Explicit device metadata on each entity: `manufacturer: "Nordic Semiconductor"`, `model: "Thingy:52"`, `model_id: "PCA20020"`, `sw_version`, `connections`, and optional `suggested_area` (no deprecated `object_id` keys).
- MQTT Last Will and Testament (LWT), online/offline availability tracking, and retained sensor states.
- Automatic config re-publishing when Home Assistant restarts (`homeassistant/status` birth message).
- Long-Term Statistics (`state_class: measurement` / `total_increasing`) and modern `device_class` definitions (`atmospheric_pressure`, `volatile_organic_compounds_parts`, `enum`, `battery`, etc.).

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

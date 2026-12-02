# Go Thingy

A Go application and library to interact with **Nordic Thingy:52** devices over Bluetooth LE. It reads all Thingy:52 sensor data and publishes it to an MQTT broker using the modern **Home Assistant MQTT Device-Based Discovery** protocol (Home Assistant 2025/2026+).

## Supported Thingy:52 Sensors

| Service | Characteristics / Sensors | Home Assistant Entities |
| :--- | :--- | :--- |
| **Environment (TES)** | Temperature, Pressure, Humidity, Gas (eCO2 & TVOC), Color/Light (R, G, B, Clear) | Temperature (`°C`), Pressure (`hPa`, `atmospheric_pressure`), Humidity (`%`), eCO2 (`ppm`), TVOC (`ppb`, `volatile_organic_compounds_parts`), Color Red/Green/Blue/Clear |
| **Battery (BAS)** | Standard BLE Battery Level (`0x180F` / `0x2A19`) | Battery (`%`, diagnostic) |
| **User Interface (UIS)** | Button | Button (`binary_sensor`) |
| **Motion (TMS)** | Tap, Orientation, Step Counter, Heading, Euler Angles, Gravity Vector, Raw IMU (Accelerometer, Gyroscope, Compass), Quaternion, Rotation Matrix | Tap Direction (`enum`), Tap Count, Orientation (`enum`), Step Counter (`total_increasing`), Step Counter Duration (`ms`), Heading (`°`), Euler Roll/Pitch/Yaw (`°`), Gravity X/Y/Z (`m/s²`), Accelerometer X/Y/Z (`g`), Gyroscope X/Y/Z (`°/s`), Compass X/Y/Z (`µT`), Quaternion W/X/Y/Z (diagnostic), Rotation Matrix (diagnostic + JSON attributes) |
| **Sound (TSS)** | Speaker Status, Microphone (ADPCM activity level) | Speaker Status (`enum`, diagnostic), Microphone Activity (`%`) |
| **Configuration (TCS)** | Firmware Version | Populates Home Assistant device `sw_version` |

## Application Usage

### Prerequisites

- Go 1.23 or later
- A Nordic Thingy:52 device
- An MQTT broker (e.g., Mosquitto) connected to Home Assistant

### Building

```sh
go build .
```

### Running

Run the application (with `sudo` or `CAP_NET_RAW`/`CAP_NET_ADMIN` on Linux for BLE access):

```sh
sudo ./go-thingy --name "Office" --mqtt "tcp://your-broker:1883" --mqtt-user "mqtt" --mqtt-pass "secret"
```

#### Flags

- `--name`: Name of the BLE peripheral to connect to (default `"Office"`).
- `--mqtt`: MQTT broker address (default `"tcp://10.10.3.12:1883"`).
- `--mqtt-user`: MQTT username (falls back to `MQTT_USER` environment variable).
- `--mqtt-pass`: MQTT password (falls back to `MQTT_PASS` environment variable).
- `--client-id`: MQTT client ID (defaults to `go-thingy-<sanitized-name>`).
- `--discovery-prefix`: Home Assistant MQTT discovery prefix (default `"homeassistant"`).
- `--topic-prefix`: Base MQTT topic prefix for state and availability (default `"go-thingy"`).
- `--ha-status-topic`: Home Assistant birth/LWT topic to automatically re-publish discovery when HA restarts (default `"homeassistant/status"`).
- `--sensors`: Comma-separated sensor groups or names to enable (default `"all"`). Groups: `all`, `environment`, `battery`, `ui`, `motion`, `sound`. Prefix with `-` to exclude (e.g., `--sensors "all,-microphone"` or `--sensors "environment,battery,button"`).
- `--min-interval`: Minimum publish interval for high-frequency motion and sound sensors (default `1s`). Instant events (button, tap, orientation) are never throttled.
- `--connect-timeout`: BLE connection timeout per attempt (default `60s`).
- `--reconnect`: Automatically reconnect if the BLE connection drops (default `true`).
- `--reconnect-delay`: Delay between BLE reconnect attempts (default `5s`).

## Home Assistant Integration

`go-thingy` uses Home Assistant's **Device-Based MQTT Discovery** (`<discovery_prefix>/device/<node_id>/config`) with:

- Single retained device discovery payload (`dev`, `o`, `cmps`, `avty_t`) — no deprecated `object_id` keys.
- MQTT Last Will and Testament (LWT) and online/offline availability tracking.
- Automatic discovery re-publishing when Home Assistant restarts (`homeassistant/status` birth message).
- Long-Term Statistics (`state_class: measurement` / `total_increasing`) and modern `device_class` definitions (`atmospheric_pressure`, `volatile_organic_compounds_parts`, `enum`, `battery`, etc.).
- Dedicated per-characteristic state topics so Home Assistant never logs missing-key template warnings.

## Library Usage

```go
package main

import (
	"fmt"
	"log"

	"github.com/matst80/go-thingy/thingy"
)

func main() {
	t, err := thingy.New("Office")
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

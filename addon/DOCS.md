# Go Thingy:52 Home Assistant Add-on

Connects your **Nordic Thingy:52** over Bluetooth LE and publishes all sensor readings as plain raw values directly to `homeassistant/sensor/<device>/<sensor>` and `homeassistant/binary_sensor/<device>/button` (no `/config` topics, no JSON payloads).

## Quick Setup

1. Ensure the **Mosquitto broker** add-on is installed in Home Assistant.
2. Install and start the **Go Thingy:52** add-on.
3. MQTT host, port, username, and password are automatically discovered from the Home Assistant Supervisor.
4. Leave `device_name` empty to automatically discover any nearby Thingy:52, or set it to target a specific device by name.

## Options

| Option | Default | Description |
| :--- | :--- | :--- |
| `device_name` | `""` | Optional BLE name filter. Leave empty to auto-discover any Thingy:52. |
| `sensors` | `"all"` | Comma-separated sensor groups (`all`, `environment`, `battery`, `ui`, `motion`, `sound`) or individual names. Prefix with `-` to exclude (e.g., `all,-microphone`). |
| `min_interval` | `"1s"` | Minimum publish interval for high-frequency motion/sound sensors. |
| `retain_state` | `true` | Retain sensor values on the MQTT broker. |
| `topic_prefix` | `"homeassistant"` | Base MQTT topic prefix. |
| `mqtt_broker` | `""` | Optional override for external MQTT brokers (e.g., `tcp://192.168.1.10:1883`). Leave blank to auto-use Mosquitto. |
| `mqtt_user` | `""` | Optional custom MQTT username. |
| `mqtt_pass` | `""` | Optional custom MQTT password. |

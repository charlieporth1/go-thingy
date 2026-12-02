# Go Thingy:52 Home Assistant Add-on

Connects your **Nordic Thingy:52** over Bluetooth LE and automatically exposes all of its sensors to Home Assistant using regular `homeassistant/sensor/...` and `homeassistant/binary_sensor/...` MQTT topics.

## Plug-and-Play Setup

1. Ensure the **Mosquitto broker** add-on and **MQTT** integration are installed in Home Assistant.
2. Install and start the **Go Thingy:52** add-on.
3. MQTT host, port, username, and password are automatically discovered from the Home Assistant Supervisor.
4. Leave `device_name` empty to automatically discover any nearby Thingy:52, or set it to target a specific device by name.
5. Open **Settings → Devices & Services → MQTT** — your **Thingy:52** device and all enabled sensors will appear automatically.

## Options

| Option | Default | Description |
| :--- | :--- | :--- |
| `device_name` | `""` | Optional BLE name filter. Leave empty to auto-discover any Thingy:52. |
| `area` | `""` | Optional Home Assistant Area name (e.g., `Office`, `Living Room`). |
| `sensors` | `"all"` | Comma-separated sensor groups (`all`, `environment`, `battery`, `ui`, `motion`, `sound`) or individual names. Prefix with `-` to exclude (e.g., `all,-microphone`). |
| `min_interval` | `"1s"` | Minimum publish interval for high-frequency motion/sound sensors. |
| `retain_state` | `true` | Retain sensor state messages on the MQTT broker across HA restarts. |
| `discovery_prefix` | `"homeassistant"` | Home Assistant MQTT discovery prefix. |
| `mqtt_broker` | `""` | Optional override for external MQTT brokers (e.g., `tcp://192.168.1.10:1883`). Leave blank to auto-use Mosquitto. |
| `mqtt_user` | `""` | Optional custom MQTT username. |
| `mqtt_pass` | `""` | Optional custom MQTT password. |

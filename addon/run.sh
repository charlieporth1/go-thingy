#!/usr/bin/with-contenv bashio
set -euo pipefail

export THINGY_NAME="$(bashio::config 'device_name' '')"
export THINGY_AREA="$(bashio::config 'area' '')"
export THINGY_SENSORS="$(bashio::config 'sensors' 'all')"
export THINGY_MIN_INTERVAL="$(bashio::config 'min_interval' '1s')"
export THINGY_RETAIN_STATE="$(bashio::config 'retain_state' 'true')"
export HA_DISCOVERY_PREFIX="$(bashio::config 'discovery_prefix' 'homeassistant')"

CUSTOM_BROKER="$(bashio::config 'mqtt_broker' '')"
CUSTOM_USER="$(bashio::config 'mqtt_user' '')"
CUSTOM_PASS="$(bashio::config 'mqtt_pass' '')"

if [ -n "${CUSTOM_BROKER}" ]; then
    export MQTT_BROKER="${CUSTOM_BROKER}"
    export MQTT_USER="${CUSTOM_USER}"
    export MQTT_PASS="${CUSTOM_PASS}"
    bashio::log.info "Using custom MQTT broker: ${MQTT_BROKER}"
elif bashio::services.available "mqtt"; then
    export MQTT_HOST="$(bashio::services mqtt 'host')"
    export MQTT_PORT="$(bashio::services mqtt 'port')"
    export MQTT_USER="$(bashio::services mqtt 'username')"
    export MQTT_PASS="$(bashio::services mqtt 'password')"
    bashio::log.info "Auto-configured MQTT from Home Assistant Supervisor (${MQTT_HOST}:${MQTT_PORT})"
else
    export MQTT_BROKER="tcp://core-mosquitto:1883"
    bashio::log.warning "Supervisor MQTT service not detected; falling back to ${MQTT_BROKER}"
fi

bashio::log.info "Starting go-thingy (sensors=${THINGY_SENSORS}, name=${THINGY_NAME:-<auto-discover>})"
exec /usr/local/bin/go-thingy

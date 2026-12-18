# Drybox firmware

The hardware target is a NodeMCU ESP8266 with a DHT11. The ESP32 dev board is a compile target.

## Wiring

Power the NodeMCU over USB. Wire the DHT11 with the board powered off.

| DHT11 | NodeMCU ESP8266 |
|---|---|
| VCC | 3V3 |
| GND | GND |
| DATA | D5 / GPIO14 |

Add a 4.7–10 kΩ pull-up from DATA to 3V3 if the module has none. Check the module's pinout and use 3.3 V logic. The DHT11 cannot reliably confirm humidity below 20% RH. See [Smart drybox wiring](../docs/smart-drybox.md#5-cảm-biến).

## Provision and flash

1. From the repository root, run `bash infrastructure/scripts/provision-node.sh drybox-001` against the running stack. See [node provisioning](../infrastructure/README.md#manage-nodes).
2. In `firmware/devices/drybox/include/`, copy `secrets.example.h` to `secrets.h`. Fill in the existing macros locally.

   | Macro | Value |
   |---|---|
   | `ENVIRO_WIFI_SSID` | `"<SET_BY_USER>"` |
   | `ENVIRO_WIFI_PASSWORD` | `"<SET_BY_USER>"` |
   | `ENVIRO_BROKER_HOST` | `"<SET_BY_USER>"` (broker's LAN IPv4 address) |
   | `ENVIRO_BROKER_PORT` | `1883` |
   | `ENVIRO_MQTT_USERNAME` | `"drybox-001"` |
   | `ENVIRO_MQTT_PASSWORD` | `"<SET_BY_USER>"` (from `secrets/nodes/drybox-001.env`) |
   | `ENVIRO_NTP_SERVER` | `"pool.ntp.org"` or the configured NTP host |

3. From `firmware/`, build, upload, and open the 115200 baud serial monitor.

   ```sh
   pio run -e drybox_esp8266
   pio run -e drybox_esp8266 -t upload
   pio device monitor -b 115200
   ```

   Without `secrets.h`, the build runs in placeholder mode and reports the missing configuration every 10 seconds over serial.

## Host checks

Run from `firmware/`.

```sh
pio test -e native
pio run -e drybox_esp8266 -e drybox_esp32
cd ../protocol
go test ./...
```

In the Windows executor sandbox, build the native suite with `pio test -e native --without-testing`, then run `.\.pio\build\native\program.exe` directly.

## Hardware checklist (AC-004)

Use a broker observer authorized to read the drybox topics and an authenticated API client. Record the date, firmware version, and observed result for each step.

1. **Boot counter.** Record the counter and boot ID from telemetry. Press Reset twice, recording both fields each time. The counter increases and the boot ID changes on each reset. Sequence starts at zero each boot.
2. **Connect order and retention.** With an observer subscribed before boot, confirm metadata arrives first, then online status, then telemetry. Open a fresh subscription and confirm both metadata and online status are retained.
3. **Cadence.** Observe at least three live telemetry publishes roughly 60 seconds apart. Confirm both metrics with units `Cel` and `%RH`, and check the independent 60-second heartbeat.
4. **Latest API.** Call `GET /api/v1/devices/drybox-001/latest` and compare the latest temperature and humidity with the published sample.
5. **Sensor error.** Disconnect DATA and wait through the next sample interval and its 2.1-second retry. Both values must be null with `quality: sensor_error`. Reconnect DATA and confirm valid readings resume.
6. **Broker outage.** Interrupt the node's access to the broker for ten minutes while leaving the broker and observer online. Observe retained offline LWT with reason `connection lost` after the connection times out. Restore access and confirm metadata and online status precede the FIFO backfill. Check distinct sequences and confirm the API shows no duplicate measurements or latest regression.
7. **Wi-Fi outage.** Turn the access point off and on with the node still powered. Confirm reconnection, the same boot ID and counter, and continued sequence numbering. These establish recovery without a watchdog reset.
8. **Power cycle.** Disconnect and restore USB power. Verify the new boot ID, higher persisted boot counter, reset sequence, and normal metadata, status and telemetry.
9. **NTP unavailable.** Block NTP access before a fresh boot. Confirm telemetry and heartbeat carry `time_quality: unsynced` with the timestamp key absent. Restore NTP and confirm subsequent messages have UTC timestamps and `time_quality: synced`.
10. **24-hour soak.** Record telemetry `health.free_heap` periodically for 24 hours. Confirm no sustained downward trend and check that the boot ID and counter stayed constant.

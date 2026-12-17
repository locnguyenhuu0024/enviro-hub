# Kiến trúc và đặc tả kỹ thuật EnviroHub

Trạng thái: thiết kế đề xuất, chưa triển khai. Mục tiêu là nền tảng self-hosted, modular, hardware-agnostic, extensible, không giới hạn ở Smart Home.

## 1. Mục tiêu và kiến trúc

Đa node ESP8266, ESP32, ESP32-C3/S3 và thiết bị mạng khác; mỗi node có nhiều sensor. Linux server tập trung; Flutter Mobile/Web/Tablet cùng codebase. Realtime, lịch sử, cảnh báo, online/offline; mở rộng automation, camera, máy in, OTA, năng lượng và edge AI.

```mermaid
flowchart TD
  N[ESP8266 / ESP32 nodes] -->|MQTT| M[Mosquitto]
  C[IP / ESP32-CAM / USB cameras] -->|RTSP or FFmpeg adapter| V[MediaMTX]
  P[Klipper / Moonraker printers] --> A[Printer adapter]
  M --> B[Go modular monolith]
  A --> B
  V -->|Metadata / status| B
  B --> D[(PostgreSQL)]
  V --> S[(Video filesystem)]
  B -->|REST and WebSocket| F[Flutter Mobile / Web]
  V -->|Authorized WebRTC / HLS| F
```

Video data plane độc lập với telemetry/control plane. Backend quản lý identity, registry, permissions, ingestion, rules, events và metadata; media server truyền video. Không truyền video qua MQTT hay REST telemetry. Không cần microservices/Kubernetes.

## 2. Technology stack

| Component | Proposal |
|---|---|
| Firmware | C/C++, PlatformIO, Arduino Framework |
| MQTT | Eclipse Mosquitto |
| Backend | Go modular monolith |
| API | REST, OpenAPI/JSON, WebSocket |
| Database | PostgreSQL; TimescaleDB tùy nhu cầu |
| UI | Flutter, Riverpod |
| Reverse proxy | Nginx |
| Deployment | Docker Compose trên Debian/Ubuntu |
| Authentication | User JWT/session, device credentials riêng |
| Remote access | VPN/Tailscale hoặc HTTPS/TLS |
| Observability | Prometheus/Grafana sau MVP |

## 3. Metric registry

Không hardcode temperature/humidity. Mỗi metric có identifier, data type, canonical unit, display name, quality và optional range. Node có thể khai báo nhiều sensor cùng metric type.

| Metric | Unit | Sensor tham khảo |
|---|---|---|
| temperature | °C | DS18B20, SHT31 |
| humidity | %RH | AHT20, SHT40 |
| pressure | hPa | BMP280 |
| dew_point | °C | Derived from T/RH |
| illuminance | lux | BH1750 |
| uv_index | UVI | LTR390 (cần hiệu chuẩn/chuyển đổi) |
| co2 | ppm | SCD40 |
| voc_index | index | SGP40 |
| pm1 / pm2_5 / pm10 | µg/m³ | PMS5003 |
| sound_level | dB | Microphone đã hiệu chuẩn |
| soil_moisture | % | Capacitive sensor đã hiệu chuẩn |
| water_level | mm | ToF |
| voltage | V | INA219 |
| current | A | INA219 |
| power | W | INA219 |
| motion | Boolean | PIR |
| door_state | Boolean | Reed switch |
| rssi | dBm | ESP |
| uptime | s | Firmware |
| free_heap | bytes | Firmware |

## 4. Device + Capabilities

Device không đồng nghĩa với MCU; có thể là camera IP, printer adapter, gateway. Một device có nhiều capabilities: telemetry, video_stream, snapshot, audio_stream, recording, motion_detection, object_detection, actuator, ptz, printer_monitoring, remote_config, ota. Phân biệt khả năng được thiết bị khai báo và chức năng thật sự được server hỗ trợ.

```json
{
  "device_id":"workshop-001",
  "name":"Workshop Monitoring Node",
  "hardware":"esp32-s3",
  "location":"workshop",
  "capabilities":["telemetry","video_stream","snapshot","remote_config"],
  "sensors":[{"id":"aht20","metrics":["temperature","humidity"]}],
  "streams":[{"id":"main","protocol":"mjpeg","resolution":"640x480"}]
}
```

Flutter sinh UI theo capability/metric, không phụ thuộc loại board. Registry lưu device identity, location, firmware version, last_seen, health, sensor definitions và stream metadata. Không gửi credential camera vào metadata công khai.

## 5. EnviroNode SDK

Module: Sensor Manager, Network Manager, MQTT Client, Config Manager, Telemetry Buffer, Health Monitor, Device Identity, OTA Manager (sau MVP). Driver độc lập transport và board.

```cpp
class ISensor {
public:
    virtual bool begin() = 0;
    virtual bool read() = 0;
    virtual const char* getId() = 0;
    virtual void serialize(JsonObject& output) = 0;
    virtual ~ISensor() = default;
};
```

Driver dự kiến: DHT11Sensor, AHT20Sensor, SHT31Sensor, BMP280Sensor, BH1750Sensor, SCD40Sensor, PMS5003Sensor. Board abstraction, sampling interval theo sensor, watchdog, nonblocking reconnect, bounded buffer. SDK ở dạng thư viện chung, mỗi node có cấu hình riêng.

## 6. MQTT v1

Prefix: env/v1/nodes/{id}/

| Suffix | Direction | Purpose |
|---|---|---|
| telemetry | node→server | Measurements |
| status | node→server | Online/offline, LWT |
| heartbeat | node→server | Liveness |
| metadata | node→server | Capabilities/sensors |
| config/set | server→node | Desired config |
| config/reported | node→server | Actual config |
| commands | server→node | Command |
| commands/ack | node→server | ACK |
| events | node→server | Events |

QoS 1 telemetry nếu MQTT client hỗ trợ publish QoS 1; chọn thư viện tương thích ESP8266/ESP32 và kiểm thử. Retain status/metadata phù hợp, không retain telemetry/commands. Commands cần command_id, deadline, authorization, ACK và idempotency. ACL theo node, credentials riêng; không cho node tự đăng ký tùy ý hoặc ghi topic của node khác.

```json
{
  "schema_version":1,
  "node_id":"drybox-001",
  "boot_id":"a81f29",
  "sequence":1024,
  "timestamp":"2026-12-17T07:30:00Z",
  "metrics":[
    {"sensor_id":"aht20_internal","type":"temperature","value":29.4,"unit":"Cel","quality":"good"},
    {"sensor_id":"aht20_internal","type":"humidity","value":14.2,"unit":"%RH","quality":"good"},
    {"sensor_id":"dht11_external","type":"humidity","value":75,"unit":"%RH","quality":"good"}
  ],
  "health":{"rssi":-62,"uptime_sec":86400}
}
```

Payload mẫu, dữ liệu giả lập. Timestamp UTC, server lưu received_at riêng. Khi NTP chưa đồng bộ, đánh dấu chất lượng thời gian và không tạo timestamp giả. Dedup message theo node_id + boot_id + sequence, unique metric trong message theo sensor_id + type. Xác thực node_id với topic và credentials, validate schema, giới hạn payload. Xử lý bản tin đến trễ/sai thứ tự, không cho dữ liệu cũ ghi đè latest.

## 7. Database

```mermaid
erDiagram
  LOCATIONS ||--o{ NODES : contains
  NODES ||--o{ SENSORS : has
  SENSORS ||--o{ MEASUREMENTS : produces
  METRIC_TYPES ||--o{ MEASUREMENTS : describes
  NODES ||--o{ STREAMS : exposes
  STREAMS ||--o{ RECORDINGS : records
  NODES ||--o{ EVENTS : emits
```

Tables:
- users, locations (parent_id), nodes/devices (location_id, hardware, last_seen_at), sensors (node_id, driver_type, name), metric_types (name, unit, data_type).
- measurements (sensor_id, metric_type_id, measured_at, received_at, typed value, quality); latest_measurements.
- telemetry_ingest_keys (dedup); device_credentials, device_configs, alert_rules, alert_events, commands, firmware_versions, audit_logs.
- streams, recordings, snapshots, events, event_media_links (camera phase).

Partition measurements theo thời gian khi cần, index sensor/metric/time. Store numeric/boolean/text theo kiểu có validation; không lưu lỗi sensor thành 0. PostgreSQL lưu metadata video, file video nằm trên filesystem riêng.

Storage: measurements/day = nodes × metrics × 86400 / interval_seconds. Ví dụ 10 nodes × 4 metrics × 1440 = 57.600/day, 21.024.000/year, khoảng 2,1 GB/year nếu 100 byte/measurement, chưa tính index/WAL/backup. Retention đề xuất raw 90 ngày, aggregate 5 phút 1 năm, hourly 3 năm, daily theo cấu hình. Aggregate số bằng min/max/avg/count; boolean cần thống kê phù hợp; không trộn metric/unit.

## 8. API và Flutter

API dự kiến: GET /api/v1/devices, /devices/{id}, /devices/{id}/latest, /devices/{id}/history, /locations, /alerts, /events; POST device provisioning, alert rules, commands, stream authorization. WebSocket cung cấp updates có sequence/version; reconnect và tải snapshot. OpenAPI là contract, pagination, UTC time ranges, authorization theo device. Chưa phải contract cuối cùng.

Screens: Overview, Locations, Devices, Device Detail, Analytics, Alert Center, Camera Center, Event Timeline, Automation, Firmware, Settings, System Health. Responsive cho mobile/tablet/web. Cards động theo metric/capability, live values, charts 1h/24h/7d, online/offline, data freshness, Wi-Fi signal, firmware, filter location. Camera grid, live view, playback và snapshot; printer progress, current job. Loading/error/empty states. Mockup gốc có drybox 14,2% RH, 29,4°C; phòng CO₂ 680 ppm, PM2.5 12 µg/m³; đều là dữ liệu giả lập, không phải kết quả đo.

## 9. Rules & automation

```json
{
  "name":"PETG humidity warning",
  "node_id":"drybox-001",
  "sensor_id":"aht20_internal",
  "metric":"humidity",
  "condition":{"operator":"gt","threshold":20,"duration_sec":3600},
  "recovery":{"operator":"lt","threshold":18,"duration_sec":600},
  "action":{"type":"notification"}
}
```

Rule engine backend; hysteresis, dwell time, cooldown, dedup notifications. Dữ liệu stale/missing không được coi là normal. Rules cho CO2, đất khô, node offline, printer lỗi, nhiệt cao. Sau MVP điều khiển quạt/tưới cây; bảo vệ nhiệt/điện độc lập server, fail-safe tại edge.

## 10. Reliability/security

| Failure | Handling |
|---|---|
| Wi-Fi/MQTT offline | Exponential backoff+jitter; bounded buffer |
| Duplicate/out-of-order | Idempotency, latest update theo timestamp/sequence |
| Sensor error | Quality flags, no fake data |
| MCU hangs | Watchdog |
| Power loss | LWT + heartbeat timeout |
| Clock drift | NTP, time quality |
| Server restart | Compose restart policy |
| Disk full | Retention, quotas, disk alert |
| Credential leaked | Revoke/rotate per-device credential |
| DB failure | Backup, restore test |
| Flutter disconnect | WebSocket reconnect + snapshot |

TLS khi phù hợp, network isolation, MQTT ACL, không mở broker trực tiếp Internet, secrets không commit, audit, least privilege, token expiration. Camera privacy/permissions xem tài liệu media.

## 11. Monorepo đề xuất

```text
enviro-hub/
├── firmware/
│   ├── lib/enviro_node/{core,network,mqtt,sensors,storage,config}/
│   ├── devices/{drybox_esp8266,air_quality_esp32,outdoor_esp32}/
│   └── platformio.ini
├── backend/
│   ├── cmd/server/
│   ├── internal/{auth,devices,telemetry,sensors,alerts,automation,realtime,database,media,printers}/
│   ├── migrations/
│   └── go.mod
├── app/
│   ├── lib/core/
│   ├── lib/features/{dashboard,devices,telemetry,analytics,alerts,settings,cameras,events}/
│   ├── lib/main.dart
│   └── pubspec.yaml
├── protocol/{schemas,mqtt-topics.md,openapi.yaml}
├── infrastructure/{mosquitto,nginx,mediamtx,docker-compose.yml}
├── tools/node-simulator/
├── tests/
├── docs/
└── README.md
```

Thư mục trên là kế hoạch, không khẳng định đã tạo source code.

## 12. References

- MQTT: https://mqtt.org/
- Mosquitto: https://mosquitto.org/documentation/
- PostgreSQL partitioning: https://www.postgresql.org/docs/current/ddl-partitioning.html
- Flutter: https://docs.flutter.dev/
- PlatformIO: https://docs.platformio.org/
- Go: https://go.dev/doc/

Các quyết định về stack, API, retention và schema là đề xuất; cần kiểm chứng trên phần cứng thật.

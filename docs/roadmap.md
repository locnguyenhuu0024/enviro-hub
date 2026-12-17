# Roadmap, triển khai và kiểm thử

Trạng thái: tài liệu đề xuất, chưa có implementation. Mục tiêu ưu tiên một vertical slice hoàn chỉnh thay vì triển khai tất cả tính năng cùng lúc.

## 1. Roadmap

| Phase | Deliverables |
|---|---|
| 1 Foundation | Docker Compose, Mosquitto, PostgreSQL, Go backend, MQTT schema v1, simulator |
| 2 First node and UI | ESP8266 + DHT11/AHT20 drybox, Flutter Mobile/Web, live dashboard, history, alerts |
| 3 Multi-node and camera | ESP32/C3/S3, device provisioning, sensor registry, locations, MediaMTX live view |
| 4 Printer | Klipper/Moonraker adapter, printer status and authorized commands |
| 5 Recording | Video retention, playback, snapshots, event correlation, print timelapse |
| 6 Automation and NVR | Rule engine nâng cao, notification, Frigate/go2rtc nếu cần |
| 7 Intelligence | Edge AI, computer vision, anomaly detection, OTA |
| 8 Research | Observability, load tests, resilience, adaptive sampling |

MVP chỉ gồm firmware dùng chung ESP8266/ESP32, protocol, MQTT, Go, PostgreSQL, Flutter, registry đa node, metric động, realtime, lịch sử, alert theo ngưỡng, simulator và Docker Compose. Camera capability model dự trù từ đầu, live video ở phase 3. Chưa cần microservices, Kubernetes, Kafka, AI, OTA hay điều khiển công suất lớn. Phase có thể điều chỉnh sau khi kiểm thử node thật.

## 2. Implementation order for coding agents

1. Viết ADRs cho các quyết định chưa xác nhận; chuẩn hóa JSON Schema MQTT, OpenAPI và device identity trước khi code.
2. Tạo monorepo theo architecture.md; Compose cho broker, database, backend, frontend reverse proxy. Dùng .env.example với placeholder, gitignore secrets, volume persistence, migrations.
3. Viết ingestion và registry với device credentials/ACL, validation, idempotency, latest, history, liveness. Tạo simulator CLI có configurable node count, metrics, interval, duplicate/out-of-order/error scenarios.
4. Viết firmware PlatformIO, sensor abstraction, AHT20/DHT11 driver, MQTT reconnect, telemetry buffer. Build cho ESP8266 và ESP32; không giả định phần cứng khác đã được test.
5. Flutter với Riverpod, responsive routing, API client, WebSocket reconnect, dashboard/device detail/history, rules/alerts.
6. Deploy thử trên Linux; kiểm tra restart, backup/restore, authentication, logs. Đánh giá tài nguyên trước khi thêm video.
7. Camera adapter và MediaMTX, xác thực stream, playback; printer integration sau đó.

Không đánh dấu tính năng là hoàn thành nếu chỉ tạo interface/mock. Ưu tiên test và tài liệu chạy local. Không hardcode SSID/password, broker credentials, token, RTSP URL chứa password. Mọi secrets do người vận hành cung cấp.

## 3. Acceptance criteria MVP đề xuất

- Một Linux server khởi động stack bằng Docker Compose với tài liệu hướng dẫn.
- Ít nhất một ESP8266 thật và simulator đa node gửi telemetry; firmware build cho ESP32.
- Thiết bị có danh tính riêng, không ghi topic của thiết bị khác.
- Flutter Mobile/Web xem latest/history theo node, sensor và metric; biểu đồ không hardcode metric, trạng thái stale/offline rõ.
- MQTT reconnect, duplicate không sinh bản ghi thừa, dữ liệu đến muộn không ghi đè giá trị mới hơn; lỗi sensor không thành giá trị 0.
- Drybox rule >20% RH trong 60 phút và recovery <18% trong 10 phút với dữ liệu hợp lệ; kiểm thử duration, stale, hysteresis.
- Server restart giữ dữ liệu đã lưu, backup và restore được kiểm thử.
- Camera phase: RTSP camera hoặc MJPEG adapter live view trên mobile/web với quyền hợp lệ; người không có quyền bị từ chối; offline state và reconnect.

Đây là tiêu chí mục tiêu, chưa có kết quả test.

## 4. Testing strategy

Unit: driver mocks, schema validators, rule engine, data quality, timestamp and dedup. Integration: MQTT broker + backend + DB, ACL, REST and WebSocket. E2E: simulator → ingest → database → dashboard → alert. Hardware-in-loop: ESP8266, ESP32, DHT11, AHT20; ngắt Wi-Fi/nguồn/cảm biến, kiểm tra reconnect. Media tests: camera offline, H.264 codec compatibility, WebRTC ICE, HLS latency, storage full, recording retention, unauthorized playback. Security tests: cross-node topic writes, expired token, access to another device, malformed payload, oversized payload, secret leakage.

## 5. Research opportunities

- IoT interoperability: schema/version compatibility across MCUs and sensor types.
- Distributed systems: duplicate/out-of-order messages, partitions, recovery and data loss.
- Time series: raw vs aggregate storage, query performance, retention.
- Observability: end-to-end telemetry latency p50/p95/p99, ingestion lag, throughput, errors, reconnect duration, dropped messages, broker/DB CPU/RAM/disk.
- Edge computing: buffer, local filtering and aggregation.
- Adaptive sampling: stable environment send every 5 min, rapid change every 10 s (hypothesis); compare baseline fixed 60 s, event detection delay, reconstruction error, bytes sent, storage, power.
- Anomaly detection: environmental changes, sensor drift, correlation with camera/printer events.
- Media benchmarking: time to first frame, live latency, dropped frames, CPU/GPU, bitrate, recording capacity.

Experiment matrix: 1/10/100 simulated nodes; 10/30/60/300-second intervals; 1/4/10 metrics; baseline vs adaptive sampling; network interruption and burst replay. Measure p50/p95/p99, throughput, loss/duplicates, memory, disk and CPU. Separate device timestamps from server timestamps and measure clock uncertainty. No performance claims before measurement.

## 6. Open decisions

- Linux server CPU/RAM/storage, number of nodes/cameras, LAN vs remote access.
- Exact sensor module and silica gel SDS, drybox dimensions and actual RH.
- MQTT client library supporting required QoS on both boards; pinned dependency versions.
- Go framework/database migration tooling; Flutter chart/video packages and browser codec support.
- User model, provisioning, notification channel, backup location and retention.
- Camera models, recording policy, whether Frigate is needed, printer API availability.

Các lựa chọn này là đề xuất kỹ thuật của assistant, không phải yêu cầu đã chốt. Repository này công khai, không lưu thông tin bí mật.

# EnviroHub

**Self-hosted, hardware-agnostic IoT, Video & Device Monitoring Platform**

Tài liệu thiết kế đề xuất, ngày 17/12/2026. Chưa phải phần mềm đã triển khai.

EnviroHub thống nhất giám sát môi trường, camera, máy in 3D, năng lượng và sự kiện trên Linux server, với Flutter Mobile/Web. Khởi nguồn từ thùng bảo quản PETG thụ động sử dụng ESP8266 và silica gel.

## Tài liệu

- [Kiến trúc và đặc tả kỹ thuật](docs/architecture.md)
- [Camera và tích hợp máy in](docs/video-and-printer.md)
- [Smart Drybox — node đầu tiên](docs/smart-drybox.md)
- [Roadmap, triển khai và kiểm thử](docs/roadmap.md)

## Công nghệ đề xuất

| Layer | Stack |
|---|---|
| Edge | ESP8266, ESP32/C3/S3; C/C++, PlatformIO, Arduino |
| Messaging | MQTT, Eclipse Mosquitto |
| Backend | Go modular monolith, REST/OpenAPI, WebSocket |
| Storage | PostgreSQL, filesystem video, TimescaleDB tùy nhu cầu |
| Media | MediaMTX, FFmpeg; Frigate ở giai đoạn sau |
| UI | Flutter, Riverpod |
| Infrastructure | Linux, Docker Compose, Nginx, VPN/Tailscale |

## Phạm vi

MVP: firmware dùng chung, MQTT, node registry, metric động, lịch sử, realtime dashboard, cảnh báo theo ngưỡng, node simulator và một drybox thật. Camera được dự trù trong mô hình thiết bị ngay từ đầu nhưng triển khai sau MVP. Không cần Kubernetes, microservices, Kafka, AI hay OTA ở MVP.

Yêu cầu đã xác định: đa node/đa cảm biến, Linux server, Flutter Mobile/Web, mở rộng camera. Các công nghệ còn lại là đề xuất cần xác nhận và benchmark. Không đưa credential, địa chỉ camera nội bộ hoặc dữ liệu cá nhân lên repository công khai.

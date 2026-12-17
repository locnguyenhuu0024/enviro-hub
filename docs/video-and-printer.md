# Camera, video và tích hợp máy in 3D

## 1. Phạm vi

EnviroHub hỗ trợ camera IP RTSP/ONVIF, ESP32-CAM, ESP32-S3 camera, USB webcam và Raspberry Pi camera. Camera là một Device có capability video_stream/snapshot/recording; không phải mọi camera đều hỗ trợ mọi capability. Video data plane độc lập MQTT telemetry. Chỉ triển khai camera sau MVP cảm biến, nhưng dự trù registry và event model từ đầu.

| Camera | Use case | Dự toán chưa xác minh |
|---|---|---|
| ESP32-CAM OV2640 | DIY, snapshot, quan sát máy in | 100–200k VND |
| ESP32-S3 camera | Edge prototype, sensor + camera | 200–500k VND |
| IP camera RTSP/ONVIF | 24/7, night vision, PoE | 400–1.500k VND |
| USB webcam | Cắm Linux/Raspberry Pi | 150–500k VND |
| Raspberry Pi camera | Computer vision, edge AI | Tùy máy tính nhúng |

Ưu tiên IP camera RTSP cho vận hành ổn định; ESP32-CAM cho nghiên cứu. PSRAM, Wi-Fi, độ phân giải và FPS giới hạn khả năng của ESP32. Không giả định mọi camera IP hỗ trợ ONVIF/RTSP, cần xác nhận model.

## 2. Media architecture

```mermaid
flowchart LR
  IP[IP camera RTSP] --> M[MediaMTX]
  ESP[ESP32-CAM HTTP MJPEG] --> FF[FFmpeg adapter]
  USB[USB webcam / Pi camera] --> FF
  FF --> M
  M -->|WebRTC low latency| UI[Flutter Mobile/Web]
  M -->|HLS live / playback service| UI
  M --> FS[(Recording filesystem)]
  M -. status .-> B[Go backend]
  B --> DB[(PostgreSQL metadata)]
  B -->|Auth and events| UI
```

MediaMTX làm stream routing, live view, recording/playback; không phải transcoder đa năng. FFmpeg chuyển MJPEG sang H.264 khi cần, kiểm tra browser/mobile codec compatibility. HLS có độ trễ cao hơn WebRTC; MP4 hoặc playback endpoint phù hợp xem lại. WebRTC cần cấu hình ICE và network reachability, có thể cần TURN khi truy cập từ xa. ONVIF discovery/PTZ chỉ khi thiết bị hỗ trợ; MVP camera có thể đăng ký RTSP URL thủ công. Không đưa RTSP credential xuống client.

## 3. Video stack

MediaMTX, FFmpeg, WebRTC, HLS/MP4, ONVIF, PostgreSQL metadata, HDD/SSD filesystem. Frigate/go2rtc ở giai đoạn NVR và object detection, tích hợp MQTT events. OpenCV/ONNX Runtime cho AI tùy chọn. Không xây lại toàn bộ NVR ngay từ đầu; không ghi hai pipeline trùng lặp.

## 4. Storage

GB/day = cameras × bitrate_Mbps × 3600 × hours_per_day / 8000.
Một camera 2 Mbps × 24h = 21,6 GB/ngày.
4 camera × 2 Mbps × 24h × 7 ngày = 604,8 GB; cộng 20% dự phòng = 725,76 GB. Băng thông ingress 8 Mbps, chưa tính overhead và người xem. Ghi theo sự kiện giả định 2h/ngày thay vì 24h giảm dung lượng 12 lần, nhưng thực tế phụ thuộc hoạt động.

Database chỉ lưu stream ID, camera ID, timestamp, recording segment, path, size, event ID. File video nằm trên filesystem riêng. Retention theo ngày/quota, xóa segment cũ an toàn, cảnh báo disk usage; cân nhắc backup chọn lọc sự kiện thay vì toàn bộ video. Tách ổ video khỏi database/OS khi khả thi.

## 5. Linux server tham khảo

| Resource | MVP | Mở rộng |
|---|---|---|
| CPU | Intel N100 hoặc tương đương | Intel Core i5 |
| RAM | 8 GB | 16–32 GB |
| OS | Debian/Ubuntu Server | Debian/Ubuntu Server |
| SSD hệ điều hành | 128–256 GB | 256–512 GB |
| Video HDD | 1 TB | 2–8 TB |
| Network | Gigabit Ethernet | Gigabit/PoE |
| Acceleration | Quick Sync nếu hỗ trợ | iGPU/GPU, tùy AI |

Chưa benchmark, có thể chạy nhẹ hơn khi chỉ restream không transcode; AI và transcode nhiều camera cần đo CPU/GPU thực tế.

## 6. Printer adapter

Tích hợp Klipper/Moonraker API và WebSocket; printer là device có capability printer_monitoring và actuator nếu được cấp quyền. Thu thập print state, progress, current job, temperature, estimated time (nếu có), events. Camera liên kết bằng device ID/location. Lệnh pause/resume/cancel qua backend được xác thực, audit, ACK; không tự động phát lệnh nguy hiểm. Firmware/máy in giữ các bảo vệ vật lý độc lập. Không giả định mọi máy in hỗ trợ Moonraker.

## 7. Unified Event Timeline

Event model: event_id, device_id, event_type, occurred_at, received_at, severity, payload, correlation_id optional, media references. Đồng bộ NTP, UTC. Liên kết dữ liệu theo thời gian không mặc nhiên chứng minh quan hệ nhân quả.

| Event | Reaction |
|---|---|
| Drybox RH rises | Log sensor event |
| Drybox opened | Snapshot nếu có camera liên kết |
| Print started | Begin recording/timelapse |
| Printer error | Snapshot + alert |
| Motion detected | Event recording |
| Room temperature anomaly | Alert + linked snapshot |
| Camera disconnected | Offline event |
| AI print failure | Notify, human verification |
| Print completed | Finish timelapse |

Ví dụ giả lập: 10:00 drybox RH tăng 15→28%, camera ghi lại thời điểm mở nắp, printer đang in. UI hiển thị chart humidity cùng các thanh timeline recording và print job. Người dùng truy xuất video/snapshot theo timestamp. Không coi dữ liệu minh họa là kết quả đo thật.

## 8. Flutter

Overview: số thiết bị, camera, online, alert; camera preview, metric cards, printer progress. Camera Center: grid, live view, offline state, chọn main/substream. Playback: chọn thời điểm, seek, clip/snapshot theo event. Sensors: dynamic metric cards và charts. Events: timeline filter theo device/location/type/severity. Mobile và Web cần kiểm thử player riêng, adaptive layout, reconnect, loading/error. Không tự phát đồng thời tất cả stream chất lượng cao.

## 9. Security/privacy

Không public RTSP/MQTT trực tiếp Internet; camera VLAN nếu có, HTTPS/TLS, VPN/Tailscale. Backend cấp quyền theo device/stream; media server enforce authorization độc lập, token ngắn hạn. Mã hóa hoặc bảo vệ credential at rest; không lưu credential trong log. Audit xem/tải video, retention, quyền xóa, hạn chế ghi âm mặc định. Chỉ triển khai tại nơi có quyền giám sát và thông báo phù hợp.

## 10. References

- MediaMTX: https://mediamtx.org/docs/
- FFmpeg: https://ffmpeg.org/documentation.html
- Frigate: https://docs.frigate.video/
- Espressif camera: https://github.com/espressif/esp32-camera
- Moonraker: https://moonraker.readthedocs.io/
- ONVIF: https://www.onvif.org/

Tất cả camera, codec, server sizing và protocol integration là phương án thiết kế, chưa kiểm thử thực tế.

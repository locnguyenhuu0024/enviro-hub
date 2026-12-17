# Smart Drybox — node đầu tiên

## 1. Bối cảnh và mục tiêu

Tận dụng thùng xốp, ESP8266 NodeMCU, DHT11 và 1 kg silica gel xanh dương đã mua để bảo quản PETG chi phí thấp. Ưu tiên drybox thụ động, không điện trở nhiệt, không quạt, không gia nhiệt thùng xốp. ESP8266 chỉ giám sát. Thùng 40–60 L, 4–6 cuộn 1 kg là giả định thiết kế, chưa xác nhận kích thước thật.

Gia nhiệt giúp nước khuếch tán khỏi filament, đối lưu phân phối khí, loại bỏ hơi nước bằng thông gió hoặc desiccant. Thùng kín chỉ làm nóng không loại bỏ nước. Silica gel duy trì độ ẩm thấp và hỗ trợ hút ẩm chậm, không thay thế máy sấy nhiệt khi PETG đã nhiễm ẩm nặng. Thùng EPS dễ cháy, không đặt heater trong thùng; nếu cần sấy nhiệt, dùng thiết bị chuyên dụng phù hợp.

## 2. Nhiệt độ sấy tham khảo (không áp dụng cho thùng xốp)

| Filament | Nhiệt độ / thời gian tham khảo |
|---|---|
| PLA | 45°C / 6h |
| PETG | 55°C / 6h |
| TPU | 60°C / 4–6h |
| ASA | 80°C / 4h |
| PC | 85°C / 5h |
| PA/Nylon | 90°C hoặc cao hơn, tùy loại |

Tuân thủ hướng dẫn từng nhà sản xuất filament và spool. Drybox là bảo quản, không phải lò sấy. PLA/PLA+/PETG/ABS/ASA có thể bảo quản bằng silica gel khi đã khô; TPU, nylon, PA-CF cần kiểm soát ẩm nghiêm ngặt hơn.

## 3. RH mục tiêu cho PETG

Mục tiêu dưới 20% RH, vận hành khoảng 10–15% RH ở nhiệt độ phòng. Dải đề xuất: dưới 10 rất khô; 10–15 lý tưởng; 15–20 tốt; 20–30 theo dõi; 30–40 kiểm tra; trên 40 không nên duy trì. Đây không phải ngưỡng bắt buộc cho tất cả PETG. RH không phải hàm lượng nước trong sợi nhựa. Ẩm kế có sai số, đặc biệt ở vùng thấp. Độ ẩm không khí thấp không chứng minh filament đã khô.

## 4. Bố trí và silica gel

Thùng sạch, khô, nắp có gioăng hoặc băng keo; không khoan lỗ thông gió. Các spool dựng hoặc nằm tùy kích thước, không chặn cảm biến. Đặt túi/khay silica gel tách khỏi filament, cảm biến trong thùng ở vị trí đại diện, không sát hạt hoặc nguồn nhiệt. ESP8266 ngoài thùng, dây đi qua lỗ làm kín.

Với 40–60 L, thử 500 g, phần còn lại giữ kín để luân phiên. Quy tắc dự toán DIY 8–16 g/L (không phải định mức kỹ thuật); tối ưu qua thực nghiệm, độ kín và tần suất mở thùng. Không cần quạt/điện để hút ẩm.

| Desiccant | Nhận xét |
|---|---|
| Silica gel trắng | Ưu tiên lâu dài, không cần chỉ thị khi có cảm biến |
| Silica gel cam | Chọn loại không cobalt, kiểm tra SDS |
| Silica gel xanh | Có thể chứa cobalt chloride; kiểm tra SDS trước sử dụng |
| Molecular sieve 3A | Hút ẩm sâu, tái sinh khó hơn |
| Calcium chloride | Tạo dung dịch muối, không ưu tiên |

Đã mua 1 kg loại xanh. Không xác định thành phần chỉ dựa vào màu. Loại cobalt chloride truyền thống đổi xanh→tím→hồng khi hút ẩm. Nếu chưa mở và đổi được, ưu tiên đổi sang trắng hoặc cam đã xác nhận thành phần. Nếu có cobalt chloride hoặc không rõ thành phần, ưu tiên không sử dụng; hỏi người bán SDS, tuân thủ SDS về bảo hộ, xử lý và thải bỏ. Không tạo bụi, không nghiền, không để trẻ em/vật nuôi tiếp xúc, không dùng lò thực phẩm tái sinh, không gia nhiệt trong thùng xốp. Nếu SDS xác nhận phù hợp, dùng túi desiccant giữ hạt/bụi, cách ly filament, tái sinh riêng theo hướng dẫn nhà sản xuất. Không giả định màu đổi là phép đo RH chính xác.

## 5. Cảm biến

| Sensor | RH range thông dụng | Accuracy điển hình | Interface |
|---|---|---|---|
| DHT11 | 20–90% (tùy phiên bản) | ±5% RH | Digital |
| DHT22 | 0–100% | ±2% RH | Digital |
| AHT20 | 0–100% | ±2% RH | I2C |
| SHT30 | 0–100% | ±3% RH | I2C |
| SHT31 | 0–100% | ±2% RH | I2C |
| SHT40 | 0–100% | ±1.8% RH | I2C |

Các thông số điển hình không đảm bảo trên toàn dải, cần kiểm tra datasheet đúng phiên bản và module. DHT11 nhiệt độ 0–50°C, sai số ±2°C, độ phân giải RH thông dụng 1%. Không đáng tin cậy để xác nhận RH dưới 20%. Tận dụng DHT11 đo môi trường ngoài, AHT20 bên trong là lựa chọn tiết kiệm. SHT31/SHT40 nếu cần độ chính xác cao hơn, không ưu tiên mua DHT22 mới. Không xem 0% RH là số đo tin cậy mặc định.

### Wiring (NodeMCU ESP8266)

| ESP8266 | AHT20/SHT module |
|---|---|
| 3V3 | VCC |
| GND | GND |
| D2 / GPIO4 | SDA |
| D1 / GPIO5 | SCL |

AHT20 address 0x38, Adafruit AHTX0; SHT31 0x44 mặc định, Adafruit SHT31; SHT40 0x44 thông dụng, Adafruit SHT4x. AHT20/SHT cùng bus cần địa chỉ không xung đột. DHT11 VCC 3V3, GND GND, DATA D5/GPIO14 (hoặc D2 khi chưa dùng I2C). Pull-up 4.7–10k tới 3V3 nếu module chưa có. Xác nhận pinout, nguồn 3.3V và pull-up của module trước khi nối. Nguồn USB 5V cấp board, không cấp logic 5V trực tiếp GPIO.

## 6. BOM (giá dự toán VND, chưa xác minh)

- ESP8266, DHT11, thùng xốp, dây Dupont, nguồn USB: tận dụng.
- Silica gel 1kg: 50–100k, đã mua loại xanh.
- AHT20: 25–50k; SHT31: 60–120k; SHT40: 80–150k; DHT22: 40–80k.
- Băng keo/gioăng: 10–20k; thùng nếu chưa có 0–40k; ẩm kế mini tùy chọn 20–35k.
- Phương án thụ động không MCU: khoảng 80–195k; ESP8266+DHT11 tận dụng: khoảng 60–110k; thêm AHT20: khoảng 85–160k theo giả định băng keo 10k. Chi phí mua mới hiện tại có thể chỉ là cảm biến và vật liệu làm kín.

## 7. Firmware và telemetry

Giai đoạn standalone tùy chọn: ESP8266WebServer, Arduino/PlatformIO, LittleFS lưu config, RAM ring buffer 1440 mẫu/24h (6 byte/mẫu ~8.4 KiB nếu cấu trúc thật sự 6 byte), mất lịch sử khi restart, mDNS drybox.local, GET /api/status, GET /api/history. Không cần VPS/database cho standalone. Giai đoạn EnviroHub: dùng MQTT và backend trung tâm thay vì phụ thuộc web server cục bộ.

Node ID drybox-001, sampling 60 giây. AHT20 internal T/RH; DHT11 external T/RH; RSSI, free heap, uptime. Quality flags cho lỗi/dải đo thấp. Cảnh báo RH trong thùng >20% liên tục 60 phút, recovery <18% trong 10 phút (ngưỡng đề xuất, chỉ áp dụng cảm biến phù hợp). DHT11 standalone chỉ theo dõi xu hướng; cảnh báo >30% trong 60 phút nếu chưa có cảm biến tốt hơn, không xác nhận 10–20%. Không cảnh báo giả ngay khi mở nắp; ghi event nếu có reed switch.

## 8. Thực nghiệm

1. Đo RH/T trong thùng kín chưa có silica gel.
2. Dùng 100, 250, 500 g hạt khô trong các lần thử có điều kiện tương đương; ghi tải filament, nhiệt độ, độ kín, RH ngoài.
3. Ghi đường cong RH trong 24–48h, thời gian đạt <20% và 15% RH.
4. Mở nắp 30 giây, đo thời gian phục hồi.
5. Theo dõi ngày hoạt động trước khi cần thay/tái sinh.
6. Nếu có cân đủ chính xác, cân hạt trước/sau để đánh giá lượng nước hấp phụ. Không suy ra trực tiếp độ ẩm filament từ RH không khí.
7. So sánh chất lượng bản in PETG trước/sau khi cần; tiếng nổ lách tách, stringing, bề mặt là dấu hiệu tham khảo, không phải phép đo định lượng.

Dữ liệu mockup 14.2% RH trong, 75% RH ngoài, 29.4°C chỉ minh họa. Không có kết quả đo thực tế.

## 9. Tham khảo

- Prusa knowledge base: https://help.prusa3d.com/ (drying filament, drybox).
- Datasheet AHT20, DHT11, SHT3x/SHT4x theo nhà sản xuất, SDS đúng sản phẩm silica gel.
- Sensirion: https://sensirion.com/

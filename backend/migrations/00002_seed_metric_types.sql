-- +goose Up
INSERT INTO metric_types (key, display_name, canonical_unit, data_type) VALUES
    ('temperature', 'Temperature', 'Cel', 'numeric'),
    ('humidity', 'Humidity', '%RH', 'numeric'),
    ('pressure', 'Pressure', 'hPa', 'numeric'),
    ('dew_point', 'Dew Point', 'Cel', 'numeric'),
    ('illuminance', 'Illuminance', 'lx', 'numeric'),
    ('uv_index', 'Uv Index', 'UVI', 'numeric'),
    ('co2', 'Co2', 'ppm', 'numeric'),
    ('voc_index', 'Voc Index', '1', 'numeric'),
    ('pm1', 'Pm1', 'ug/m3', 'numeric'),
    ('pm2_5', 'Pm2 5', 'ug/m3', 'numeric'),
    ('pm10', 'Pm10', 'ug/m3', 'numeric'),
    ('sound_level', 'Sound Level', 'dB', 'numeric'),
    ('soil_moisture', 'Soil Moisture', '%', 'numeric'),
    ('water_level', 'Water Level', 'mm', 'numeric'),
    ('voltage', 'Voltage', 'V', 'numeric'),
    ('current', 'Current', 'A', 'numeric'),
    ('power', 'Power', 'W', 'numeric'),
    ('motion', 'Motion', 'bool', 'boolean'),
    ('door_state', 'Door State', 'bool', 'boolean'),
    ('rssi', 'Rssi', 'dBm', 'numeric'),
    ('uptime', 'Uptime', 's', 'numeric'),
    ('free_heap', 'Free Heap', 'By', 'numeric');

-- +goose Down
DELETE FROM metric_types WHERE key IN (
    'temperature', 'humidity', 'pressure', 'dew_point', 'illuminance', 'uv_index',
    'co2', 'voc_index', 'pm1', 'pm2_5', 'pm10', 'sound_level', 'soil_moisture',
    'water_level', 'voltage', 'current', 'power', 'motion', 'door_state', 'rssi',
    'uptime', 'free_heap'
);

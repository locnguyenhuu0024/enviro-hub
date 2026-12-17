const healthJson = '{"status":"ok"}';
const systemJson =
    '{"version":"test-version","telegram_configured":false,"realtime_path":"/api/v1/stream"}';
const unauthorizedJson =
    '{"type":"about:blank","title":"Unauthorized","status":401,"detail":"Credentials rejected."}';
const livenessJson =
    '{"state":"online","last_seen_at":"2026-12-17T00:00:00Z","stale_after_sec":180,"offline_after_sec":600}';
const deviceJson =
    '{"node_id":"sample-node","name":null,"hardware":null,"firmware_version":null,"enabled":true,"liveness":$livenessJson}';
const metricsJson =
    '{"items":[{"key":"custom_metric","display_name":"Custom sensor","unit":"%RH","data_type":"numeric"}]}';
const readingJson =
    '{"sensor_id":"sample-sensor","metric":"custom_metric","value":32.5,"unit":"%RH","quality":"out_of_range","measured_at":null,"received_at":"2026-12-17T00:00:00Z","time_quality":"unsynced","boot_counter":1,"sequence":2}';

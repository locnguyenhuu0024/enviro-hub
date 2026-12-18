typedef Json = Map<String, dynamic>;

DateTime? _optionalDate(Object? value) =>
    value == null ? null : DateTime.parse(value as String);

List<T> _items<T>(Object? value, T Function(Json) parse) =>
    (value as List<dynamic>).cast<Json>().map(parse).toList(growable: false);

enum DeviceState { online, stale, offline }

enum MetricQuality {
  good('good'),
  uncertain('uncertain'),
  outOfRange('out_of_range'),
  sensorError('sensor_error');

  const MetricQuality(this.wireName);
  final String wireName;

  static MetricQuality fromWire(String name) =>
      values.firstWhere((quality) => quality.wireName == name);
}

class Liveness {
  Liveness.fromJson(Json json)
    : state = DeviceState.values.byName(json['state'] as String),
      lastSeenAt = _optionalDate(json['last_seen_at']),
      staleAfter = Duration(seconds: json['stale_after_sec'] as int),
      offlineAfter = Duration(seconds: json['offline_after_sec'] as int);

  final DeviceState state;
  final DateTime? lastSeenAt;
  final Duration staleAfter;
  final Duration offlineAfter;

  DeviceState stateAt(DateTime now) {
    final seen = lastSeenAt;
    // A server-reported offline status can be an immediate LWT notification.
    if (seen == null || state == DeviceState.offline) {
      return DeviceState.offline;
    }
    final age = now.difference(seen);
    if (age >= offlineAfter) return DeviceState.offline;
    if (age >= staleAfter || state == DeviceState.stale) {
      return DeviceState.stale;
    }
    return DeviceState.online;
  }
}

class DeviceSummary {
  DeviceSummary.fromJson(Json json)
    : id = json['node_id'] as String,
      name = json['name'] as String?,
      hardware = json['hardware'] as String?,
      firmwareVersion = json['firmware_version'] as String?,
      enabled = json['enabled'] as bool,
      liveness = Liveness.fromJson(json['liveness'] as Json);

  final String id;
  final String? name;
  final String? hardware;
  final String? firmwareVersion;
  final bool enabled;
  final Liveness liveness;
}

class Sensor {
  Sensor.fromJson(Json json)
    : id = json['sensor_id'] as String,
      driver = json['driver'] as String;

  final String id;
  final String driver;
}

class DeviceDetail extends DeviceSummary {
  DeviceDetail.fromJson(super.json)
    : sampleIntervalSec = json['sample_interval_sec'] as int,
      capabilities = List<String>.unmodifiable(json['capabilities'] as List),
      createdAt = DateTime.parse(json['created_at'] as String),
      sensors = _items(json['sensors'], Sensor.fromJson),
      super.fromJson();

  final int sampleIntervalSec;
  final List<String> capabilities;
  final DateTime createdAt;
  final List<Sensor> sensors;
}

class DevicePage {
  DevicePage.fromJson(Json json)
    : items = _items(json['items'], DeviceSummary.fromJson),
      nextCursor = json['next_cursor'] as String?;

  final List<DeviceSummary> items;
  final String? nextCursor;
}

class MetricReading {
  MetricReading.fromJson(Json json, {String? historyMetric})
    : sensorId = json['sensor_id'] as String,
      metric = historyMetric ?? json['metric'] as String,
      value = json['value'],
      unit = json['unit'] as String,
      quality = MetricQuality.fromWire(json['quality'] as String),
      measuredAt = _optionalDate(json['measured_at']),
      receivedAt = DateTime.parse(json['received_at'] as String),
      timeQuality = json['time_quality'] as String,
      bootCounter = json['boot_counter'] as int?,
      sequence = json['sequence'] as int?,
      effectiveAt = _optionalDate(json['effective_at']);

  final String sensorId;
  final String metric;
  final Object? value;
  final String unit;
  final MetricQuality quality;
  final DateTime? measuredAt;
  final DateTime receivedAt;
  final String timeQuality;
  final int? bootCounter;
  final int? sequence;
  final DateTime? effectiveAt;
}

class LatestReadings {
  LatestReadings.fromJson(Json json)
    : nodeId = json['node_id'] as String,
      items = _items(json['items'], MetricReading.fromJson);

  final String nodeId;
  final List<MetricReading> items;
}

class HistoryPage {
  HistoryPage.fromJson(Json json)
    : nodeId = json['node_id'] as String,
      metric = json['metric'] as String,
      sensorId = json['sensor_id'] as String?,
      from = DateTime.parse(json['from'] as String),
      to = DateTime.parse(json['to'] as String),
      items = _items(
        json['items'],
        (item) => MetricReading.fromJson(
          item,
          historyMetric: json['metric'] as String,
        ),
      ),
      nextCursor = json['next_cursor'] as String?;

  final String nodeId;
  final String metric;
  final String? sensorId;
  final DateTime from;
  final DateTime to;
  final List<MetricReading> items;
  final String? nextCursor;
}

enum MetricDataType { numeric, boolean, text }

class MetricType {
  MetricType.fromJson(Json json)
    : key = json['key'] as String,
      displayName = json['display_name'] as String,
      unit = json['unit'] as String,
      dataType = MetricDataType.values.byName(json['data_type'] as String);

  static List<MetricType> listFromJson(Json json) =>
      _items(json['items'], MetricType.fromJson);

  final String key;
  final String displayName;
  final String unit;
  final MetricDataType dataType;
}

class SystemInfo {
  SystemInfo.fromJson(Json json)
    : version = json['version'] as String,
      telegramConfigured = json['telegram_configured'] as bool,
      realtimePath = json['realtime_path'] as String;

  final String version;
  final bool telegramConfigured;
  final String realtimePath;
}

class Health {
  Health.fromJson(Json json) : status = json['status'] as String;

  final String status;
}

class Readiness {
  Readiness.fromJson(Json json)
    : status = json['status'] as String,
      database = (json['checks'] as Json)['database'] as bool,
      mqtt = (json['checks'] as Json)['mqtt'] as bool;

  final String status;
  final bool database;
  final bool mqtt;
}

class SeriesBucket {
  SeriesBucket.fromJson(Json json)
    : start = DateTime.parse(json['bucket_start'] as String),
      min = (json['min'] as num?)?.toDouble(),
      max = (json['max'] as num?)?.toDouble(),
      average = (json['avg'] as num?)?.toDouble();

  final DateTime start;
  final double? min, max, average;
}

class AlertRule {
  AlertRule.fromJson(Json json)
    : id = json['id'] as int,
      version = json['version'] as int,
      input = Map.unmodifiable({
        for (final field in _inputFields) field: json[field],
      }),
      hasOpenAlert = _items(
        json['states'],
        (state) => state['active_event_id'] as int?,
      ).any((id) => id != null);

  static const _inputFields = [
    'name',
    'node_id',
    'sensor_id',
    'metric',
    'enabled',
    'notify_telegram',
    'operator',
    'threshold',
    'duration_sec',
    'recovery',
    'cooldown_sec',
  ];

  static List<AlertRule> listFromJson(Json json) =>
      _items(json['items'], AlertRule.fromJson);

  final int id, version;
  final Json input;
  final bool hasOpenAlert;
  String get name => input['name'] as String;
  bool get enabled => input['enabled'] as bool;
}

class AlertEvent {
  AlertEvent.fromJson(Json json)
    : id = json['id'] as int,
      revision = json['revision'] as int,
      snapshot = json['rule_snapshot'] as Json,
      nodeId = json['node_id'] as String,
      sensorId = json['sensor_id'] as String,
      metric = json['metric'] as String,
      unit = json['unit'] as String,
      state = json['state'] as String,
      triggeredAt = DateTime.parse(json['triggered_at'] as String),
      triggerEffectiveAt = DateTime.parse(
        json['trigger_effective_at'] as String,
      ),
      triggerValue = json['trigger_value'] as num,
      resolvedAt = _optionalDate(json['resolved_at']),
      resolution = json['resolution'] as String?,
      resolveValue = json['resolve_value'] as num?,
      staleSince = _optionalDate(json['data_stale_since']),
      acknowledgedAt = _optionalDate(json['acknowledged_at']);

  final int id, revision;
  final Json snapshot;
  final String nodeId, sensorId, metric, unit, state;
  final DateTime triggeredAt, triggerEffectiveAt;
  final DateTime? resolvedAt, staleSince, acknowledgedAt;
  final num triggerValue;
  final num? resolveValue;
  final String? resolution;
  String get name => snapshot['name'] as String? ?? metric;
}

class AlertDetail {
  AlertDetail.fromJson(Json json)
    : event = AlertEvent.fromJson(json),
      deliveries = _items(json['deliveries'], NotificationDelivery.fromJson);

  final AlertEvent event;
  final List<NotificationDelivery> deliveries;
}

class NotificationDelivery {
  NotificationDelivery.fromJson(Json json)
    : channel = json['channel'] as String,
      kind = json['kind'] as String,
      status = json['status'] as String,
      attempts = json['attempts'] as int,
      lastError = json['last_error'] as String?,
      createdAt = DateTime.parse(json['created_at'] as String),
      nextAttemptAt = _optionalDate(json['next_attempt_at']),
      sentAt = _optionalDate(json['sent_at']);

  final String channel, kind, status;
  final int attempts;
  final String? lastError;
  final DateTime createdAt;
  final DateTime? nextAttemptAt, sentAt;
}

class AlertPage {
  AlertPage.fromJson(Json json)
    : items = _items(json['items'], AlertEvent.fromJson),
      nextCursor = json['next_cursor'] as String?;

  final List<AlertEvent> items;
  final String? nextCursor;
}

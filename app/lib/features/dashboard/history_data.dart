import '../../core/api/api_client.dart';
import '../../core/api/dto.dart';
import '../../core/realtime/realtime_client.dart';

enum HistoryRange {
  hour(Duration(hours: 1), 0),
  day(Duration(days: 1), 300),
  week(Duration(days: 7), 1800);

  const HistoryRange(this.duration, this.bucketSeconds);
  final Duration duration;
  final int bucketSeconds;
}

class SeriesPoint {
  const SeriesPoint(this.at, this.value, {this.min, this.max});
  final DateTime at;
  final double? value, min, max;
}

DateTime readingTime(MetricReading reading) =>
    reading.effectiveAt ?? reading.measuredAt ?? reading.receivedAt;

class HistoryData {
  HistoryData({
    this.raw = const [],
    this.buckets = const [],
    this.partial = false,
  });
  final List<MetricReading> raw;
  final List<SeriesPoint> buckets;
  final bool partial;

  List<SeriesPoint> get points => buckets.isNotEmpty
      ? buckets
      : [
          for (final reading in raw)
            SeriesPoint(readingTime(reading), rawHistoryValue(reading)),
        ];

  static Future<HistoryData> load(
    HttpApiClient api,
    String node,
    MetricReading metric,
    HistoryRange range,
    DateTime end,
  ) async {
    final start = end.subtract(range.duration);
    if (range.bucketSeconds > 0) {
      final buckets = await api.series(
        node,
        metric.metric,
        sensorId: metric.sensorId,
        from: start,
        to: end,
        bucketSeconds: range.bucketSeconds,
      );
      final points = <SeriesPoint>[];
      final step = Duration(seconds: range.bucketSeconds);
      for (final bucket in buckets) {
        if (points.isNotEmpty &&
            bucket.start.difference(points.last.at) > step) {
          points.add(SeriesPoint(points.last.at.add(step), null));
        }
        points.add(
          SeriesPoint(
            bucket.start,
            bucket.average,
            min: bucket.min,
            max: bucket.max,
          ),
        );
      }
      return HistoryData(buckets: points);
    }
    String? cursor;
    final raw = <MetricReading>[];
    for (var page = 0; page < 5; page++) {
      final response = await api.history(
        node,
        metric.metric,
        sensorId: metric.sensorId,
        from: start,
        to: end,
        cursor: cursor,
      );
      raw.addAll(response.items);
      cursor = response.nextCursor;
      if (cursor == null) break;
    }
    return HistoryData(raw: raw, partial: cursor != null);
  }

  HistoryData withLive(Iterable<MetricReading> updates, DateTime end) {
    final start = end.subtract(HistoryRange.hour.duration);
    final unique = <Object, MetricReading>{};
    for (final reading in [...raw, ...updates]) {
      final time = readingTime(reading);
      if (time.isBefore(start) || time.isAfter(end)) continue;
      final key = reading.bootCounter == null || reading.sequence == null
          ? reading.receivedAt
          : (reading.bootCounter, reading.sequence);
      final current = unique[key];
      if (current == null || isNewerReading(reading, current)) {
        unique[key] = reading;
      }
    }
    final ordered = unique.values.toList()
      ..sort((a, b) => readingTime(a).compareTo(readingTime(b)));
    return HistoryData(raw: ordered, partial: partial);
  }
}

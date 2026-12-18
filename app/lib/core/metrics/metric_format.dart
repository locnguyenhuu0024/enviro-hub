import 'package:intl/intl.dart';

import '../api/dto.dart';

class MetricRegistry {
  MetricRegistry(Iterable<MetricType> types)
    : _types = {for (final type in types) type.key: type};

  final Map<String, MetricType> _types;

  bool isNumeric(MetricReading reading) =>
      _types[reading.metric]?.dataType == MetricDataType.numeric ||
      (_types[reading.metric] == null && reading.value is num);

  String label(MetricReading reading) =>
      _types[reading.metric]?.displayName ?? reading.metric;

  String unit(MetricReading reading) =>
      _types[reading.metric]?.unit ?? reading.unit;
}

class MetricFormatter {
  MetricFormatter(String locale)
    : _numbers = NumberFormat.decimalPattern(locale)
        ..minimumFractionDigits = 0
        ..maximumFractionDigits = 12;

  final NumberFormat _numbers;

  bool hasError(MetricReading reading) =>
      reading.value == null || reading.quality == MetricQuality.sensorError;

  double? chartValue(MetricReading reading) {
    final value = reading.value;
    return !hasError(reading) && value is num ? value.toDouble() : null;
  }

  String? format(
    MetricReading reading,
    String unit, {
    String Function(bool)? booleanLabel,
  }) {
    if (hasError(reading)) return null;
    final value = reading.value;
    final rendered = switch (value) {
      num value => _numbers.format(value),
      bool value => booleanLabel?.call(value) ?? value.toString(),
      _ => value.toString(),
    };
    final prefix = reading.quality == MetricQuality.uncertain ? '~' : '';
    final suffix = switch (unit) {
      'Cel' => ' °C',
      '%RH' => ' % RH',
      'lx' => ' lux',
      '' => '',
      _ => ' $unit',
    };
    return '$prefix$rendered$suffix';
  }
}

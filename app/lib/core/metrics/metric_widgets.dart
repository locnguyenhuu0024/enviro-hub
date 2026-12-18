import 'dart:async';

import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../l10n/app_strings.dart';
import '../api/dto.dart';
import 'metric_format.dart';

export 'metric_format.dart' show MetricRegistry;

class LivenessBadge extends StatefulWidget {
  const LivenessBadge({
    super.key,
    required this.liveness,
    this.now = DateTime.now,
  });
  final Liveness liveness;
  final DateTime Function() now;

  @override
  State<LivenessBadge> createState() => _LivenessBadgeState();
}

class _LivenessBadgeState extends State<LivenessBadge> {
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(
      const Duration(seconds: 10),
      (_) => setState(() {}),
    );
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final state = widget.liveness.stateAt(widget.now());
    final label = AppStrings.of(context).text(state.name);
    final colors = Theme.of(context).colorScheme;
    final (icon, color) = switch (state) {
      DeviceState.online => (Icons.check_circle_outline, colors.primary),
      DeviceState.stale => (Icons.schedule, colors.tertiary),
      DeviceState.offline => (Icons.cloud_off_outlined, colors.error),
    };
    return Semantics(
      label: label,
      excludeSemantics: true,
      child: _StatusLabel(icon: icon, label: label, color: color),
    );
  }
}

class MetricValueTile extends StatelessWidget {
  const MetricValueTile({
    super.key,
    required this.reading,
    required this.registry,
    required this.state,
    this.now,
  });

  final MetricReading reading;
  final MetricRegistry registry;
  final DeviceState state;
  final DateTime? now;

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final title = registry.label(reading);
    final lastKnown = state != DeviceState.online;
    final formatter = MetricFormatter(strings.locale.toLanguageTag());
    final value = formatter.format(
      reading,
      registry.unit(reading),
      booleanLabel: (value) => strings.text(value ? 'yes' : 'no'),
    );
    final (quality, qualityColor, qualityIcon) = switch (reading.quality) {
      _ when value == null => (
        'sensorError',
        colors.error,
        Icons.error_outline,
      ),
      MetricQuality.outOfRange => (
        'outOfRange',
        colors.tertiary,
        Icons.warning_amber,
      ),
      MetricQuality.uncertain => (
        'uncertain',
        colors.onSurfaceVariant,
        Icons.help_outline,
      ),
      _ => (null, colors.onSurface, Icons.check),
    };
    final qualityLabel = quality == null ? null : strings.text(quality);
    final lastKnownLabel = lastKnown ? strings.text('lastKnown') : null;
    final unsynced = reading.measuredAt == null
        ? strings.text('unsynced')
        : null;
    final age = _age(strings);
    final number = formatter.chartValue(reading);
    final signal =
        reading.sensorId == '_node' &&
            reading.metric == 'rssi' &&
            number != null
        ? number
        : null;
    final signalLabel = signal == null
        ? null
        : strings.text('signalStrength', value: _barsFor(signal).toString());
    final color = lastKnown ? colors.onSurfaceVariant : colors.onSurface;

    return Semantics(
      container: true,
      excludeSemantics: true,
      label: [
        title,
        ?value,
        ?qualityLabel,
        ?lastKnownLabel,
        ?unsynced,
        age,
        ?signalLabel,
      ].join(', '),
      child: Card(
        color: lastKnown
            ? colors.surfaceContainerHigh
            : colors.surfaceContainerLow,
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: 6,
            children: [
              Text(title, style: theme.textTheme.titleMedium),
              if (value != null)
                Wrap(
                  crossAxisAlignment: WrapCrossAlignment.center,
                  spacing: 8,
                  children: [
                    if (signal != null) SignalBars(dbm: signal, color: color),
                    Text(
                      value,
                      style: theme.textTheme.headlineSmall?.copyWith(
                        color: reading.quality == MetricQuality.outOfRange
                            ? colors.tertiary
                            : color,
                      ),
                    ),
                  ],
                ),
              if (qualityLabel != null)
                _StatusLabel(
                  icon: qualityIcon,
                  label: qualityLabel,
                  color: qualityColor,
                ),
              if (lastKnownLabel != null)
                _StatusLabel(
                  icon: Icons.history,
                  label: lastKnownLabel,
                  color: color,
                ),
              if (unsynced != null)
                _StatusLabel(
                  icon: Icons.schedule,
                  label: unsynced,
                  color: color,
                ),
              Text(
                age,
                style: theme.textTheme.bodySmall?.copyWith(color: color),
              ),
            ],
          ),
        ),
      ),
    );
  }

  String _age(AppStrings strings) {
    final duration = (now ?? DateTime.now()).difference(reading.receivedAt);
    final (key, count) = switch (duration.inMinutes) {
      >= 60 => ('hoursAgo', duration.inHours),
      >= 1 => ('minutesAgo', duration.inMinutes),
      _ => ('secondsAgo', duration.isNegative ? 0 : duration.inSeconds),
    };
    return strings.text(
      key,
      value: NumberFormat.decimalPattern(strings.locale.toLanguageTag())
          .format(count),
    );
  }
}

class _StatusLabel extends StatelessWidget {
  const _StatusLabel({
    required this.icon,
    required this.label,
    required this.color,
  });
  final IconData icon;
  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) => Align(
    alignment: AlignmentDirectional.centerStart,
    child: DecoratedBox(
      decoration: BoxDecoration(
        color: color.withValues(alpha: .09),
        borderRadius: BorderRadius.circular(12),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 5),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, color: color, size: 16),
            const SizedBox(width: 6),
            Flexible(
              child: Text(label, style: TextStyle(color: color)),
            ),
          ],
        ),
      ),
    ),
  );
}

/// The reserved node sensor carries health metrics in the Phase 1 API.
class MetricGroups extends StatelessWidget {
  const MetricGroups({
    super.key,
    required this.registry,
    required this.readings,
    required this.state,
    this.onHistory,
  });

  final MetricRegistry registry;
  final Iterable<MetricReading> readings;
  final DeviceState state;
  final ValueChanged<MetricReading>? onHistory;

  @override
  Widget build(BuildContext context) {
    final groups = <String, List<MetricReading>>{};
    final health = <MetricReading>[];
    for (final reading in readings) {
      if (reading.sensorId == '_node') {
        health.add(reading);
      } else {
        (groups[reading.sensorId] ??= []).add(reading);
      }
    }
    final titleStyle = Theme.of(context).textTheme.titleLarge;
    Iterable<Widget> tiles(MetricReading reading) sync* {
      yield MetricValueTile(reading: reading, registry: registry, state: state);
      if (onHistory != null && registry.isNumeric(reading)) {
        yield Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton(
            onPressed: () => onHistory!(reading),
            child: Text(
              AppStrings.of(context)
                  .text('metricHistory', value: registry.label(reading)),
            ),
          ),
        );
      }
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 12,
      children: [
        for (final group in groups.entries) ...[
          Text(group.key, style: titleStyle, semanticsLabel: group.key),
          for (final reading in group.value) ...tiles(reading),
        ],
        if (health.isNotEmpty) ...[
          Text(AppStrings.of(context).text('deviceHealth'), style: titleStyle),
          for (final reading in health) ...tiles(reading),
        ],
      ],
    );
  }
}

int _barsFor(double dbm) => switch (dbm) {
  >= -55 => 4,
  >= -67 => 3,
  >= -75 => 2,
  >= -90 => 1,
  _ => 0,
};

class SignalBars extends StatelessWidget {
  const SignalBars({super.key, required this.dbm, required this.color});
  final double dbm;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final bars = _barsFor(dbm);
    return Row(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.end,
      spacing: 2,
      children: [
        for (var index = 0; index < 4; index++)
          Container(
            width: 4,
            height: 5 + 4.0 * index,
            color: index < bars ? color : color.withValues(alpha: .25),
          ),
      ],
    );
  }
}

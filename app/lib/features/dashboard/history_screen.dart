import 'dart:async';
import 'dart:math';

import 'package:fl_chart/fl_chart.dart';
import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../core/api/api_client.dart';
import '../../core/api/dto.dart';
import '../../core/metrics/metric_format.dart';
import '../../core/realtime/realtime_client.dart';
import '../../core/ui/async_state_view.dart';
import '../../l10n/app_strings.dart';
import 'history_data.dart';

class HistoryScreen extends StatefulWidget {
  const HistoryScreen({
    super.key,
    required this.api,
    required this.node,
    required this.metric,
    required this.registry,
    required this.events,
    required this.snapshotRevision,
    required this.onBack,
  });

  final HttpApiClient api;
  final String node;
  final MetricReading metric;
  final MetricRegistry registry;
  final Stream<RealtimeEvent> events;
  final int snapshotRevision;
  final VoidCallback onBack;

  @override
  State<HistoryScreen> createState() => _HistoryScreenState();
}

class _HistoryScreenState extends State<HistoryScreen> {
  late final StreamSubscription<RealtimeEvent> _events;
  HistoryRange _range = HistoryRange.hour;
  HistoryData? _data;
  DateTime _end = DateTime.now();
  final _pending = <MetricReading>[];
  Timer? _refresh;
  bool _loading = true;
  Object? _error;
  int _request = 0;

  @override
  void initState() {
    super.initState();
    _events = widget.events.listen(_append);
    unawaited(_load());
  }

  @override
  void didUpdateWidget(HistoryScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.snapshotRevision != widget.snapshotRevision) {
      unawaited(_load());
    }
  }

  void _select(HistoryRange range) {
    if (range == _range) return;
    _refresh?.cancel();
    if (range != HistoryRange.hour) {
      _refresh = Timer.periodic(const Duration(minutes: 5), (_) => _load());
    }
    setState(() {
      _range = range;
      _data = null;
      _pending.clear();
    });
    unawaited(_load());
  }

  Future<void> _load() async {
    final request = ++_request;
    final end = DateTime.now();
    final range = _range;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final data = await HistoryData.load(
        widget.api,
        widget.node,
        widget.metric,
        range,
        end,
      );
      if (!mounted || request != _request) return;
      setState(() {
        _end = range == HistoryRange.hour && _pending.isNotEmpty
            ? DateTime.now()
            : end;
        _data = range == HistoryRange.hour
            ? data.withLive(_pending, _end)
            : data;
        _pending.clear();
      });
    } catch (error) {
      if (mounted && request == _request) setState(() => _error = error);
    } finally {
      if (mounted && request == _request) setState(() => _loading = false);
    }
  }

  void _append(RealtimeEvent event) {
    if (_range != HistoryRange.hour ||
        event.type != 'measurement' ||
        event.data['node_id'] != widget.node ||
        event.data['metric'] != widget.metric.metric ||
        event.data['sensor_id'] != widget.metric.sensorId) {
      return;
    }
    final reading = MetricReading.fromJson(event.data);
    final now = DateTime.now();
    if (_loading) _pending.add(reading);
    setState(() {
      _end = now;
      _data = (_data ?? HistoryData()).withLive([reading], now);
    });
  }

  @override
  void dispose() {
    _refresh?.cancel();
    unawaited(_events.cancel());
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final data = _data;
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton(
            onPressed: widget.onBack,
            child: Text(strings.text('backToDevice')),
          ),
        ),
        Text(
          strings.text('history'),
          style: Theme.of(context).textTheme.headlineMedium,
        ),
        Text(widget.registry.label(widget.metric)),
        Wrap(
          spacing: 8,
          children: [
            for (final range in HistoryRange.values)
              OutlinedButton(
                onPressed: () => _select(range),
                style: OutlinedButton.styleFrom(
                  minimumSize: const Size(48, 48),
                ),
                child: Semantics(
                  selected: range == _range,
                  child: Text(strings.text('range_${range.name}')),
                ),
              ),
          ],
        ),
        AsyncStateView(
          loading: _loading,
          error: _error,
          onRetry: _load,
          data: data == null || data.points.isEmpty
              ? null
              : _HistoryChart(
                  data: data,
                  range: _range,
                  end: _end,
                  unit: widget.registry.unit(widget.metric),
                ),
        ),
      ],
    );
  }
}

class _HistoryChart extends StatelessWidget {
  const _HistoryChart({
    required this.data,
    required this.range,
    required this.end,
    required this.unit,
  });
  final HistoryData data;
  final HistoryRange range;
  final DateTime end;
  final String unit;

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final points = data.points;
    final values = points.where((point) => point.value != null).toList();
    final theme = Theme.of(context);
    final locale = strings.locale.toLanguageTag();
    final number = NumberFormat.decimalPattern(locale)
      ..maximumFractionDigits = 2;
    final clock = range == HistoryRange.hour
        ? DateFormat.Hm(locale)
        : DateFormat.Md(locale).add_Hm();
    final start = end.subtract(range.duration);
    final axis = [start, start.add(range.duration ~/ 2), end];
    final summary = values.isEmpty
        ? strings.text('noNumericSamples')
        : [
            strings.text(
              'historyMin',
              value: number.format(
                values.map((point) => point.min ?? point.value!).reduce(min),
              ),
            ),
            strings.text(
              'historyMax',
              value: number.format(
                values.map((point) => point.max ?? point.value!).reduce(max),
              ),
            ),
            strings.text(
              'historyLast',
              value: number.format(values.last.value!),
            ),
            if (unit.isNotEmpty) unit,
          ].join(' · ');
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 8,
      children: [
        if (data.partial) Text(strings.text('partialHistory')),
        if (values.isNotEmpty)
          ExcludeSemantics(
            child: SizedBox(
              height: 200,
              child: LineChart(
                LineChartData(
                  minX: 0,
                  maxX: range.duration.inSeconds.toDouble(),
                  titlesData: const FlTitlesData(show: false),
                  lineTouchData: const LineTouchData(enabled: false),
                  lineBarsData: [
                    LineChartBarData(
                      color: theme.colorScheme.primary,
                      spots: [
                        for (final point in points)
                          if (point.value case final value?)
                            FlSpot(
                              max(
                                0,
                                point.at.difference(start).inMilliseconds /
                                    1000,
                              ),
                              value,
                            )
                          else
                            FlSpot.nullSpot,
                      ],
                    ),
                  ],
                ),
                duration: Duration.zero,
              ),
            ),
          ),
        Wrap(
          alignment: WrapAlignment.spaceBetween,
          spacing: 8,
          children: [
            for (final time in axis) Text(clock.format(time.toLocal())),
          ],
        ),
        Semantics(liveRegion: true, child: Text(summary)),
      ],
    );
  }
}

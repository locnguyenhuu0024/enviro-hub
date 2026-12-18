import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/api/api_client.dart';
import '../../core/api/dto.dart';
import '../../core/config/settings_controller.dart';
import '../../core/metrics/metric_widgets.dart';
import '../../core/realtime/realtime_client.dart';
import '../../core/realtime/visibility_stub.dart'
    if (dart.library.js_interop) '../../core/realtime/visibility_web.dart';
import '../../core/ui/async_state_view.dart';
import '../../l10n/app_strings.dart';
import '../alerts/alert_activity.dart';
import 'history_screen.dart';

class DashboardScreen extends ConsumerStatefulWidget {
  const DashboardScreen({
    super.key,
    required this.settings,
    this.alertActivity,
  });
  final SettingsController settings;
  final AlertActivity? alertActivity;

  @override
  ConsumerState<DashboardScreen> createState() => _DashboardScreenState();
}

class _DashboardScreenState extends ConsumerState<DashboardScreen> {
  final _devices = <String, DeviceSummary>{};
  final _readings = <String, Map<(String, String), MetricReading>>{};
  final _liveness = <String, Liveness>{};
  final _events = StreamController<RealtimeEvent>.broadcast(sync: true);
  MetricRegistry _registry = MetricRegistry([]);
  late final int _revision = widget.settings.connectionRevision;
  late final _settings = widget.settings.current;
  late final _api = HttpApiClient(
    _settings.baseUrl!,
    _settings.token,
    ref.read(httpClientProvider),
    onUnauthorized: _reject,
  );
  StreamRealtimeClient? _client;
  AppLifecycleListener? _lifecycle;
  VoidCallback? _unwatch;
  Timer? _ageTick;
  Future<void>? _request;
  String? _cursor, _selected;
  MetricReading? _history;
  bool _loading = true;
  Object? _error;
  String? _connectionError;
  int _snapshotRevision = 0;

  void _reject() => widget.settings.rejectCredentials(_revision);

  @override
  void initState() {
    super.initState();
    unawaited(_start());
    _ageTick = Timer.periodic(const Duration(seconds: 10), (_) => _changed());
  }

  void _changed() {
    if (mounted) setState(() {});
  }

  Future<void> _start() async {
    setState(() {
      _loading = true;
      _error = null;
      _connectionError = null;
    });
    final base = _settings.baseUrl!;
    if (kIsWeb && Uri.base.scheme == 'https' && base.scheme == 'http') {
      setState(() {
        _connectionError = 'mixedContent';
        _loading = false;
      });
      return;
    }
    try {
      final system = await _api.system();
      if (!mounted) return;
      final open = ref.read(realtimeSocketProvider);
      final uri = base
          .resolve(system.realtimePath)
          .replace(scheme: base.scheme == 'https' ? 'wss' : 'ws');
      final client = StreamRealtimeClient(
        open: () => open(uri),
        credential: _settings.token,
        reload: () async {
          try {
            await _load(throwOnError: true);
          } finally {
            if (mounted) widget.alertActivity?.refresh(resync: true);
          }
        },
        onEvent: _onEvent,
        onUnauthorized: _reject,
      );
      _client = client..addListener(_changed);
      if (kIsWeb) {
        _unwatch = watchTabVisibility((hidden) {
          if (hidden) {
            client.setBackground(const Duration(seconds: 60));
          } else {
            client.resume();
          }
        });
      } else if (defaultTargetPlatform == TargetPlatform.android ||
          defaultTargetPlatform == TargetPlatform.iOS) {
        _lifecycle = AppLifecycleListener(
          onPause: () => client.setBackground(const Duration(seconds: 30)),
          onResume: client.resume,
        );
      }
      // REST remains usable while the stream is unreachable.
      widget.alertActivity?.refresh();
      await _load();
      if (mounted) unawaited(client.connect());
    } catch (error) {
      if (mounted) {
        setState(() {
          _error = error;
          _loading = false;
        });
      }
    }
  }

  Future<void> _load({bool more = false, bool throwOnError = false}) async {
    final previous = _request;
    if (previous != null) {
      await previous;
      if (!mounted || more) return;
      return _load(throwOnError: throwOnError);
    }
    final request = _fetch(more);
    _request = request;
    try {
      await request;
    } finally {
      if (identical(_request, request)) _request = null;
    }
    if (throwOnError && _error != null) throw _error!;
  }

  Future<void> _fetch(bool more) async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final registry = more ? _registry : MetricRegistry(await _api.metrics());
      final nodes = <String, DeviceSummary>{};
      final readings = <LatestReadings>[];
      String? cursor = more ? _cursor : null;
      final pages = more
          ? 1
          : (_devices.length / 50).ceil().clamp(1, _devices.length + 1);
      for (var page = 0; page < pages; page++) {
        final result = await _api.devices(cursor: cursor, limit: 50);
        for (final device in result.items) {
          nodes[device.id] = device;
        }
        readings.addAll(
          await Future.wait(
            result.items.map((device) => _api.latest(device.id)),
          ),
        );
        cursor = result.nextCursor;
        if (!mounted || cursor == null) break;
      }
      if (!mounted) return;
      setState(() {
        _registry = registry;
        if (!more) {
          _devices.clear();
          _liveness.clear();
          _readings.removeWhere((key, _) => !nodes.containsKey(key));
          _snapshotRevision++;
        }
        _devices.addAll(nodes);
        for (final latest in readings) {
          for (final reading in latest.items) {
            _merge(latest.nodeId, reading);
          }
        }
        _cursor = cursor;
        _loading = false;
      });
    } catch (error) {
      if (mounted) {
        setState(() {
          _error = error;
          _loading = false;
        });
      }
    }
  }

  bool _merge(String node, MetricReading reading) {
    final readings = _readings.putIfAbsent(node, () => {});
    final key = (reading.sensorId, reading.metric);
    final old = readings[key];
    if (old != null && !isNewerReading(reading, old)) return false;
    readings[key] = reading;
    return true;
  }

  void _onEvent(RealtimeEvent event) {
    if (event.type == 'alert' || event.type == 'alert_state') {
      final payload = event.data['event'];
      final id = payload is Json ? payload['id'] : null;
      widget.alertActivity?.refresh(id: id is int ? id : null);
      return;
    }
    final node = event.data['node_id'];
    if (node is! String || !_devices.containsKey(node)) return;
    if (event.type == 'measurement') {
      final reading = MetricReading.fromJson(event.data);
      if (_merge(node, reading)) {
        final live = _liveness[node] ?? _devices[node]!.liveness;
        final seen = live.lastSeenAt;
        if (seen == null || reading.receivedAt.isAfter(seen)) {
          _liveness[node] = _updatedLiveness(
            live,
            'online',
            reading.receivedAt.toIso8601String(),
          );
        }
      }
      _events.add(event);
    } else if (event.type == 'liveness') {
      _liveness[node] = _updatedLiveness(
        _devices[node]!.liveness,
        event.data['state'],
        event.data['last_seen_at'],
      );
    }
    _changed();
  }

  Liveness _updatedLiveness(Liveness base, Object? state, Object? seen) =>
      Liveness.fromJson({
        'state': state,
        'last_seen_at': seen,
        'stale_after_sec': base.staleAfter.inSeconds,
        'offline_after_sec': base.offlineAfter.inSeconds,
      });

  @override
  void dispose() {
    _ageTick?.cancel();
    _lifecycle?.dispose();
    _unwatch?.call();
    _client?.dispose();
    unawaited(_events.close());
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final client = _client;
    final selected = _devices[_selected];
    final history = _history;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (_connectionError case final key?)
          Padding(
            padding: const EdgeInsets.all(16),
            child: Text(strings.text(key)),
          ),
        if (client != null)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Wrap(
              crossAxisAlignment: WrapCrossAlignment.center,
              spacing: 12,
              children: [
                Semantics(
                  liveRegion: true,
                  child: Text(strings.text('stream_${client.state.name}')),
                ),
                if (client.state != RealtimeState.live)
                  TextButton(
                    onPressed: client.retryNow,
                    child: Text(strings.text('retryNow')),
                  ),
              ],
            ),
          ),
        Expanded(
          child: LayoutBuilder(
            builder: (context, constraints) {
              final overview = _overview(strings);
              if (selected == null && constraints.maxWidth < 720) {
                return overview;
              }
              final detail = selected == null
                  ? Center(child: Text(strings.text('selectDevice')))
                  : history == null
                  ? _detail(selected)
                  : HistoryScreen(
                      key: ValueKey((
                        selected.id,
                        history.sensorId,
                        history.metric,
                      )),
                      api: _api,
                      node: selected.id,
                      metric: history,
                      registry: _registry,
                      events: _events.stream,
                      snapshotRevision: _snapshotRevision,
                      onBack: () => setState(() => _history = null),
                    );
              final width = MediaQuery.sizeOf(context).width;
              if (width < 840) return selected == null ? overview : detail;
              return Row(
                children: [
                  SizedBox(width: constraints.maxWidth * .36, child: overview),
                  const VerticalDivider(width: 1),
                  Expanded(child: detail),
                ],
              );
            },
          ),
        ),
      ],
    );
  }

  Widget _overview(AppStrings strings) => ListView(
    padding: const EdgeInsets.all(16),
    children: [
      Text(
        strings.text('overview'),
        style: Theme.of(context).textTheme.headlineMedium,
      ),
      AsyncStateView(
        loading: _loading,
        error: _error,
        onRetry: () => _client == null ? _start() : _load(),
        data: _devices.isEmpty
            ? null
            : Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  for (final device in _devices.values) _deviceCard(device),
                  if (_cursor != null)
                    OutlinedButton(
                      onPressed: _loading ? null : () => _load(more: true),
                      child: Text(strings.text('loadMore')),
                    ),
                ],
              ),
      ),
    ],
  );

  Widget _deviceCard(DeviceSummary device) {
    final live = _liveness[device.id] ?? device.liveness;
    final readings = _readings[device.id]?.values ?? const <MetricReading>[];
    return Card(
      key: ValueKey(device.id),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          TextButton(
            onPressed: () => setState(() {
              _selected = device.id;
              _history = null;
            }),
            child: Text(device.name ?? device.id, semanticsLabel: device.id),
          ),
          Padding(
            padding: const EdgeInsets.all(8),
            child: LivenessBadge(liveness: live),
          ),
          MetricGroups(
            registry: _registry,
            readings: readings,
            state: live.stateAt(DateTime.now()),
          ),
        ],
      ),
    );
  }

  Widget _detail(DeviceSummary device) => _DevicePane(
    key: ValueKey(device.id),
    api: _api,
    device: device,
    registry: _registry,
    liveness: _liveness[device.id] ?? device.liveness,
    readings: _readings[device.id]?.values ?? const [],
    onBack: () => setState(() => _selected = null),
    onHistory: (reading) => setState(() => _history = reading),
  );
}

class _DevicePane extends StatefulWidget {
  const _DevicePane({
    super.key,
    required this.api,
    required this.device,
    required this.registry,
    required this.liveness,
    required this.readings,
    required this.onBack,
    required this.onHistory,
  });

  final HttpApiClient api;
  final DeviceSummary device;
  final MetricRegistry registry;
  final Liveness liveness;
  final Iterable<MetricReading> readings;
  final VoidCallback onBack;
  final ValueChanged<MetricReading> onHistory;

  @override
  State<_DevicePane> createState() => _DevicePaneState();
}

class _DevicePaneState extends State<_DevicePane> {
  DeviceDetail? _detail;
  bool _loading = true;
  Object? _error;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final detail = await widget.api.device(widget.device.id);
      if (mounted) setState(() => _detail = detail);
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final detail = _detail;
    final readings = widget.readings;
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton(
            onPressed: widget.onBack,
            child: Text(strings.text('overview')),
          ),
        ),
        Text(
          widget.device.name ?? widget.device.id,
          style: Theme.of(context).textTheme.headlineMedium,
        ),
        LivenessBadge(liveness: widget.liveness),
        AsyncStateView(
          loading: _loading,
          error: _error,
          onRetry: _load,
          data: detail == null && readings.isEmpty
              ? null
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    for (final sensor in detail?.sensors ?? const <Sensor>[])
                      if (!readings.any(
                        (reading) => reading.sensorId == sensor.id,
                      ))
                        Text('${sensor.id} · ${sensor.driver}'),
                    MetricGroups(
                      registry: widget.registry,
                      readings: readings,
                      state: widget.liveness.stateAt(DateTime.now()),
                      onHistory: widget.onHistory,
                    ),
                  ],
                ),
        ),
      ],
    );
  }
}

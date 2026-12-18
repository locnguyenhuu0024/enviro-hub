import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

import '../api/dto.dart';
import '../metrics/metric_format.dart';

abstract interface class RealtimeClient {
  Future<void> connect();
  Future<void> disconnect();
}

enum RealtimeState { connecting, live, reconnecting, offline }

class RealtimeEvent {
  RealtimeEvent(Json json)
    : type = json['type'] as String,
      epoch = json['epoch'] as String,
      seq = json['seq'] as int,
      data = json['data'] as Json;

  final String type;
  final String epoch;
  final int seq;
  final Json data;
}

class RealtimeSocket {
  RealtimeSocket(this.inbound, this.send, this.close, {this.closeCode});
  final Stream<Object?> inbound;
  final void Function(String) send;
  final VoidCallback close;
  final int? Function()? closeCode;
}

final realtimeSocketProvider = Provider<Future<RealtimeSocket> Function(Uri)>(
  (_) => (uri) async {
    final channel = WebSocketChannel.connect(uri);
    try {
      await channel.ready.timeout(const Duration(seconds: 10));
    } catch (_) {
      unawaited(
        channel.sink.close().then<void>((_) {}, onError: (Object _) {}),
      );
      rethrow;
    }
    return RealtimeSocket(
      channel.stream,
      channel.sink.add,
      () => unawaited(
        channel.sink.close().then<void>((_) {}, onError: (Object _) {}),
      ),
      closeCode: () => channel.closeCode,
    );
  },
);

bool isNewerReading(MetricReading candidate, MetricReading current) {
  final (boot, sequence) = (candidate.bootCounter, candidate.sequence);
  final (previousBoot, previousSequence) = (
    current.bootCounter,
    current.sequence,
  );
  if (boot != null &&
      previousBoot != null &&
      sequence != null &&
      previousSequence != null) {
    if (boot != previousBoot) return boot > previousBoot;
    if (sequence != previousSequence) return sequence > previousSequence;
  }
  return candidate.receivedAt.isAfter(current.receivedAt);
}

double? rawHistoryValue(MetricReading reading) =>
    MetricFormatter('en').chartValue(reading);

Duration reconnectDelay(int attempt, double random) => Duration(
  milliseconds: min(
    30000,
    ((1000 << min(attempt, 5)) * (.8 + .4 * random)).round(),
  ),
);

class StreamRealtimeClient extends ChangeNotifier implements RealtimeClient {
  StreamRealtimeClient({
    required this.open,
    required this.credential,
    required this.reload,
    required this.onEvent,
    required this.onUnauthorized,
  });

  final Future<RealtimeSocket> Function() open;
  final String credential;
  final Future<void> Function() reload;
  final void Function(RealtimeEvent) onEvent;
  final VoidCallback onUnauthorized;

  RealtimeState state = RealtimeState.offline;
  final _random = Random();
  final _buffer = <RealtimeEvent>[];
  RealtimeSocket? _socket;
  StreamSubscription<Object?>? _subscription;
  Timer? _retry, _ping, _silence, _stable, _debounce, _background;
  Duration _heartbeat = const Duration(seconds: 5);
  String? _epoch;
  int _seq = 0, _generation = 0, _attempt = 0;
  bool _disposed = false, _suspended = false, _opening = false;
  bool _snapshot = false, _reloadPending = false;

  void _setState(RealtimeState next) {
    if (state == next) return;
    state = next;
    if (!_disposed) notifyListeners();
  }

  @override
  Future<void> connect() async {
    if (_disposed || _suspended || _opening || _socket != null) return;
    _retry?.cancel();
    final generation = ++_generation;
    _opening = true;
    _setState(
      _attempt == 0 ? RealtimeState.connecting : RealtimeState.reconnecting,
    );
    try {
      final socket = await open();
      if (generation != _generation) {
        socket.close();
        return;
      }
      _socket = socket;
      _subscription = socket.inbound.listen(
        (frame) {
          if (generation == _generation) _receive(frame);
        },
        onDone: () {
          if (generation == _generation) _failed(socket.closeCode?.call());
        },
        onError: (Object _) {
          if (generation == _generation) _failed(socket.closeCode?.call());
        },
      );
      socket.send(jsonEncode({'type': 'auth', 'token': credential}));
      _heartbeat = const Duration(seconds: 5);
      _watchSilence();
    } catch (_) {
      if (generation == _generation) _failed(null);
    } finally {
      if (generation == _generation) _opening = false;
    }
  }

  void _watchSilence() {
    _silence?.cancel();
    _silence = Timer(
      _heartbeat * 2 + const Duration(milliseconds: 1),
      () => _failed(null),
    );
  }

  void _receive(Object? frame) {
    _watchSilence();
    try {
      final json = jsonDecode(frame as String) as Json;
      if (json['v'] != 1) return;
      final event = RealtimeEvent(json);
      if (_epoch == null) {
        if (event.type != 'hello') return;
        final seconds = event.data['heartbeat_sec'] as int;
        if (seconds <= 0) return;
        _epoch = event.epoch;
        _seq = event.seq;
        _heartbeat = Duration(seconds: seconds);
        _watchSilence();
        _ping = Timer.periodic(_heartbeat, (_) {
          try {
            _socket?.send('{"type":"ping"}');
          } catch (_) {
            _failed(null);
          }
        });
        _stable = Timer(const Duration(seconds: 60), () => _attempt = 0);
        unawaited(_loadSnapshot());
        return;
      }

      if (event.epoch != _epoch) {
        _epoch = event.epoch;
        _seq = event.seq;
        _buffer.clear();
        _scheduleSnapshot();
      } else if (event.type == 'resync_required') {
        _scheduleSnapshot();
      } else if (event.seq <= _seq) {
        return;
      } else {
        if (event.type == 'pong' || event.seq - _seq > 1) _scheduleSnapshot();
        _seq = event.seq;
      }
      if (event.type == 'pong' ||
          event.type == 'hello' ||
          event.type == 'resync_required') {
        return;
      }
      if (_snapshot || _reloadPending) {
        _buffer.add(event);
      } else {
        onEvent(event);
      }
    } on FormatException {
      // Ignore malformed frames without exposing their contents.
    } on TypeError {
      // Ignore frames with invalid field types.
    }
  }

  void _scheduleSnapshot() {
    if (_reloadPending) return;
    _reloadPending = true;
    if (!_snapshot) {
      _debounce = Timer(const Duration(milliseconds: 250), _loadSnapshot);
    }
  }

  Future<void> _loadSnapshot() async {
    final generation = _generation;
    _reloadPending = false;
    _snapshot = true;
    try {
      await reload();
    } catch (_) {
      if (generation == _generation) _failed(null);
      return;
    }
    if (generation != _generation) return;
    _snapshot = false;
    if (_reloadPending) {
      _debounce = Timer(const Duration(milliseconds: 250), _loadSnapshot);
      return;
    }
    for (final event in _buffer) {
      onEvent(event);
    }
    _buffer.clear();
    _setState(RealtimeState.live);
  }

  void _failed(int? code) {
    _close();
    if (code == 4401) {
      _setState(RealtimeState.offline);
      onUnauthorized();
      return;
    }
    _setState(RealtimeState.reconnecting);
    final delay = reconnectDelay(_attempt++, _random.nextDouble());
    _retry = Timer(code == 4429 ? const Duration(minutes: 15) : delay, connect);
  }

  void retryNow() {
    _close();
    unawaited(connect());
  }

  void setBackground(Duration delay) {
    _background ??= Timer(delay, () {
      _suspended = true;
      unawaited(disconnect());
    });
  }

  void resume() {
    _background?.cancel();
    _background = null;
    if (_suspended) {
      _suspended = false;
      unawaited(connect());
    }
  }

  void _close() {
    _generation++;
    _opening = false;
    for (final timer in [_retry, _ping, _silence, _stable, _debounce]) {
      timer?.cancel();
    }
    unawaited(_subscription?.cancel());
    _subscription = null;
    _socket?.close();
    _socket = null;
    _epoch = null;
    _snapshot = false;
    _reloadPending = false;
    _buffer.clear();
  }

  @override
  Future<void> disconnect() async {
    _close();
    _setState(RealtimeState.offline);
  }

  @override
  void dispose() {
    _disposed = true;
    _background?.cancel();
    _close();
    super.dispose();
  }
}

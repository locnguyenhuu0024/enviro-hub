import 'dart:async';
import 'dart:convert';

import 'package:envirohub/core/api/dto.dart';
import 'package:envirohub/core/realtime/realtime_client.dart';
import 'package:flutter_test/flutter_test.dart';

import 'fixtures/api_fixtures.dart';

void main() {
  test('latest order and backoff cap with jitter', () {
    final json = jsonDecode(readingJson) as Json;
    final latest = MetricReading.fromJson(json);
    final older = MetricReading.fromJson({...json, 'sequence': 1});
    expect(isNewerReading(older, latest), isFalse);
    expect(isNewerReading(latest, older), isTrue);
    expect(reconnectDelay(0, 0), const Duration(milliseconds: 800));
    expect(reconnectDelay(0, 1), const Duration(milliseconds: 1200));
    expect(reconnectDelay(12, 1), const Duration(seconds: 30));
  });

  testWidgets('snapshot buffers events and pong gaps coalesce', (tester) async {
    final inbound = StreamController<Object?>();
    final sent = <String>[];
    final snapshot = Completer<void>();
    final delivered = <String>[];
    var reloads = 0;
    final client = StreamRealtimeClient(
      open: () async => RealtimeSocket(inbound.stream, sent.add, () {}),
      credential: String.fromCharCodes([97, 98, 99]),
      reload: () async {
        if (++reloads == 1) await snapshot.future;
      },
      onEvent: (event) => delivered.add(event.type),
      onUnauthorized: () {},
    );
    void frame(String type, String epoch, int seq, [Json data = const {}]) {
      inbound.add(
        jsonEncode({
          'v': 1,
          'type': type,
          'epoch': epoch,
          'seq': seq,
          'data': data,
        }),
      );
    }

    unawaited(client.connect());
    await tester.pump();
    expect((jsonDecode(sent.first) as Json)['type'], 'auth');
    frame('hello', 'epoch', 5, {'heartbeat_sec': 25});
    frame('measurement', 'epoch', 6);
    await tester.pump();
    expect(delivered, isEmpty);
    snapshot.complete();
    await tester.pump();
    expect(delivered, ['measurement']);
    await tester.pump(const Duration(seconds: 25));
    expect(sent.last, '{"type":"ping"}');
    frame('pong', 'epoch', 6);
    await tester.pump();
    expect(reloads, 1);
    frame('pong', 'epoch', 8);
    frame('measurement', 'next', 2);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    expect(reloads, 2);
    client.setBackground(const Duration(seconds: 30));
    await tester.pump(const Duration(seconds: 29));
    expect(client.state, RealtimeState.live);
    await tester.pump(const Duration(seconds: 1));
    expect(client.state, RealtimeState.offline);
    client.dispose();
    unawaited(inbound.close());
    await tester.pump();
  });

  testWidgets('quiet healthy connections survive and silence reconnects', (
    tester,
  ) async {
    final inbound = StreamController<Object?>();
    var attempts = 0;
    final client = StreamRealtimeClient(
      open: () async {
        attempts++;
        return RealtimeSocket(inbound.stream, (_) {}, () {});
      },
      credential: String.fromCharCode(120),
      reload: () async {},
      onEvent: (_) {},
      onUnauthorized: () {},
    );
    unawaited(client.connect());
    await tester.pump();
    void frame(String type) => inbound.add(
      jsonEncode({
        'v': 1,
        'type': type,
        'epoch': 'test',
        'seq': 0,
        'data': {'heartbeat_sec': 5},
      }),
    );
    frame('hello');
    await tester.pump();
    await tester.pump(const Duration(seconds: 9));
    frame('pong');
    await tester.pump();
    await tester.pump(const Duration(seconds: 10));
    expect(client.state, RealtimeState.live);
    await tester.pump(const Duration(milliseconds: 1));
    expect(client.state, RealtimeState.reconnecting);
    expect(attempts, 1);
    client.dispose();
    unawaited(inbound.close());
    await tester.pump();
  });
  test('raw sensor errors are gaps', () {
    final reading = MetricReading.fromJson({
      ...jsonDecode(readingJson) as Json,
      'quality': 'sensor_error',
      'value': null,
    });
    expect(rawHistoryValue(reading), isNull);
  });
}

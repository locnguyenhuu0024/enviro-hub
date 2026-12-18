import 'dart:async';
import 'dart:convert';

import 'package:envirohub/core/api/api_client.dart';
import 'package:envirohub/core/config/settings_store.dart';
import 'package:envirohub/core/realtime/realtime_client.dart';
import 'package:envirohub/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'fixtures/api_fixtures.dart';
import 'widget_test.dart' show MemoryStore, browserStore;

const _rulesPath = '/api/v1/alert-rules';
const _rulePath = '$_rulesPath/1';
const _rule = {
  'id': 1,
  'version': 1,
  'name': 'Humidity limit',
  'enabled': true,
  'node_id': 'sample-node',
  'sensor_id': null,
  'metric': 'custom_metric',
  'operator': 'gt',
  'threshold': 70,
  'duration_sec': 60,
  'recovery': {'operator': 'lt', 'threshold': 60, 'duration_sec': 60},
  'cooldown_sec': 600,
  'notify_telegram': false,
  'created_at': '2026-12-17T00:00:00Z',
  'updated_at': '2026-12-17T00:00:00Z',
  'states': [
    {
      'sensor_id': 'sample_sensor',
      'state': 'recovering',
      'since': '2026-12-17T00:00:00Z',
      'active_event_id': 2,
      'last_value': 70,
      'last_effective_at': '2026-12-17T00:00:00Z',
      'updated_at': '2026-12-17T00:00:00Z',
    },
  ],
};

class _Fixture {
  final requests = <http.Request>[];
  Map<String, Object?> rule = _rule;
  bool conflict = false;

  int _seq = 0;
  final inbound = StreamController<Object?>();
  int socketOpens = 0;
  bool _authenticated = false;

  void frame(String type, Map<String, Object?> data) => inbound.add(
    jsonEncode({
      'v': 1,
      'type': type,
      'epoch': 'fixture',
      'seq': _seq++,
      'data': data,
    }),
  );

  Future<void> openApp(WidgetTester tester) async {
    final store = browserStore(MemoryStore(), MemoryStore());
    await store.saveConnection(
      Uri.parse('https://example.test'),
      'fixture',
      false,
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          httpClientProvider.overrideWithValue(MockClient(_respond)),
          settingsStoreProvider.overrideWithValue(store),
          realtimeSocketProvider.overrideWithValue((uri) async {
            expect(uri.toString(), 'wss://example.test/api/v1/stream');
            socketOpens++;
            return RealtimeSocket(inbound.stream, (message) {
              if (jsonDecode(message)['type'] == 'auth') _authenticated = true;
            }, () {});
          }),
        ],
        child: const EnviroHubApp(locale: Locale('en')),
      ),
    );
    for (var frame = 0; frame < 30 && !_authenticated; frame++) {
      await tester.pump(const Duration(milliseconds: 16));
    }
    expect(socketOpens, 1, reason: 'The dashboard must open the fake socket.');
    expect(
      _authenticated,
      isTrue,
      reason: 'The fake socket must receive auth.',
    );
    frame('hello', {'heartbeat_sec': 25});

    final connected = find.text('Live updates connected');
    for (var frame = 0; frame < 30 && connected.evaluate().isEmpty; frame++) {
      await tester.pump(const Duration(milliseconds: 16));
    }
    expect(connected, findsOneWidget);
    await pumpTransition(tester);
  }

  Future<void> closeApp(WidgetTester tester) async {
    await tester.pumpWidget(const SizedBox.shrink());
    unawaited(inbound.close());
    await tester.pump();
  }

  Future<void> openRules(WidgetTester tester) async {
    await openApp(tester);
    await tap(tester, 'Alerts');
    await tap(tester, 'Rules');
  }

  Future<http.Response> _respond(http.Request request) async {
    requests.add(request);
    switch ((request.method, request.url.path)) {
      case ('GET', '/api/v1/system'):
        return http.Response(systemJson, 200);
      case ('GET', '/api/v1/metrics'):
        return http.Response(metricsJson, 200);
      case ('GET', '/api/v1/devices'):
        return http.Response('{"items":[$deviceJson],"next_cursor":null}', 200);
      case ('GET', '/api/v1/devices/sample-node/latest'):
        return http.Response(
          '{"node_id":"sample-node","items":[$readingJson]}',
          200,
        );
      case ('GET', '/api/v1/alerts'):
        final items = request.url.queryParameters['state'] == 'resolved'
            ? '[]'
            : '[{"id":2,"rule_id":1,"rule_snapshot":{"name":"Humidity limit"},'
                  '"node_id":"sample-node","sensor_id":"sample_sensor","metric":"custom_metric",'
                  '"unit":"%RH","state":"firing","triggered_at":"2026-12-17T00:00:00Z",'
                  '"trigger_value":75,"trigger_effective_at":"2026-12-17T00:00:00Z",'
                  '"resolved_at":null,"resolution":null,"resolve_value":null,'
                  '"data_stale_since":null,"acknowledged_at":null,"revision":1}]';
        return http.Response('{"items":$items,"next_cursor":null}', 200);
      case ('GET', _rulesPath):
        return http.Response(
          jsonEncode({
            'items': [rule],
          }),
          200,
        );
      case ('GET', _rulePath):
        return http.Response(jsonEncode(rule), 200);
      case ('PUT', _rulePath):
        if (!conflict) return http.Response(jsonEncode(rule), 200);
        rule = {..._rule, 'version': 2, 'name': 'Updated elsewhere'};
        return http.Response(
          '{"status":409,"title":"Conflict","detail":"Version conflict."}',
          409,
          headers: {'content-type': 'application/problem+json'},
        );
      case ('DELETE', _rulePath):
        return http.Response('', 204);
      default:
        return http.Response('', 404);
    }
  }

  Iterable<http.Request> writes(String method) =>
      requests.where((request) => request.method == method);
}

const _event = {
  'id': 2,
  'rule_id': 1,
  'rule_snapshot': {'name': 'Humidity limit'},
  'node_id': 'sample-node',
  'sensor_id': 'sample_sensor',
  'metric': 'custom_metric',
  'unit': '%RH',
  'state': 'firing',
  'triggered_at': '2026-12-17T00:00:00Z',
  'trigger_value': 75,
  'trigger_effective_at': '2026-12-17T00:00:00Z',
  'resolved_at': null,
  'resolution': null,
  'resolve_value': null,
  'data_stale_since': null,
  'acknowledged_at': null,
  'revision': 1,
};

class _LiveFixture extends _Fixture {
  bool alertAcknowledged = false;
  String deliveryStatus = 'pending';
  int telegramStatus = 202;
  Map<String, Object?> get event => {
    ..._event,
    if (alertAcknowledged) 'acknowledged_at': '2026-12-17T00:01:00Z',
    if (alertAcknowledged) 'revision': 2,
  };

  @override
  Future<http.Response> _respond(http.Request request) async {
    final path = request.url.path;
    if (!path.startsWith('/api/v1/alerts') &&
        path != '/api/v1/notifications/telegram/test') {
      return super._respond(request);
    }
    requests.add(request);
    switch ((request.method, path)) {
      case ('GET', '/api/v1/alerts'):
        return http.Response(
          jsonEncode({
            'items': [
              if (request.url.queryParameters['state'] != 'resolved') event,
            ],
            'next_cursor': null,
          }),
          200,
        );
      case ('GET', '/api/v1/alerts/2'):
        return http.Response(
          jsonEncode({
            ...event,
            'deliveries': [
              {
                'channel': 'telegram',
                'kind': 'fired',
                'status': deliveryStatus,
                'attempts': deliveryStatus == 'sent' ? 1 : 0,
                'last_error': null,
                'created_at': '2026-12-17T00:00:00Z',
                'next_attempt_at': null,
                'sent_at': deliveryStatus == 'sent'
                    ? '2026-12-17T00:00:01Z'
                    : null,
              },
            ],
          }),
          200,
        );
      case ('POST', '/api/v1/alerts/2/ack'):
        alertAcknowledged = true;
        return http.Response(jsonEncode(event), 200);
      case ('POST', '/api/v1/notifications/telegram/test'):
        return http.Response('', telegramStatus);
      default:
        return http.Response('', 404);
    }
  }
}

Future<void> pumpTransition(WidgetTester tester) async {
  await tester.pump();
  for (var frame = 0; frame < 4; frame++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

Future<void> tap(WidgetTester tester, String label) async {
  final target = find.text(label);
  expect(target, findsOneWidget, reason: 'Expected the $label control.');
  await tester.ensureVisible(target);
  await tester.tap(target);
  await pumpTransition(tester);
}

void main() {
  testWidgets('RED-010 rejects gt recovery above its trigger threshold', (
    tester,
  ) async {
    final fixture = _Fixture();
    await fixture.openRules(tester);
    await tap(tester, 'Humidity limit');
    final recovery = find.widgetWithText(TextFormField, 'Recovery threshold');
    await tester.ensureVisible(recovery);
    await tester.enterText(recovery, '71');
    await tap(tester, 'Save');
    expect(
      find.text(
        'Recovery threshold must be at or below the trigger threshold.',
      ),
      findsOneWidget,
    );
    expect(fixture.writes('PUT'), isEmpty);
    await fixture.closeApp(tester);
  });

  testWidgets('RED-010 reports a 409 and reloads the rule version', (
    tester,
  ) async {
    final fixture = _Fixture()..conflict = true;
    await fixture.openRules(tester);
    await tap(tester, 'Humidity limit');
    final before = fixture.requests.length;
    await tap(tester, 'Save');
    expect(fixture.writes('PUT'), hasLength(1));
    expect(
      find.text('This rule changed. The latest version was loaded.'),
      findsOneWidget,
    );
    expect(find.text('Updated elsewhere'), findsOneWidget);
    expect(
      fixture.requests
          .skip(before)
          .map((request) => (request.method, request.url.path)),
      containsAllInOrder([('PUT', _rulePath), ('GET', _rulePath)]),
    );
    fixture.conflict = false;
    await tap(tester, 'Save');
    expect(jsonDecode(fixture.writes('PUT').last.body)['version'], 2);
    await fixture.closeApp(tester);
  });

  testWidgets('RED-010 confirms deletion when the rule has an open alert', (
    tester,
  ) async {
    final fixture = _Fixture();
    await fixture.openRules(tester);
    await tap(tester, 'Humidity limit');
    await tap(tester, 'Delete rule');
    expect(
      find.text('Deleting this rule will resolve its open alerts.'),
      findsOneWidget,
    );
    expect(fixture.writes('DELETE'), isEmpty);
    await tap(tester, 'Cancel');
    expect(fixture.writes('DELETE'), isEmpty);
    await tap(tester, 'Delete rule');
    await tap(tester, 'Delete');
    expect(fixture.writes('DELETE').single.url.path, _rulePath);
    await fixture.closeApp(tester);
  });

  testWidgets(
    'alert detail reloads deliveries from an alert frame on the shared socket',
    (tester) async {
      final fixture = _LiveFixture();
      await fixture.openApp(tester);
      await tap(tester, 'Alerts');
      await tap(tester, 'Humidity limit');
      expect(find.text('Telegram · Triggered · Pending'), findsOneWidget);
      final before = fixture.requests
          .where((r) => r.url.path == '/api/v1/alerts/2')
          .length;
      fixture.deliveryStatus = 'sent';
      fixture.frame('alert', {'transition': 'acked', 'event': fixture.event});
      await pumpTransition(tester);
      expect(find.text('Telegram · Triggered · Sent'), findsOneWidget);
      expect(
        fixture.requests.where((r) => r.url.path == '/api/v1/alerts/2'),
        hasLength(before + 1),
      );
      expect(fixture.socketOpens, 1);

      await tap(tester, 'Acknowledge');
      expect(fixture.writes('POST').single.url.path, '/api/v1/alerts/2/ack');
      expect(find.text('Acknowledge'), findsNothing);
      await fixture.closeApp(tester);
    },
  );

  testWidgets(
    'Telegram test action reports queued and not configured responses',
    (tester) async {
      final fixture = _LiveFixture();
      await fixture.openApp(tester);
      await tap(tester, 'Settings');
      final sendTest = find.text('Send test message');
      await tester.ensureVisible(sendTest);
      expect(find.text('Telegram is not configured.'), findsOneWidget);
      await tap(tester, 'Send test message');
      expect(find.text('Test message queued.'), findsOneWidget);

      fixture.telegramStatus = 409;
      await tap(tester, 'Send test message');
      expect(find.text('Telegram is not configured.'), findsOneWidget);
      expect(
        find.text('Set up Telegram on the server to send a test message.'),
        findsOneWidget,
      );
      expect(fixture.writes('POST'), hasLength(2));
      await fixture.closeApp(tester);
    },
  );
}

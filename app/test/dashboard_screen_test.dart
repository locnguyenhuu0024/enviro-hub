import 'dart:async';
import 'dart:convert';

import 'package:envirohub/core/api/api_client.dart';
import 'package:envirohub/core/api/dto.dart';
import 'package:envirohub/core/config/settings_store.dart';
import 'package:envirohub/core/metrics/metric_widgets.dart';
import 'package:envirohub/core/realtime/realtime_client.dart';
import 'package:envirohub/features/dashboard/history_data.dart';
import 'package:envirohub/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'fixtures/api_fixtures.dart';
import 'widget_test.dart' show MemoryStore, browserStore;

void main() {
  testWidgets(
    'dashboard receives live readings and keeps cards after resync error',
    (tester) async {
      final store = browserStore(MemoryStore(), MemoryStore());
      await store.saveConnection(
        Uri.parse('https://example.test'),
        String.fromCharCode(120),
        false,
      );
      final inbound = StreamController<Object?>();
      var failSnapshot = false;
      final client = MockClient(
        (request) async => switch (request.url.path) {
          '/api/v1/system' => http.Response(systemJson, 200),
          '/api/v1/metrics' when failSnapshot => http.Response('', 503),
          '/api/v1/metrics' => http.Response(metricsJson, 200),
          '/api/v1/devices' => http.Response(
            '{"items":[$deviceJson],"next_cursor":null}',
            200,
          ),
          '/api/v1/devices/sample-node/latest' => http.Response(
            '{"node_id":"sample-node","items":[$readingJson]}',
            200,
          ),
          _ => http.Response('', 404),
        },
      );
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            httpClientProvider.overrideWithValue(client),
            settingsStoreProvider.overrideWithValue(store),
            realtimeSocketProvider.overrideWithValue((uri) async {
              expect(uri.toString(), 'wss://example.test/api/v1/stream');
              return RealtimeSocket(inbound.stream, (_) {}, () {});
            }),
          ],
          child: const EnviroHubApp(locale: Locale('en')),
        ),
      );
      await tester.pumpAndSettle();
      void frame(String type, int seq, Json data) => inbound.add(
        jsonEncode({
          'v': 1,
          'epoch': 'test',
          'seq': seq,
          'type': type,
          'data': data,
        }),
      );
      frame('hello', 1, {'heartbeat_sec': 25});
      await tester.pumpAndSettle();
      expect(find.text('Live updates connected'), findsOneWidget);
      frame('measurement', 2, {
        ...jsonDecode(readingJson) as Json,
        'node_id': 'sample-node',
        'value': 42,
        'sequence': 3,
      });
      await tester.pumpAndSettle();
      expect(
        tester
            .widget<MetricValueTile>(find.byType(MetricValueTile))
            .reading
            .value,
        42,
      );

      failSnapshot = true;
      frame('pong', 4, {});
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle();
      expect(find.text('Showing previous data'), findsOneWidget);
      expect(find.text('Request failed (503).'), findsOneWidget);
      expect(
        tester
            .widget<MetricValueTile>(find.byType(MetricValueTile))
            .reading
            .value,
        42,
      );
      await tester.pumpWidget(const SizedBox.shrink());
      unawaited(inbound.close());
      await tester.pump();
    },
  );

  test(
    'raw history follows five pages and preserves sensor errors as gaps',
    () async {
      final end = DateTime.utc(2026, 12, 17, 1);
      final metric = MetricReading.fromJson(jsonDecode(readingJson) as Json);
      var pages = 0;
      final client = HttpApiClient(
        Uri.parse('https://example.test'),
        String.fromCharCode(120),
        MockClient((request) async {
          expect(request.url.path, '/api/v1/devices/sample-node/history');
          expect(
            request.url.queryParameters['cursor'],
            pages == 0 ? null : '$pages',
          );
          pages++;
          return http.Response(
            jsonEncode({
              'node_id': 'sample-node',
              'sensor_id': metric.sensorId,
              'metric': metric.metric,
              'from': end.subtract(const Duration(hours: 1)).toIso8601String(),
              'to': end.toIso8601String(),
              'next_cursor': '$pages',
              'items': [
                {
                  ...jsonDecode(readingJson) as Json,
                  'effective_at': end
                      .subtract(Duration(minutes: 6 - pages))
                      .toIso8601String(),
                  'sequence': pages,
                  'quality': 'sensor_error',
                  'value': null,
                },
              ],
            }),
            200,
          );
        }),
      );
      final result = await HistoryData.load(
        client,
        'sample-node',
        metric,
        HistoryRange.hour,
        end,
      );
      expect(pages, 5);
      expect(result.partial, isTrue);
      expect(result.points.map((point) => point.value), everyElement(isNull));
    },
  );
}

import 'dart:convert';

import 'package:envirohub/core/api/api_client.dart';
import 'package:envirohub/core/api/dto.dart';
import 'package:envirohub/core/metrics/metric_format.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'fixtures/api_fixtures.dart';

void main() {
  test('Phase 1 and T06 requests decode typed response fixtures', () async {
    final client = HttpApiClient(
      Uri.parse('https://example.test'),
      'fixture',
      MockClient((request) async {
        if (['/healthz', '/readyz'].contains(request.url.path)) {
          expect(request.headers['authorization'], isNull);
        } else {
          expect(request.headers['authorization'], 'Bearer fixture');
        }
        final body = switch (request.url.path) {
          '/healthz' => healthJson,
          '/readyz' =>
            '{"status":"ready","checks":{"database":true,"mqtt":true}}',
          '/api/v1/system' => systemJson,
          '/api/v1/metrics' => metricsJson,
          '/api/v1/devices' => '{"items":[$deviceJson],"next_cursor":"next"}',
          '/api/v1/devices/sample-node' =>
            '{${deviceJson.substring(1, deviceJson.length - 1)},"capabilities":[],"sample_interval_sec":60,"created_at":"2026-12-17T00:00:00Z","sensors":[{"sensor_id":"sample-sensor","driver":"fixture"}]}',
          '/api/v1/devices/sample-node/latest' =>
            '{"node_id":"sample-node","items":[$readingJson]}',
          '/api/v1/devices/sample-node/history' =>
            '{"node_id":"sample-node","metric":"custom_metric","sensor_id":"sample-sensor","from":"2026-12-16T00:00:00Z","to":"2026-12-17T00:00:00Z","items":[{${readingJson.substring(1, readingJson.length - 1)},"effective_at":"2026-12-16T23:00:00Z"}],"next_cursor":null}',
          _ => throw StateError('Unexpected fixture request'),
        };
        if (request.url.path.endsWith('/history')) {
          expect(request.url.queryParameters, {
            'metric': 'custom_metric',
            'sensor_id': 'sample-sensor',
          });
        }
        return http.Response(body, 200);
      }),
    );
    expect((await client.health()).status, 'ok');
    expect((await client.ready()).mqtt, isTrue);
    expect((await client.system()).telegramConfigured, isFalse);
    expect((await client.metrics()).single.displayName, 'Custom sensor');
    final devices = await client.devices();
    expect(devices.nextCursor, 'next');
    expect(devices.items.single.liveness.state, DeviceState.online);
    expect(
      (await client.device('sample-node')).sensors.single.id,
      'sample-sensor',
    );
    expect((await client.latest('sample-node')).items.single.value, 32.5);
    final history = await client.history(
      'sample-node',
      'custom_metric',
      sensorId: 'sample-sensor',
    );
    expect(history.items.single.effectiveAt, DateTime.utc(2026, 12, 16, 23));
    expect(history.items.single.metric, 'custom_metric');
  });

  test('problem+json maps field errors and invokes the 401 handler', () async {
    var unauthorized = 0;
    final client = HttpApiClient(
      Uri.parse('https://example.test'),
      'fixture',
      MockClient(
        (request) async => request.url.path.endsWith('/system')
            ? http.Response(
                unauthorizedJson,
                401,
                headers: {
                  'content-type': 'application/problem+json; charset=utf-8',
                },
              )
            : http.Response(
                '{"type":"about:blank","title":"Invalid","status":400,"detail":"Invalid filter.","errors":[{"field":"limit","message":"Too high"}]}',
                400,
                headers: {'content-type': 'application/problem+json'},
              ),
      ),
      onUnauthorized: () => unauthorized++,
    );
    await expectLater(
      client.system(),
      throwsA(
        isA<AuthError>().having(
          (error) => error.detail,
          'detail',
          'Credentials rejected.',
        ),
      ),
    );
    expect(unauthorized, 1);
    await expectLater(
      client.devices(limit: 400),
      throwsA(
        isA<ApiProblem>().having(
          (error) => error.fields['limit'],
          'limit',
          'Too high',
        ),
      ),
    );
    expect(unauthorized, 1);
  });

  test(
    'RED-008 formatter and chart values distinguish real zero from errors',
    () {
      final payload = jsonDecode(readingJson) as Map<String, dynamic>;
      final error = MetricReading.fromJson({
        ...payload,
        'quality': 'sensor_error',
        'value': 0,
      });
      final missing = MetricReading.fromJson({
        ...payload,
        'quality': 'good',
        'value': null,
      });
      final zero = MetricReading.fromJson({
        ...payload,
        'quality': 'good',
        'value': 0,
      });
      final formatter = MetricFormatter('en');
      expect(formatter.format(error, 'Cel'), isNull);
      expect(formatter.format(missing, 'Cel'), isNull);
      expect(formatter.format(zero, 'Cel'), '0 °C');
      expect(formatter.format(zero, 'lx'), '0 lux');
      expect(formatter.format(zero, 'raw'), '0 raw');
      expect(formatter.chartValue(error), isNull);
      expect(formatter.chartValue(missing), isNull);
      expect(formatter.chartValue(zero), 0);
    },
  );
}

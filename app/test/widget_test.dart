import 'dart:convert';

import 'package:envirohub/core/api/api_client.dart';
import 'package:envirohub/core/api/dto.dart';
import 'package:envirohub/core/config/settings_store.dart';
import 'package:envirohub/core/metrics/metric_widgets.dart';
import 'package:envirohub/core/ui/async_state_view.dart';
import 'package:envirohub/l10n/app_strings.dart';
import 'package:envirohub/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'fixtures/api_fixtures.dart';

Map<String, dynamic> json(String value) =>
    jsonDecode(value) as Map<String, dynamic>;

class MemoryStore implements KeyValueStore {
  final data = <String, String>{};

  @override
  Future<String?> read(String key) async => data[key];

  @override
  Future<void> write(String key, String? value) async {
    if (value == null) {
      data.remove(key);
    } else {
      data[key] = value;
    }
  }
}

SettingsStore browserStore(MemoryStore durable, MemoryStore session) =>
    SettingsStore.web(durable, session, Uri.parse('https://example.test'));

Widget application(
  SettingsStore store,
  http.Client client, {
  String lang = 'en',
}) {
  return ProviderScope(
    overrides: [
      settingsStoreProvider.overrideWithValue(store),
      httpClientProvider.overrideWithValue(client),
    ],
    child: EnviroHubApp(locale: Locale(lang)),
  );
}

void main() {
  testWidgets('RED-008 401 opens Settings with a message', (tester) async {
    final store = browserStore(MemoryStore(), MemoryStore());
    await store.saveConnection(
      Uri.parse('https://example.test'),
      'fixture',
      false,
    );
    final calls = <String>[];
    await tester.pumpWidget(
      application(
        store,
        MockClient((request) async {
          calls.add(request.url.path);
          return http.Response(
            unauthorizedJson,
            401,
            headers: {'content-type': 'application/problem+json'},
          );
        }),
      ),
    );
    await tester.pumpAndSettle();
    expect(calls, ['/api/v1/system']);
    expect(find.text('The API token was rejected.'), findsOneWidget);
    expect(find.text('Server URL'), findsOneWidget);
  });

  testWidgets(
    'RED-008 Settings warns for public HTTP and remembers on opt-in',
    (tester) async {
      final store = browserStore(MemoryStore(), MemoryStore());
      await tester.pumpWidget(
        application(
          store,
          MockClient((_) async {
            throw StateError('No probe expected');
          }),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('https://example.test'), findsOneWidget);
      await tester.enterText(
        find.byType(TextFormField).first,
        'http://8.8.8.8',
      );
      await tester.pumpAndSettle();
      expect(find.text('Use HTTPS for public servers.'), findsOneWidget);
      await tester.enterText(
        find.byType(TextFormField).first,
        'http://192.168.1.2',
      );
      await tester.pumpAndSettle();
      expect(find.text('Use HTTPS for public servers.'), findsNothing);
      await tester.tap(find.text('Remember on this device'));
      await tester.pumpAndSettle();
      expect(
        find.text('Scripts on this site can read a remembered token.'),
        findsOneWidget,
      );
    },
  );

  test('RED-008 web token persists only with opt-in', () async {
    final durable = MemoryStore();
    final session = MemoryStore();
    final url = Uri.parse('https://example.test');
    final store = browserStore(durable, session);
    expect((await store.load()).baseUrl, url);
    await store.saveConnection(url, 'fixture', true);
    expect(
      (await browserStore(durable, MemoryStore()).load()).token,
      'fixture',
    );
    await store.saveConnection(url, 'session-fixture', false);
    expect((await browserStore(durable, MemoryStore()).load()).token, '');
    expect(
      (await browserStore(durable, session).load()).token,
      'session-fixture',
    );
    expect(durable.data.values, isNot(contains('session-fixture')));
  });

  testWidgets('Settings probes health before system and renders Vietnamese', (
    tester,
  ) async {
    final store = browserStore(MemoryStore(), MemoryStore());
    final calls = <String>[];
    var rejectProbe = false;
    await tester.pumpWidget(
      application(
        store,
        MockClient((request) async {
          calls.add(request.url.path);
          if (request.url.path == '/healthz') {
            expect(request.headers['authorization'], isNull);
            return http.Response(healthJson, 200);
          }
          expect(request.headers['authorization'], 'Bearer fixture');
          if (rejectProbe) {
            return http.Response(
              '{"type":"about:blank","title":"Unavailable","detail":"Server busy","status":503}',
              503,
              headers: {'content-type': 'application/problem+json'},
            );
          }
          return http.Response(systemJson, 200);
        }),
        lang: 'vi',
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('URL máy chủ'), findsOneWidget);
    await tester.enterText(find.byType(TextFormField).last, 'fixture');
    await tester.tap(find.text('Kiểm tra kết nối'));
    await tester.pumpAndSettle();
    expect(calls, ['/healthz', '/api/v1/system']);
    expect(find.text('Kết nối thành công'), findsOneWidget);
    expect((await store.load()).token, '');
    final semantics = tester.ensureSemantics();
    await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
    await expectLater(tester, meetsGuideline(iOSTapTargetGuideline));
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
    semantics.dispose();

    rejectProbe = true;
    await tester.tap(find.text('Kiểm tra kết nối'));
    await tester.pumpAndSettle();
    expect(find.text('Phiên bản máy chủ test-version'), findsOneWidget);
    expect(find.text('Đang hiển thị dữ liệu trước đó'), findsOneWidget);
    expect(find.text('Server busy'), findsOneWidget);
    rejectProbe = false;
    await tester.ensureVisible(find.text('Thử lại'));
    await tester.tap(find.text('Thử lại'));
    await tester.pumpAndSettle();
    expect(find.text('Server busy'), findsNothing);
    expect(find.text('Kết nối thành công'), findsOneWidget);
  });

  testWidgets('Settings layout stays usable at 360px and 2x text', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(360, 720);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    await tester.pumpWidget(
      application(
        browserStore(MemoryStore(), MemoryStore()),
        MockClient((_) async => http.Response(systemJson, 200)),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Server URL'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  for (final brightness in Brightness.values) {
    testWidgets(
      'RED-008 quality, liveness and narrow 2x tiles ${brightness.name}',
      (tester) async {
        tester.view.physicalSize = const Size(360, 1800);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        tester.platformDispatcher.textScaleFactorTestValue = 2;
        addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
        final reading = json(readingJson);
        final registry = MetricRegistry(
          (json(metricsJson)['items'] as List).cast<Map<String, dynamic>>().map(
            MetricType.fromJson,
          ),
        );
        final now = DateTime.utc(2026, 12, 17);
        var elapsed = Duration.zero;
        final liveness = Liveness.fromJson(json(livenessJson));
        final semantics = tester.ensureSemantics();
        await tester.pumpWidget(
          MaterialApp(
            theme: ThemeData(brightness: brightness),
            localizationsDelegates: AppStrings.delegates,
            supportedLocales: AppStrings.locales,
            home: Scaffold(
              body: ListView(
                children: [
                  LivenessBadge(
                    liveness: liveness,
                    now: () => now.add(elapsed),
                  ),
                  for (final (quality, value) in [
                    ('good', 32.5),
                    ('uncertain', 32.5),
                    ('out_of_range', 32.5),
                    ('sensor_error', 17),
                    ('good', null),
                  ])
                    MetricValueTile(
                      reading: MetricReading.fromJson({
                        ...reading,
                        'quality': quality,
                        'value': value,
                        'measured_at': quality == 'out_of_range'
                            ? null
                            : '2026-12-16T23:00:00Z',
                      }),
                      registry: registry,
                      state: quality == 'out_of_range'
                          ? DeviceState.stale
                          : DeviceState.online,
                      now: now,
                    ),
                ],
              ),
            ),
          ),
        );
        await tester.pumpAndSettle();
        expect(find.text('Online'), findsOneWidget);
        expect(find.text('32.5 % RH'), findsNWidgets(2));
        expect(find.text('~32.5 % RH'), findsOneWidget);
        expect(find.text('Sensor error'), findsNWidgets(2));
        expect(find.text('0'), findsNothing);
        expect(find.text('17 % RH'), findsNothing);
        expect(find.text('Out of range'), findsOneWidget);
        expect(find.text('Unsynced clock'), findsOneWidget);
        expect(find.text('0 s ago'), findsNWidgets(5));
        expect(find.text('Last known'), findsOneWidget);
        expect(
          find.bySemanticsLabel(RegExp('Custom sensor.*Sensor error')),
          findsNWidgets(2),
        );
        elapsed = const Duration(seconds: 180);
        await tester.pump(const Duration(seconds: 10));
        expect(find.text('Stale'), findsOneWidget);
        elapsed = const Duration(seconds: 600);
        await tester.pump(const Duration(seconds: 10));
        expect(find.text('Offline'), findsOneWidget);
        expect(tester.takeException(), isNull);
        semantics.dispose();
      },
    );
  }

  testWidgets(
    'Metric groups isolate device health and retain registry labels',
    (tester) async {
      final reading = json(readingJson);
      await tester.pumpWidget(
        MaterialApp(
          localizationsDelegates: AppStrings.delegates,
          supportedLocales: AppStrings.locales,
          home: Scaffold(
            body: SingleChildScrollView(
              child: MetricGroups(
                registry: MetricRegistry([
                  MetricType.fromJson({
                    'key': 'custom_metric',
                    'display_name': 'Custom sensor',
                    'unit': 'Cel',
                    'data_type': 'numeric',
                  }),
                  MetricType.fromJson({
                    'key': 'rssi',
                    'display_name': 'Signal',
                    'unit': 'dBm',
                    'data_type': 'numeric',
                  }),
                  MetricType.fromJson({
                    'key': 'uptime',
                    'display_name': 'Uptime',
                    'unit': 's',
                    'data_type': 'numeric',
                  }),
                  MetricType.fromJson({
                    'key': 'free_heap',
                    'display_name': 'Free heap',
                    'unit': 'bytes',
                    'data_type': 'numeric',
                  }),
                ]),
                readings: [
                  MetricReading.fromJson(reading),
                  for (final (key, value, unit) in [
                    ('rssi', -60, 'dBm'),
                    ('uptime', 120, 's'),
                    ('free_heap', 1024, 'bytes'),
                  ])
                    MetricReading.fromJson({
                      ...reading,
                      'sensor_id': '_node',
                      'metric': key,
                      'quality': 'good',
                      'value': value,
                      'unit': unit,
                    }),
                ],
                state: DeviceState.online,
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      for (final label in [
        'Custom sensor',
        '32.5 °C',
        'Device health',
        '-60 dBm',
        'Uptime',
        'Free heap',
      ]) {
        expect(find.text(label), findsOneWidget);
      }
      expect(find.byType(SignalBars), findsOneWidget);
    },
  );

  testWidgets(
    'Async views retain previous data with problem detail and retry',
    (tester) async {
      final problem = ApiProblem(
        status: 503,
        title: 'Unavailable',
        detail: 'Server busy',
      );
      var retried = false;
      await tester.pumpWidget(
        MaterialApp(
          localizationsDelegates: AppStrings.delegates,
          supportedLocales: AppStrings.locales,
          home: Scaffold(
            body: AsyncStateView(
              loading: false,
              error: problem,
              onRetry: () => retried = true,
              data: const Text('Previous value'),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Previous value'), findsOneWidget);
      expect(find.text('Showing previous data'), findsOneWidget);
      expect(find.text('Server busy'), findsOneWidget);
      await tester.tap(find.text('Retry'));
      expect(retried, isTrue);
    },
  );
}

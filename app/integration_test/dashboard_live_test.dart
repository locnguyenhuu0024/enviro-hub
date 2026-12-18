import 'dart:io';

import 'package:envirohub/core/config/settings_store.dart';
import 'package:envirohub/core/metrics/metric_widgets.dart';
import 'package:envirohub/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';

class _MemoryStore implements KeyValueStore {
  final _values = <String, String>{};

  @override
  Future<String?> read(String key) async => _values[key];

  @override
  Future<void> write(String key, String? value) async {
    if (value == null) {
      _values.remove(key);
    } else {
      _values[key] = value;
    }
  }
}

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('simulator cards advance after the live snapshot', (
    tester,
  ) async {
    final credential = Platform.environment['ENVIROHUB_TEST_API_TOKEN'];
    if (credential == null || credential.isEmpty) {
      fail('Start this test with integration_test/run_local.sh.');
    }
    final settings = SettingsStore.native(_MemoryStore());
    await settings.saveConnection(
      Uri.parse('http://127.0.0.1:8080'),
      credential,
      false,
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [settingsStoreProvider.overrideWithValue(settings)],
        child: const EnviroHubApp(locale: Locale('en')),
      ),
    );

    Map<(String, String), (int?, int?)> readings() => {
      for (final tile in tester.widgetList<MetricValueTile>(
        find.descendant(
          of: find.byKey(const ValueKey('sim-001')),
          matching: find.byType(MetricValueTile),
        ),
      ))
        (tile.reading.sensorId, tile.reading.metric): (
          tile.reading.bootCounter,
          tile.reading.sequence,
        ),
    };

    final deadline = DateTime.now().add(const Duration(seconds: 45));
    final connected = find.text('Live updates connected');
    final simulated = find.byKey(const ValueKey('sim-001'));
    while ((connected.evaluate().isEmpty ||
            simulated.evaluate().isEmpty ||
            readings().isEmpty) &&
        DateTime.now().isBefore(deadline)) {
      await tester.pump(const Duration(milliseconds: 200));
    }
    expect(connected, findsOneWidget);
    expect(simulated, findsWidgets);
    final baseline = readings();
    expect(baseline, isNotEmpty);
    bool advanced() => readings().entries.any(
      (entry) =>
          baseline.containsKey(entry.key) && entry.value != baseline[entry.key],
    );
    while (!advanced() && DateTime.now().isBefore(deadline)) {
      await tester.pump(const Duration(milliseconds: 200));
    }
    expect(
      advanced(),
      isTrue,
      reason: 'At least one displayed reading should advance while live.',
    );
    await tester.pumpWidget(const SizedBox.shrink());
  });
}

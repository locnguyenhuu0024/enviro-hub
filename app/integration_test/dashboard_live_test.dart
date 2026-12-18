import 'dart:io';

import 'package:envirohub/core/api/api_client.dart';
import 'package:envirohub/core/config/settings_store.dart';
import 'package:envirohub/core/metrics/metric_widgets.dart';
import 'package:envirohub/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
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

  testWidgets('creates, edits, lists and deletes a rule on the local stack', (
    tester,
  ) async {
    final credential = Platform.environment['ENVIROHUB_TEST_API_TOKEN'];
    if (credential == null || credential.isEmpty) {
      fail('Start this test with integration_test/run_local.sh.');
    }
    final base = Uri.parse('http://127.0.0.1:8080');
    final settings = SettingsStore.native(_MemoryStore());
    await settings.saveConnection(base, credential, false);
    final httpClient = http.Client();
    final api = HttpApiClient(base, credential, httpClient);
    final suffix = DateTime.now().microsecondsSinceEpoch;
    final created = 'CRUD rule $suffix';
    final edited = 'Edited CRUD rule $suffix';
    final ownedNames = {created, edited};
    int? ruleId;
    addTearDown(() async {
      try {
        final rules = await api.alertRules();
        for (final rule in rules.where(
          (rule) => rule.id == ruleId || ownedNames.contains(rule.name),
        )) {
          await api.deleteAlertRule(rule.id);
        }
      } finally {
        httpClient.close();
      }
    });
    final device = await api.device('sim-001');
    final metric = (await api.metrics()).singleWhere(
      (metric) => metric.key == 'humidity',
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [settingsStoreProvider.overrideWithValue(settings)],
        child: const EnviroHubApp(locale: Locale('en')),
      ),
    );

    Future<void> waitFor(Finder finder) async {
      final deadline = DateTime.now().add(const Duration(seconds: 20));
      while (finder.evaluate().length != 1 &&
          DateTime.now().isBefore(deadline)) {
        await tester.pump(const Duration(milliseconds: 100));
      }
      expect(finder, findsOneWidget);
    }

    Future<void> tap(Finder finder) async {
      await waitFor(finder);
      await tester.ensureVisible(finder);
      await tester.pump(const Duration(milliseconds: 100));
      final target = finder.hitTestable();
      await waitFor(target);
      await tester.tap(target);
      await tester.pump(const Duration(milliseconds: 400));
    }

    Future<void> enter(String label, String value) async {
      final field = find.widgetWithText(TextFormField, label);
      await waitFor(field);
      await tester.ensureVisible(field);
      await tester.pump(const Duration(milliseconds: 100));
      await tester.enterText(field, value);
      FocusManager.instance.primaryFocus?.unfocus();
      await tester.pump(const Duration(milliseconds: 100));
    }

    Future<void> choose(String label, String value) async {
      await tap(find.widgetWithText(DropdownButtonFormField<String>, label));
      await tap(find.text(value).last);
    }

    await tap(find.text('Alerts'));
    await tap(find.text('Rules'));
    await tap(find.text('New rule'));
    await enter('Rule name', created);
    await choose('Device', device.name ?? device.id);
    await choose('Metric', metric.displayName);
    await enter('Trigger threshold', '10000');
    await enter('Recovery threshold', '9999');
    await enter('Trigger duration (minutes)', '1');
    final notifySwitch = find.descendant(
      of: find.widgetWithText(SwitchListTile, 'Notify via Telegram'),
      matching: find.byType(Switch),
    );
    await tap(notifySwitch);
    expect(tester.widget<Switch>(notifySwitch).value, isFalse);
    await tap(find.text('Save'));
    final createdRow = find.widgetWithText(ListTile, created);
    await waitFor(createdRow);
    final saved = (await api.alertRules()).singleWhere(
      (rule) => rule.name == created,
    );
    ruleId = saved.id;
    expect(saved.input['notify_telegram'], isFalse);
    expect(saved.input['duration_sec'], 60);

    await tap(createdRow);
    await enter('Rule name', edited);
    await tap(find.text('Save'));
    final editedRow = find.widgetWithText(ListTile, edited);
    await waitFor(editedRow);
    expect(createdRow, findsNothing);
    expect((await api.alertRule(saved.id)).name, edited);

    await tap(editedRow);
    await tap(find.text('Delete rule'));
    await waitFor(find.widgetWithText(FilledButton, 'New rule').hitTestable());
    expect(
      (await api.alertRules()).where((rule) => rule.id == saved.id),
      isEmpty,
    );
    await tester.pumpWidget(const SizedBox.shrink());
  });
}

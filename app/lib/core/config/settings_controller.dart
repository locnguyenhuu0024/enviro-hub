import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'settings_store.dart';

final settingsControllerProvider = Provider<SettingsController>((ref) {
  final controller = SettingsController(ref.watch(settingsStoreProvider));
  ref.onDispose(controller.dispose);
  controller.load();
  return controller;
});

class SettingsController extends ChangeNotifier {
  SettingsController(this.store) : current = store.defaults;

  final SettingsStore store;
  AppSettings current;
  bool loading = true;
  bool storageFailed = false;
  bool authRejected = false;
  int connectionRevision = 0;
  bool _disposed = false;

  bool get canOpenHome => current.configured && !authRejected;

  Future<void> load() async {
    loading = true;
    storageFailed = false;
    notifyListeners();
    try {
      final settings = await store.load();
      if (_disposed) return;
      current = settings;
    } catch (_) {
      if (_disposed) return;
      storageFailed = true;
    } finally {
      if (!_disposed) {
        loading = false;
        notifyListeners();
      }
    }
  }

  Future<void> save(Uri url, String token, bool remember) async {
    await store.saveConnection(url, token, remember);
    if (_disposed) return;
    current = AppSettings(
      baseUrl: url,
      token: token,
      remember: remember,
      theme: current.theme,
    );
    connectionRevision++;
    authRejected = false;
    storageFailed = false;
    notifyListeners();
  }

  Future<void> changeTheme(ThemeMode mode) async {
    await store.saveTheme(mode);
    if (_disposed) return;
    current = AppSettings(
      baseUrl: current.baseUrl,
      token: current.token,
      remember: current.remember,
      theme: mode,
    );
    notifyListeners();
  }

  void rejectCredentials(int revision) {
    if (_disposed || revision != connectionRevision || authRejected) return;
    authRejected = true;
    notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}

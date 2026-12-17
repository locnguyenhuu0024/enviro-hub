import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart' show ThemeMode;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import 'browser_storage_stub.dart'
    if (dart.library.js_interop) 'browser_storage_web.dart';
import 'key_value_store.dart';
import 'server_url.dart';

export 'key_value_store.dart';

final settingsStoreProvider = Provider<SettingsStore>((ref) {
  if (kIsWeb) {
    final origin = Uri.base;
    return SettingsStore.web(
      browserStorage(persistent: true),
      browserStorage(persistent: false),
      Uri.parse(origin.origin),
    );
  }
  return SettingsStore.native(_SecureStore());
});

class _SecureStore implements KeyValueStore {
  static const _storage = FlutterSecureStorage(
    mOptions: MacOsOptions(usesDataProtectionKeychain: false),
  );

  @override
  Future<String?> read(String key) => _storage.read(key: key);

  @override
  Future<void> write(String key, String? value) =>
      _storage.write(key: key, value: value);
}

class AppSettings {
  const AppSettings({
    this.baseUrl,
    this.token = '',
    this.remember = false,
    this.theme = ThemeMode.system,
  });

  final Uri? baseUrl;
  final String token;
  final bool remember;
  final ThemeMode theme;

  bool get configured =>
      baseUrl != null && token.isNotEmpty && !isPublicHttp(baseUrl!);
}

class SettingsStore {
  SettingsStore.native(this._durable) : _session = null, _origin = null;
  SettingsStore.web(this._durable, this._session, Uri origin)
    : _origin = origin;

  static const _urlKey = 'envirohub.server-url';
  static const _credentialKey = 'envirohub.connection';
  static const _themeKey = 'envirohub.theme';
  final KeyValueStore _durable;
  final KeyValueStore? _session;
  final Uri? _origin;

  bool get supportsRemember => _session != null;
  AppSettings get defaults => AppSettings(baseUrl: _origin);

  Future<AppSettings> load() async {
    final savedTheme = await _durable.read(_themeKey);
    final theme = ThemeMode.values.firstWhere(
      (mode) => mode.name == savedTheme,
      orElse: () => ThemeMode.system,
    );
    final storedUrl = await _durable.read(_urlKey);
    final url =
        (storedUrl == null ? null : parseServerUrl(storedUrl)) ?? _origin;
    final sessionToken = _matchingToken(
      await _session?.read(_credentialKey),
      url,
    );
    final durableToken = sessionToken == null
        ? _matchingToken(await _durable.read(_credentialKey), url)
        : null;
    return AppSettings(
      baseUrl: url,
      token: sessionToken ?? durableToken ?? '',
      remember: supportsRemember && durableToken != null,
      theme: theme,
    );
  }

  Future<void> saveConnection(Uri url, String token, bool remember) async {
    final session = _session;
    final record = jsonEncode({'url': url.toString(), 'token': token});
    if (session == null) {
      await _durable.write(_credentialKey, record);
    } else if (remember) {
      await _durable.write(_credentialKey, record);
      await session.write(_credentialKey, null);
    } else {
      await _durable.write(_credentialKey, null);
      await session.write(_credentialKey, record);
    }
    await _durable.write(_urlKey, url.toString());
  }

  Future<void> saveTheme(ThemeMode theme) =>
      _durable.write(_themeKey, theme.name);

  String? _matchingToken(String? record, Uri? url) {
    if (record == null || url == null) return null;
    try {
      final entry = jsonDecode(record);
      if (entry is Map && entry['url'] == url.toString()) {
        final token = entry['token'];
        if (token is String && token.isNotEmpty) return token;
      }
    } on FormatException {
      // Recover from a corrupt persisted record by leaving Settings unconfigured.
    }
    return null;
  }
}

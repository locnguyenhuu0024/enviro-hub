import 'dart:js_interop';

import 'key_value_store.dart';

@JS('localStorage')
external _Storage get _localStorage;

@JS('sessionStorage')
external _Storage get _sessionStorage;

extension type _Storage(JSObject _) implements JSObject {
  external String? getItem(String key);
  external void setItem(String key, String value);
  external void removeItem(String key);
}

KeyValueStore browserStorage({required bool persistent}) =>
    _BrowserStorage(persistent);

class _BrowserStorage implements KeyValueStore {
  _BrowserStorage(this.persistent);

  final bool persistent;
  _Storage get _storage => persistent ? _localStorage : _sessionStorage;

  @override
  Future<String?> read(String key) async => _storage.getItem(key);

  @override
  Future<void> write(String key, String? value) async {
    if (value == null) {
      _storage.removeItem(key);
    } else {
      _storage.setItem(key, value);
    }
  }
}

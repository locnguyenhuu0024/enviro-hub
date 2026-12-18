import 'dart:js_interop';

@JS('document')
external _Document get _document;

extension type _Document(JSObject _) implements JSObject {
  external bool get hidden;
  external void addEventListener(String type, JSFunction callback);
  external void removeEventListener(String type, JSFunction callback);
}

void Function() watchTabVisibility(void Function(bool) onChange) {
  final callback = ((JSAny? _) => onChange(_document.hidden)).toJS;
  _document.addEventListener('visibilitychange', callback);
  onChange(_document.hidden);
  return () => _document.removeEventListener('visibilitychange', callback);
}

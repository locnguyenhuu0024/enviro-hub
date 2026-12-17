import 'key_value_store.dart';

KeyValueStore browserStorage({required bool persistent}) =>
    throw UnsupportedError('Browser storage requires a browser.');

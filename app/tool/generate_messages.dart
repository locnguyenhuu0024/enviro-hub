// Run from the app directory: dart run tool/generate_messages.dart
import 'dart:convert';
import 'dart:io';

void main() {
  const locales = ['en', 'vi'];
  Set<String>? expectedKeys;
  final output = StringBuffer(
    '// Generated from app_en.arb and app_vi.arb. Do not edit.\n'
    'const appMessages = <String, Map<String, String>>{\n',
  );

  for (final locale in locales) {
    final arb = jsonDecode(
      File('lib/l10n/app_$locale.arb').readAsStringSync(),
    ) as Map<String, dynamic>;
    final messages = arb.entries.where((entry) => !entry.key.startsWith('@'));
    final keys = messages.map((entry) => entry.key).toSet();
    if (expectedKeys != null &&
        (keys.length != expectedKeys.length ||
            !keys.containsAll(expectedKeys))) {
      throw FormatException('ARB keys do not match for $locale');
    }
    expectedKeys = keys;
    output.writeln('  "$locale": {');
    for (final entry in messages) {
      final value = jsonEncode(entry.value as String).replaceAll(r'$', r'\$');
      output.writeln('    ${jsonEncode(entry.key)}: $value,');
    }
    output.writeln('  },');
  }
  output.writeln('};');
  File('lib/l10n/app_messages.g.dart').writeAsStringSync(output.toString());
}

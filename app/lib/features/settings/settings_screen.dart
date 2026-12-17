import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/api/api_client.dart';
import '../../core/api/dto.dart';
import '../../core/config/server_url.dart';
import '../../core/config/settings_controller.dart';
import '../../core/ui/async_state_view.dart';
import '../../l10n/app_strings.dart';

class SettingsScreen extends ConsumerStatefulWidget {
  const SettingsScreen({super.key, required this.settings});

  final SettingsController settings;

  @override
  ConsumerState<SettingsScreen> createState() => _SettingsScreenState();
}

class _SettingsScreenState extends ConsumerState<SettingsScreen> {
  final _form = GlobalKey<FormState>();
  late final _url = TextEditingController(
    text: widget.settings.current.baseUrl?.toString(),
  );
  late final _token = TextEditingController(
    text: widget.settings.current.token,
  );
  late bool _remember = widget.settings.current.remember;

  bool _testing = false;
  bool _saving = false;
  bool _changingTheme = false;
  bool _storageFailed = false;
  SystemInfo? _tested;
  Object? _error;

  @override
  void dispose() {
    _url.dispose();
    _token.dispose();
    super.dispose();
  }

  void _edited() => setState(() {
    _tested = null;
    _error = null;
  });

  Future<void> _testConnection() async {
    if (!_form.currentState!.validate()) return;
    final client = HttpApiClient(
      parseServerUrl(_url.text)!,
      _token.text.trim(),
      ref.read(httpClientProvider),
    );
    setState(() {
      _testing = true;
      _error = null;
    });
    try {
      final health = await client.health();
      if (health.status != 'ok') {
        throw const FormatException('Invalid health response');
      }
      final system = await client.system();
      if (mounted) setState(() => _tested = system);
    } on Object catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _testing = false);
    }
  }

  Future<void> _saveConnection() async {
    if (!_form.currentState!.validate()) return;
    setState(() {
      _saving = true;
      _storageFailed = false;
    });
    try {
      await widget.settings.save(
        parseServerUrl(_url.text)!,
        _token.text.trim(),
        _remember,
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppStrings.of(context).text('saved'))),
      );
      context.go('/');
    } catch (_) {
      if (mounted) setState(() => _storageFailed = true);
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  Future<void> _changeTheme(ThemeMode? mode) async {
    if (mode == null) return;
    setState(() {
      _changingTheme = true;
      _storageFailed = false;
    });
    try {
      await widget.settings.changeTheme(mode);
    } catch (_) {
      if (mounted) setState(() => _storageFailed = true);
    } finally {
      if (mounted) setState(() => _changingTheme = false);
    }
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: widget.settings,
    builder: (context, _) {
      final strings = AppStrings.of(context);
      final url = parseServerUrl(_url.text);
      final insecure = url != null && isPublicHttp(url);
      final busy = _testing || _saving;
      final system = _tested;
      final problem = _error;
      final probeError = problem == null || problem is ApiProblem
          ? problem
          : ApiProblem(
              status: 0,
              title: null,
              detail: strings.text('connectionFailed'),
            );
      final appearance = DropdownButtonFormField<ThemeMode>(
        initialValue: widget.settings.current.theme,
        isExpanded: true,
        decoration: InputDecoration(labelText: strings.text('theme')),
        items: [
          for (final mode in ThemeMode.values)
            DropdownMenuItem(
              value: mode,
              child: Text(strings.text('${mode.name}Theme')),
            ),
        ],
        onChanged: _changingTheme || widget.settings.loading
            ? null
            : _changeTheme,
      );
      final fields = Form(
        key: _form,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 16,
          children: [
            TextFormField(
              controller: _url,
              enabled: !busy,
              keyboardType: TextInputType.url,
              textInputAction: TextInputAction.next,
              autocorrect: false,
              decoration: InputDecoration(labelText: strings.text('serverUrl')),
              onChanged: (_) => _edited(),
              validator: (input) => parseServerUrl(input ?? '') == null
                  ? strings.text('invalidUrl')
                  : null,
            ),
            if (insecure) _notice(context, strings.text('publicHttp')),
            TextFormField(
              controller: _token,
              enabled: !busy,
              obscureText: true,
              enableSuggestions: false,
              autocorrect: false,
              decoration: InputDecoration(labelText: strings.text('token')),
              onChanged: (_) => _edited(),
              validator: (value) {
                final input = value?.trim() ?? '';
                return input.isEmpty || input.contains(RegExp(r'\s'))
                    ? strings.text('invalidToken')
                    : null;
              },
            ),
            if (widget.settings.store.supportsRemember) ...[
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(strings.text('remember')),
                value: _remember,
                onChanged: busy
                    ? null
                    : (value) => setState(() => _remember = value),
              ),
              if (_remember) _notice(context, strings.text('rememberWarning')),
            ],
            Wrap(
              spacing: 12,
              runSpacing: 8,
              children: [
                OutlinedButton(
                  onPressed: busy || insecure ? null : _testConnection,
                  child: Text(strings.text('testConnection')),
                ),
                FilledButton(
                  onPressed: busy || insecure ? null : _saveConnection,
                  child: Text(strings.text('save')),
                ),
              ],
            ),
            if (_saving)
              LinearProgressIndicator(semanticsLabel: strings.text('loading')),
            if (_testing || probeError != null || system != null)
              AsyncStateView(
                loading: _testing,
                error: probeError,
                onRetry: busy || insecure ? null : _testConnection,
                data: system == null
                    ? null
                    : Semantics(
                        liveRegion: true,
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(strings.text('connectionOk')),
                            Text(
                              strings.text(
                                'serverVersion',
                                value: system.version,
                              ),
                            ),
                          ],
                        ),
                      ),
              ),
          ],
        ),
      );

      return LayoutBuilder(
        builder: (context, constraints) {
          final wide = MediaQuery.sizeOf(context).width >= 840;
          return ListView(
            padding: const EdgeInsets.all(24),
            children: [
              Text(
                strings.text('settings'),
                style: Theme.of(context).textTheme.headlineMedium,
              ),
              const SizedBox(height: 20),
              if (widget.settings.authRejected && _error is! AuthError) ...[
                _notice(context, strings.text('authRejected')),
                const SizedBox(height: 16),
              ],
              if (_storageFailed || widget.settings.storageFailed) ...[
                _notice(context, strings.text('storageFailed')),
                const SizedBox(height: 16),
              ],
              if (wide)
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: 32,
                  children: [
                    Expanded(flex: 2, child: fields),
                    Expanded(child: appearance),
                  ],
                )
              else ...[
                fields,
                const SizedBox(height: 24),
                appearance,
              ],
            ],
          );
        },
      );
    },
  );

  Widget _notice(BuildContext context, String message) {
    final colors = Theme.of(context).colorScheme;
    return Semantics(
      liveRegion: true,
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: colors.secondaryContainer,
          borderRadius: BorderRadius.circular(12),
        ),
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Text(
            message,
            style: TextStyle(color: colors.onSecondaryContainer),
          ),
        ),
      ),
    );
  }
}

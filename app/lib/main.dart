import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import 'core/api/api_client.dart';
import 'core/api/dto.dart';
import 'core/config/settings_controller.dart';
import 'core/ui/app_shell.dart';
import 'core/ui/app_theme.dart';
import 'core/ui/async_state_view.dart';
import 'features/settings/settings_screen.dart';
import 'l10n/app_strings.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  runApp(const ProviderScope(child: EnviroHubApp()));
}

class EnviroHubApp extends ConsumerStatefulWidget {
  const EnviroHubApp({super.key, this.locale});
  final Locale? locale;

  @override
  ConsumerState<EnviroHubApp> createState() => _EnviroHubAppState();
}

class _EnviroHubAppState extends ConsumerState<EnviroHubApp> {
  late final _settings = ref.read(settingsControllerProvider);
  late final _router = GoRouter(
    refreshListenable: _settings,
    redirect: (_, state) {
      if (_settings.loading) {
        return state.matchedLocation == '/loading' ? null : '/loading';
      }
      if (!_settings.canOpenHome) {
        return state.matchedLocation == '/settings' ? null : '/settings';
      }
      return state.matchedLocation == '/loading' ? '/' : null;
    },
    routes: [
      GoRoute(
        path: '/loading',
        builder: (context, _) => Scaffold(
          body: Center(
            child: CircularProgressIndicator(
              semanticsLabel: AppStrings.of(context).text('loading'),
            ),
          ),
        ),
      ),
      ShellRoute(
        builder: (_, state, child) => AppShell(
          settingsSelected: state.matchedLocation == '/settings',
          child: child,
        ),
        routes: [
          GoRoute(
            path: '/',
            builder: (_, _) => _Overview(settings: _settings),
          ),
          GoRoute(
            path: '/settings',
            builder: (_, _) => SettingsScreen(settings: _settings),
          ),
        ],
      ),
    ],
    errorBuilder: (context, _) => Scaffold(
      body: Center(
        child: TextButton(
          onPressed: () => context.go('/'),
          child: Text(AppStrings.of(context).text('overview')),
        ),
      ),
    ),
  );

  @override
  void dispose() {
    _router.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: _settings,
    builder: (context, _) => MaterialApp.router(
      onGenerateTitle: (context) => AppStrings.of(context).text('appName'),
      theme: appTheme(Brightness.light),
      darkTheme: appTheme(Brightness.dark),
      themeMode: _settings.current.theme,
      locale: widget.locale,
      supportedLocales: AppStrings.locales,
      localizationsDelegates: AppStrings.delegates,
      routerConfig: _router,
    ),
  );
}

class _Overview extends ConsumerStatefulWidget {
  const _Overview({required this.settings});
  final SettingsController settings;

  @override
  ConsumerState<_Overview> createState() => _OverviewState();
}

class _OverviewState extends ConsumerState<_Overview> {
  bool _loading = true;
  Object? _error;
  SystemInfo? _system;

  @override
  void initState() {
    super.initState();
    _loadSystem();
  }

  Future<void> _loadSystem() async {
    final settings = widget.settings;
    final current = settings.current;
    final revision = settings.connectionRevision;
    if (!settings.canOpenHome || current.baseUrl == null) return;
    final client = HttpApiClient(
      current.baseUrl!,
      current.token,
      ref.read(httpClientProvider),
      onUnauthorized: () => settings.rejectCredentials(revision),
    );
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final result = await client.system();
      if (mounted) setState(() => _system = result);
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final system = _system;
    return ListView(
      padding: const EdgeInsets.all(24),
      children: [
        Text(
          strings.text('overview'),
          style: Theme.of(context).textTheme.headlineMedium,
        ),
        const SizedBox(height: 20),
        AsyncStateView(
          loading: _loading,
          error: _error,
          onRetry: _loadSystem,
          data: system == null
              ? null
              : Text(strings.text('serverVersion', value: system.version)),
        ),
      ],
    );
  }
}

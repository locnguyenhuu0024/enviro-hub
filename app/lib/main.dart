import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import 'features/dashboard/dashboard_screen.dart';
import 'core/config/settings_controller.dart';
import 'core/ui/app_shell.dart';
import 'core/ui/app_theme.dart';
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
            builder: (_, _) => DashboardScreen(settings: _settings),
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

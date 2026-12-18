import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import 'core/api/api_client.dart';
import 'core/config/settings_controller.dart';
import 'core/ui/app_shell.dart';
import 'core/ui/app_theme.dart';
import 'features/alerts/alert_activity.dart';
import 'features/alerts/alert_center.dart';
import 'features/alerts/rules_screen.dart';
import 'features/dashboard/dashboard_screen.dart';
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
      StatefulShellRoute.indexedStack(
        builder: (_, _, navigation) => ListenableBuilder(
          listenable: _settings,
          builder: (context, _) {
            final activity = _activity;
            Widget shell(int count) => AppShell(
              selected: navigation.currentIndex,
              select: (index) => navigation.goBranch(
                index,
                initialLocation: index == 1 || index == navigation.currentIndex,
              ),
              firingCount: count,
              child: navigation,
            );
            return activity == null
                ? shell(0)
                : ValueListenableBuilder(
                    valueListenable: activity.firingCount,
                    builder: (_, count, _) => shell(count),
                  );
          },
        ),
        branches: [
          StatefulShellBranch(
            preload: true,
            routes: [
              GoRoute(
                path: '/',
                builder: (_, _) => _connected(
                  (activity) => DashboardScreen(
                    key: ObjectKey(activity),
                    settings: _settings,
                    alertActivity: activity,
                  ),
                ),
              ),
            ],
          ),
          StatefulShellBranch(
            routes: [
              GoRoute(
                path: '/alerts',
                builder: (_, _) => _connected(
                  (activity) =>
                      AlertCenter(key: ObjectKey(activity), activity: activity),
                ),
                routes: [
                  GoRoute(
                    path: 'rules',
                    builder: (_, _) => _connected(
                      (activity) => RulesScreen(
                        key: ObjectKey(activity),
                        activity: activity,
                      ),
                    ),
                  ),
                ],
              ),
            ],
          ),
          StatefulShellBranch(
            routes: [
              GoRoute(
                path: '/settings',
                builder: (_, _) => ListenableBuilder(
                  listenable: _settings,
                  builder: (_, _) => SettingsScreen(
                    key: ValueKey(_settings.connectionRevision),
                    settings: _settings,
                  ),
                ),
              ),
            ],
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

  AlertActivity? _activity;
  int? _activityRevision;

  @override
  void initState() {
    super.initState();
    _settings.addListener(_syncActivity);
    _syncActivity();
  }

  void _syncActivity() {
    final revision = _settings.canOpenHome
        ? _settings.connectionRevision
        : null;
    if (revision == _activityRevision) return;
    _activity?.dispose();
    _activityRevision = revision;
    _activity = revision == null
        ? null
        : AlertActivity(
            HttpApiClient(
              _settings.current.baseUrl!,
              _settings.current.token,
              ref.read(httpClientProvider),
              onUnauthorized: () => _settings.rejectCredentials(revision),
            ),
          );
  }

  Widget _connected(Widget Function(AlertActivity) child) => ListenableBuilder(
    listenable: _settings,
    builder: (_, _) {
      final activity = _activity;
      return activity == null ? const SizedBox.shrink() : child(activity);
    },
  );

  @override
  void dispose() {
    _settings.removeListener(_syncActivity);
    _router.dispose();
    _activity?.dispose();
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

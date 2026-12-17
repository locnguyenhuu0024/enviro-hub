import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../../l10n/app_strings.dart';

class AppShell extends StatelessWidget {
  const AppShell({
    super.key,
    required this.child,
    required this.settingsSelected,
  });

  final Widget child;
  final bool settingsSelected;

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final overview = strings.text('overview');
    final settings = strings.text('settings');
    final selected = settingsSelected ? 1 : 0;
    void select(int index) => context.go(index == 0 ? '/' : '/settings');

    return LayoutBuilder(
      builder: (context, constraints) {
        final useRail = constraints.maxWidth >= 600;
        Widget bottomDestination(IconData icon, String label, int index) {
          final color = selected == index
              ? Theme.of(context).colorScheme.primary
              : null;
          return Expanded(
            child: Semantics(
              selected: selected == index,
              child: TextButton(
                onPressed: () => select(index),
                style: TextButton.styleFrom(
                  minimumSize: const Size(48, 48),
                  padding: const EdgeInsets.symmetric(
                    horizontal: 6,
                    vertical: 8,
                  ),
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(icon, color: color),
                    Text(label, textAlign: TextAlign.center),
                  ],
                ),
              ),
            ),
          );
        }

        return Scaffold(
          appBar: AppBar(title: Text(strings.text('appName'))),
          bottomNavigationBar: useRail
              ? null
              : SafeArea(
                  top: false,
                  child: Row(
                    children: [
                      bottomDestination(
                        Icons.space_dashboard_outlined,
                        overview,
                        0,
                      ),
                      bottomDestination(Icons.settings_outlined, settings, 1),
                    ],
                  ),
                ),
          body: useRail
              ? Row(
                  children: [
                    NavigationRail(
                      selectedIndex: selected,
                      onDestinationSelected: select,
                      labelType: NavigationRailLabelType.all,
                      destinations: [
                        NavigationRailDestination(
                          icon: const Icon(Icons.space_dashboard_outlined),
                          label: Text(overview),
                        ),
                        NavigationRailDestination(
                          icon: const Icon(Icons.settings_outlined),
                          label: Text(settings),
                        ),
                      ],
                    ),
                    const VerticalDivider(width: 1),
                    Expanded(child: child),
                  ],
                )
              : child,
        );
      },
    );
  }
}

import 'package:flutter/material.dart';

import '../../l10n/app_strings.dart';

class AppShell extends StatelessWidget {
  const AppShell({
    super.key,
    required this.child,
    required this.selected,
    required this.select,
    this.firingCount = 0,
  });

  final Widget child;
  final int selected;
  final ValueChanged<int> select;
  final int firingCount;

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final overview = strings.text('overview');
    final settings = strings.text('settings');
    final alerts = strings.text('alerts');
    final alertIcon = Badge(
      isLabelVisible: firingCount > 0,
      label: Semantics(
        label: strings.text('firingBadge', value: '$firingCount'),
        excludeSemantics: true,
        child: Text('$firingCount'),
      ),
      child: const Icon(Icons.notifications_outlined),
    );

    return LayoutBuilder(
      builder: (context, constraints) {
        final useRail = constraints.maxWidth >= 600;
        Widget bottomDestination(Widget icon, String label, int index) {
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
                    IconTheme.merge(
                      data: IconThemeData(color: color),
                      child: icon,
                    ),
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
                        const Icon(Icons.space_dashboard_outlined),
                        overview,
                        0,
                      ),
                      bottomDestination(alertIcon, alerts, 1),
                      bottomDestination(
                        const Icon(Icons.settings_outlined),
                        settings,
                        2,
                      ),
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
                          icon: alertIcon,
                          label: Text(alerts),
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

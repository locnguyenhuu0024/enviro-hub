import 'dart:async';

import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../../core/api/dto.dart';
import '../../core/ui/async_state_view.dart';
import '../../l10n/app_strings.dart';
import 'alert_activity.dart';
import 'alert_detail_screen.dart';

class AlertCenter extends StatefulWidget {
  const AlertCenter({super.key, required this.activity});
  final AlertActivity activity;

  @override
  State<AlertCenter> createState() => _AlertCenterState();
}

class _AlertCenterState extends State<AlertCenter> {
  final _lists = {'firing': _AlertList(), 'resolved': _AlertList()};
  late final StreamSubscription<({int? id, bool resync})> _subscription;
  String _state = 'firing';

  @override
  void initState() {
    super.initState();
    _subscription = widget.activity.changes.listen((_) {
      for (final list in _lists.values) {
        list.stale = true;
      }
      unawaited(_load(_state));
    });
    unawaited(_load(_state));
  }

  Future<void> _load(String state, {bool more = false}) async {
    final list = _lists[state]!;
    if (list.loading || (more && list.cursor == null)) return;
    setState(() {
      list.loading = true;
      if (!more) list.stale = false;
      list.error = null;
    });
    try {
      final items = <int, AlertEvent>{
        if (more)
          for (final event in list.items) event.id: event,
      };
      var pages = 0;
      var cursor = more ? list.cursor : null;
      do {
        final page = await widget.activity.api.alerts(
          state: state,
          cursor: cursor,
        );
        if (!mounted) return;
        for (final event in page.items) {
          items[event.id] = event;
        }
        cursor = page.nextCursor;
        pages++;
      } while (cursor != null && !more && pages < list.pages);
      setState(() {
        list.items = items.values.toList();
        list.cursor = cursor;
        list.pages = more ? list.pages + 1 : pages;
      });
    } catch (error) {
      if (mounted) setState(() => list.error = error);
    } finally {
      if (mounted) {
        setState(() => list.loading = false);
        if (list.stale && _state == state) unawaited(_load(state));
      }
    }
  }

  void _select(String state) {
    if (state == _state) return;
    setState(() => _state = state);
    final list = _lists[state]!;
    if (list.pages == 0 || list.stale) unawaited(_load(state));
  }

  @override
  void dispose() {
    unawaited(_subscription.cancel());
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final list = _lists[_state]!;
    return ListView(
      key: const PageStorageKey('alert-center'),
      padding: const EdgeInsets.all(24),
      children: [
        Wrap(
          spacing: 12,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            for (final state in _lists.keys)
              ChoiceChip(
                label: Text(strings.text('alert_$state')),
                selected: _state == state,
                onSelected: (_) => _select(state),
              ),
            OutlinedButton(
              onPressed: () => context.go('/alerts/rules'),
              child: Text(strings.text('rules')),
            ),
          ],
        ),
        const SizedBox(height: 16),
        AsyncStateView(
          loading: list.loading,
          error: list.error,
          onRetry: () => _load(_state),
          data: list.items.isEmpty
              ? null
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    for (final event in list.items)
                      ListTile(
                        title: Text(event.name),
                        subtitle: Text(
                          [
                            '${event.nodeId} / ${event.sensorId}',
                            formatAlertTime(context, event.triggeredAt),
                          ].join('\n'),
                        ),
                        onTap: () => Navigator.of(context).push<void>(
                          MaterialPageRoute(
                            builder: (_) => AlertDetailScreen(
                              activity: widget.activity,
                              id: event.id,
                            ),
                          ),
                        ),
                      ),
                    if (list.cursor != null)
                      Align(
                        alignment: AlignmentDirectional.centerStart,
                        child: OutlinedButton(
                          onPressed: list.loading
                              ? null
                              : () => _load(_state, more: true),
                          child: Text(strings.text('moreAlerts')),
                        ),
                      ),
                  ],
                ),
        ),
      ],
    );
  }
}

class _AlertList {
  List<AlertEvent> items = [];
  int pages = 0;
  String? cursor;
  bool stale = true;
  bool loading = false;
  Object? error;
}

import 'dart:async';

import 'package:flutter/foundation.dart';

import '../../core/api/api_client.dart';

/// Shares REST invalidations from the dashboard's existing realtime connection.
class AlertActivity {
  AlertActivity(this.api);

  final HttpApiClient api;
  final firingCount = ValueNotifier<int>(0);
  final _changes = StreamController<({int? id, bool resync})>.broadcast();
  bool _disposed = false;
  bool _counting = false;
  bool _countPending = false;

  Stream<({int? id, bool resync})> get changes => _changes.stream;

  void refresh({int? id, bool resync = false}) {
    if (_disposed) return;
    _changes.add((id: id, resync: resync));
    _countPending = true;
    if (!_counting) unawaited(_count());
  }

  Future<void> _count() async {
    _counting = true;
    while (_countPending && !_disposed) {
      _countPending = false;
      try {
        final ids = <int>{};
        String? cursor;
        do {
          final page = await api.alerts(
            state: 'firing',
            cursor: cursor,
            limit: 200,
          );
          if (_disposed) return;
          ids.addAll(page.items.map((event) => event.id));
          cursor = page.nextCursor;
        } while (cursor != null);
        firingCount.value = ids.length;
      } catch (_) {
        // Preserve the last verified count until the next refresh.
      }
    }
    _counting = false;
  }

  void dispose() {
    _disposed = true;
    unawaited(_changes.close());
    firingCount.dispose();
  }
}

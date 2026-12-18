import 'dart:async';

import 'package:flutter/material.dart';

import '../../core/api/dto.dart';
import '../../core/ui/async_state_view.dart';
import '../../l10n/app_strings.dart';
import 'alert_activity.dart';

String formatAlertTime(BuildContext context, DateTime time) {
  final local = time.toLocal();
  final format = MaterialLocalizations.of(context);
  return '${format.formatMediumDate(local)} '
      '${format.formatTimeOfDay(TimeOfDay.fromDateTime(local), alwaysUse24HourFormat: MediaQuery.alwaysUse24HourFormatOf(context))}';
}

class AlertDetailScreen extends StatefulWidget {
  const AlertDetailScreen({
    super.key,
    required this.activity,
    required this.id,
  });
  final AlertActivity activity;
  final int id;

  @override
  State<AlertDetailScreen> createState() => _AlertDetailScreenState();
}

class _AlertDetailScreenState extends State<AlertDetailScreen> {
  late final StreamSubscription<({int? id, bool resync})> _subscription;
  AlertDetail? _detail;
  AlertEvent? _acknowledged;
  Object? _error, _ackError;
  bool _loading = false, _refreshPending = false, _acknowledging = false;

  @override
  void initState() {
    super.initState();
    _subscription = widget.activity.changes.listen((event) {
      if (event.id == widget.id || event.resync) unawaited(_load());
    });
    unawaited(_load());
  }

  Future<void> _load() async {
    if (_loading) {
      _refreshPending = true;
      return;
    }
    setState(() {
      _loading = true;
      _refreshPending = false;
      _error = null;
    });
    try {
      final detail = await widget.activity.api.alertDetail(widget.id);
      if (mounted) {
        setState(() {
          _detail = detail;
          if (detail.event.revision >= (_acknowledged?.revision ?? 0)) {
            _acknowledged = null;
          }
        });
      }
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) {
        setState(() => _loading = false);
        if (_refreshPending) unawaited(_load());
      }
    }
  }

  Future<void> _ack() async {
    if (_acknowledging) return;
    setState(() {
      _acknowledging = true;
      _ackError = null;
    });
    try {
      final event = await widget.activity.api.acknowledgeAlert(widget.id);
      if (!mounted) return;
      setState(() => _acknowledged = event);
      widget.activity.refresh(id: widget.id);
    } catch (error) {
      if (mounted) setState(() => _ackError = error);
    } finally {
      if (mounted) setState(() => _acknowledging = false);
    }
  }

  @override
  void dispose() {
    unawaited(_subscription.cancel());
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final detail = _detail;
    final acknowledged = _acknowledged;
    final event =
        acknowledged != null &&
            acknowledged.revision > (detail?.event.revision ?? 0)
        ? acknowledged
        : detail?.event;
    return Scaffold(
      appBar: AppBar(title: Text(strings.text('alertDetail'))),
      body: ListView(
        padding: const EdgeInsets.all(24),
        children: [
          AsyncStateView(
            loading: _loading,
            error: _error,
            onRetry: _load,
            data: detail == null || event == null
                ? null
                : _content(strings, event, detail.deliveries),
          ),
        ],
      ),
    );
  }

  Widget _content(
    AppStrings strings,
    AlertEvent event,
    List<NotificationDelivery> deliveries,
  ) {
    final snapshot = event.snapshot;
    final recovery = snapshot['recovery'];
    String time(DateTime value) => formatAlertTime(context, value);
    String measurement(num value) => '$value ${event.unit}';
    Widget line(String key, Object value) =>
        Text(strings.text(key, value: '$value'));
    Widget moment(String key, DateTime value) => line(key, time(value));
    List<Widget> condition(Json condition, {required bool recovering}) {
      final operator = condition['operator'];
      final threshold = condition['threshold'];
      final duration = condition['duration_sec'];
      return [
        if (operator is String &&
            (operator == 'gt' || operator == 'lt') &&
            threshold is num)
          line(
            recovering ? 'alertRecoveryCondition' : 'alertTriggerCondition',
            '${strings.text(operator)} ${measurement(threshold)}',
          ),
        if (duration is int)
          line(
            recovering ? 'alertRecoverySeconds' : 'alertTriggerSeconds',
            duration,
          ),
      ];
    }

    final canAck = event.state == 'firing' && event.acknowledgedAt == null;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 8,
      children: [
        Text(event.name, style: Theme.of(context).textTheme.headlineSmall),
        Text(strings.text('alert_${event.state}')),
        Text('${event.nodeId} / ${event.sensorId} / ${event.metric}'),
        line('alertTriggerValue', measurement(event.triggerValue)),
        moment('alertTriggeredAt', event.triggeredAt),
        moment('alertTriggerSampleAt', event.triggerEffectiveAt),
        if (event.resolveValue case final value?)
          line('alertResolveValue', measurement(value)),
        if (event.resolvedAt case final value?)
          moment('alertResolvedAt', value),
        if (event.resolution case final reason?)
          Text(strings.text('resolution_$reason')),
        if (event.staleSince case final value?)
          moment('alertStaleSince', value),
        if (event.acknowledgedAt case final value?)
          moment('alertAcknowledgedAt', value),
        if (canAck)
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: FilledButton(
              onPressed: _acknowledging ? null : _ack,
              child: Text(strings.text('acknowledge')),
            ),
          ),
        if (_acknowledging)
          LinearProgressIndicator(semanticsLabel: strings.text('loading')),
        if (_ackError case final error?)
          Semantics(
            liveRegion: true,
            child: Text(problemMessage(strings, error)),
          ),
        const Divider(),
        Text(
          strings.text('alertRuleSnapshot'),
          style: Theme.of(context).textTheme.titleLarge,
        ),
        ...condition(snapshot, recovering: false),
        if (recovery is Json) ...condition(recovery, recovering: true),
        if (snapshot['cooldown_sec'] case final int seconds)
          line('alertCooldownSeconds', seconds),
        const Divider(),
        Text(
          strings.text('alertDeliveries'),
          style: Theme.of(context).textTheme.titleLarge,
        ),
        if (deliveries.isEmpty) Text(strings.text('alertNoDeliveries')),
        for (final delivery in deliveries)
          Card(
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    [
                      strings.text('channel_${delivery.channel}'),
                      strings.text('deliveryKind_${delivery.kind}'),
                      strings.text('deliveryStatus_${delivery.status}'),
                    ].join(' · '),
                  ),
                  line('alertDeliveryAttempts', delivery.attempts),
                  moment('alertDeliveryCreated', delivery.createdAt),
                  if (delivery.nextAttemptAt case final value?)
                    moment('alertDeliveryNext', value),
                  if (delivery.sentAt case final value?)
                    moment('alertDeliverySent', value),
                  if (delivery.lastError case final code?)
                    line('alertDeliveryError', code),
                ],
              ),
            ),
          ),
      ],
    );
  }
}

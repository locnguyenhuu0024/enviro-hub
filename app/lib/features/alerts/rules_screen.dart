import 'dart:async';

import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../../core/api/dto.dart';
import '../../core/ui/async_state_view.dart';
import '../../l10n/app_strings.dart';
import 'alert_activity.dart';
import 'rule_editor.dart';

class RulesScreen extends StatefulWidget {
  const RulesScreen({super.key, required this.activity});
  final AlertActivity activity;

  @override
  State<RulesScreen> createState() => _RulesScreenState();
}

class _RulesScreenState extends State<RulesScreen> {
  List<AlertRule>? _rules;
  Object? _error;
  bool _loading = false;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  Future<void> _load() async {
    if (_loading) return;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final rules = await widget.activity.api.alertRules();
      if (mounted) setState(() => _rules = rules);
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _edit([AlertRule? rule]) async {
    final changed = await Navigator.of(context).push<bool>(
      MaterialPageRoute(
        builder: (_) => RuleEditor(api: widget.activity.api, rule: rule),
      ),
    );
    if (mounted && changed == true) {
      widget.activity.refresh();
      await _load();
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final rules = _rules;
    return ListView(
      padding: const EdgeInsets.all(24),
      children: [
        Wrap(
          spacing: 12,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            TextButton(
              onPressed: () => context.go('/alerts'),
              child: Text(strings.text('backToAlerts')),
            ),
            FilledButton(
              onPressed: _edit,
              child: Text(strings.text('newRule')),
            ),
          ],
        ),
        AsyncStateView(
          loading: _loading,
          error: _error,
          onRetry: _load,
          data: rules == null || rules.isEmpty
              ? null
              : Column(
                  children: [
                    for (final rule in rules)
                      ListTile(
                        title: Text(rule.name),
                        subtitle: Text(
                          strings.text(
                            rule.enabled ? 'ruleEnabled' : 'ruleDisabled',
                          ),
                        ),
                        onTap: () => _edit(rule),
                      ),
                  ],
                ),
        ),
      ],
    );
  }
}

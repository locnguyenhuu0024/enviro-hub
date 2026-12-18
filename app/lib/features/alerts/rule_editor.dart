import 'dart:async';

import 'package:flutter/material.dart';

import '../../core/api/api_client.dart';
import '../../core/api/dto.dart';
import '../../core/ui/async_state_view.dart';
import '../../l10n/app_strings.dart';

class RuleEditor extends StatefulWidget {
  const RuleEditor({super.key, required this.api, this.rule});
  final HttpApiClient api;
  final AlertRule? rule;

  @override
  State<RuleEditor> createState() => _RuleEditorState();
}

class _RuleEditorState extends State<RuleEditor> {
  final _form = GlobalKey<FormState>();
  static final _sensorKey = RegExp(r'^[a-z0-9_]{1,32}$');
  final _fields = {
    for (final key in [
      'name',
      'threshold',
      'recovery.threshold',
      'duration_sec',
      'recovery.duration_sec',
      'cooldown_sec',
    ])
      key: TextEditingController(),
  };
  List<DeviceSummary>? _devices;
  List<MetricType>? _metrics;
  List<MetricReading>? _readings;
  AlertRule? _rule;
  String? _node, _sensor, _metric;
  String _operator = 'gt';
  bool _enabled = true, _notify = true;
  bool _loading = true, _loadingSensors = false, _busy = false;
  Object? _loadError, _sensorError, _error;
  bool _conflicted = false;
  String? _notice;
  Map<String, String> _serverFields = {};
  int _sensorRequest = 0, _formRevision = 0;

  @override
  void initState() {
    super.initState();
    _apply(widget.rule);
    unawaited(_load());
  }

  void _apply(AlertRule? rule) {
    _rule = rule;
    final input = rule?.input;
    final recovery = input?['recovery'] as Json?;
    _node = input?['node_id'] as String?;
    _sensor = input?['sensor_id'] as String?;
    _metric = input?['metric'] as String?;
    _operator = input?['operator'] as String? ?? 'gt';
    _enabled = input?['enabled'] as bool? ?? true;
    _notify = input?['notify_telegram'] as bool? ?? true;
    _fields['name']!.text = rule?.name ?? '';
    _fields['threshold']!.text = input?['threshold']?.toString() ?? '';
    _fields['recovery.threshold']!.text =
        recovery?['threshold']?.toString() ?? '';
    _fields['duration_sec']!.text = _minutes(
      input?['duration_sec'] as int? ?? 0,
    );
    _fields['recovery.duration_sec']!.text = _minutes(
      recovery?['duration_sec'] as int? ?? 0,
    );
    _fields['cooldown_sec']!.text = _minutes(
      input?['cooldown_sec'] as int? ?? 600,
    );
    _formRevision++;
  }

  String _minutes(int seconds) =>
      seconds % 60 == 0 ? '${seconds ~/ 60}' : '${seconds / 60}';

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _loadError = null;
    });
    try {
      final devices = <DeviceSummary>[];
      String? cursor;
      do {
        final page = await widget.api.devices(limit: 200, cursor: cursor);
        if (!mounted) return;
        devices.addAll(page.items);
        cursor = page.nextCursor;
      } while (cursor != null);
      final metrics = await widget.api.metrics();
      if (!mounted) return;
      setState(() {
        _devices = devices;
        _metrics = metrics
            .where((metric) => metric.dataType == MetricDataType.numeric)
            .toList();
      });
      await _loadSensors();
    } catch (error) {
      if (mounted) setState(() => _loadError = error);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _loadSensors() async {
    final node = _node;
    final request = ++_sensorRequest;
    setState(() {
      _loadingSensors = node != null;
      _sensorError = null;
    });
    if (node == null) return;
    try {
      final latest = await widget.api.latest(node);
      if (mounted && request == _sensorRequest) {
        setState(() => _readings = latest.items);
      }
    } catch (error) {
      if (mounted && request == _sensorRequest) {
        setState(() => _sensorError = error);
      }
    } finally {
      if (mounted && request == _sensorRequest) {
        setState(() => _loadingSensors = false);
      }
    }
  }

  double? _number(String? input) {
    final value = double.tryParse((input ?? '').replaceAll(',', '.'));
    return value != null && value.isFinite ? value : null;
  }

  int? _seconds(String? input, int limit) {
    final value = _number(input);
    if (value == null || value < 0 || value > limit / 60) return null;
    return (value * 60).round();
  }

  void _clearField(String key) {
    _serverFields.remove(key);
    _error = null;
  }

  Future<void> _save() async {
    if (_busy || _loading || _conflicted || !_form.currentState!.validate()) {
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
      _serverFields = {};
      _notice = null;
    });
    try {
      await widget.api.saveAlertRule({
        'name': _fields['name']!.text,
        'node_id': _node,
        'sensor_id': _sensor,
        'metric': _metric,
        'enabled': _enabled,
        'notify_telegram': _notify,
        'operator': _operator,
        'threshold': _number(_fields['threshold']!.text),
        'duration_sec': _seconds(_fields['duration_sec']!.text, 604800),
        'recovery': {
          'operator': _operator == 'gt' ? 'lt' : 'gt',
          'threshold': _number(_fields['recovery.threshold']!.text),
          'duration_sec': _seconds(
            _fields['recovery.duration_sec']!.text,
            604800,
          ),
        },
        'cooldown_sec': _seconds(_fields['cooldown_sec']!.text, 86400),
        if (_rule case final rule?) 'version': rule.version,
      }, id: _rule?.id);
      if (mounted) Navigator.pop(context, true);
    } on ApiProblem catch (error) {
      if (!mounted) return;
      final rule = _rule;
      if (error.status == 409 && rule != null) {
        setState(() {
          _conflicted = true;
          _notice = 'ruleConflictPending';
        });
        await _reloadRule(rule.id);
        return;
      }
      setState(() {
        _error = error;
        _serverFields = Map.of(error.fields);
      });
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _reloadRule(int id) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final latest = await widget.api.alertRule(id);
      if (!mounted) return;
      setState(() {
        _readings = null;
        _serverFields = {};
        _apply(latest);
        _conflicted = false;
        _notice = 'ruleConflictReloaded';
      });
      await _load();
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _delete() async {
    final rule = _rule;
    if (rule == null || _busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final latest = await widget.api.alertRule(rule.id);
      if (!mounted) return;
      if (latest.hasOpenAlert) {
        final confirmed = await showDialog<bool>(
          context: context,
          builder: (context) {
            final strings = AppStrings.of(context);
            return AlertDialog(
              title: Text(strings.text('deleteRule')),
              content: Text(strings.text('deleteOpenRule')),
              actions: [
                TextButton(
                  onPressed: () => Navigator.pop(context, false),
                  child: Text(strings.text('cancel')),
                ),
                FilledButton(
                  onPressed: () => Navigator.pop(context, true),
                  child: Text(strings.text('delete')),
                ),
              ],
            );
          },
        );
        if (!mounted || confirmed != true) return;
      }
      await widget.api.deleteAlertRule(rule.id);
      if (mounted) Navigator.pop(context, true);
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  void dispose() {
    for (final field in _fields.values) {
      field.dispose();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final devices = _devices;
    final metrics = _metrics;
    return Scaffold(
      appBar: AppBar(
        title: Text(strings.text(_rule == null ? 'newRule' : 'editRule')),
      ),
      body: SingleChildScrollView(
        padding: const EdgeInsets.all(24),
        child: AsyncStateView(
          loading: _loading,
          error: _loadError,
          onRetry: _load,
          data: devices == null || metrics == null
              ? null
              : _editor(strings, devices, metrics),
        ),
      ),
    );
  }

  Widget _editor(
    AppStrings strings,
    List<DeviceSummary> devices,
    List<MetricType> metrics,
  ) {
    final disabled = _busy || _loading || _conflicted;
    Widget field(
      String key,
      String label,
      FormFieldValidator<String> validate,
    ) => TextFormField(
      controller: _fields[key],
      enabled: !disabled,
      keyboardType: key == 'name'
          ? TextInputType.text
          : const TextInputType.numberWithOptions(decimal: true, signed: true),
      decoration: InputDecoration(labelText: strings.text(label)),
      forceErrorText: _serverFields[key],
      onChanged: (_) => setState(() => _clearField(key)),
      validator: validate,
    );

    Widget select(
      String field,
      String label,
      String? value,
      Map<String, String> options,
      ValueChanged<String?>? change, {
      bool required = true,
      FormFieldValidator<String>? validate,
      Object? key,
    }) => DropdownButtonFormField<String>(
      key: ValueKey(key ?? field),
      initialValue: value,
      isExpanded: true,
      decoration: InputDecoration(labelText: strings.text(label)),
      forceErrorText: _serverFields[field],
      items: [
        for (final option in options.entries)
          DropdownMenuItem(value: option.key, child: Text(option.value)),
      ],
      onChanged: disabled || change == null
          ? null
          : (value) {
              setState(() => _clearField(field));
              change(value);
            },
      validator: (value) =>
          required && (value == null || !options.containsKey(value))
          ? strings.text('ruleRequired')
          : validate?.call(value),
    );

    Widget duration(String key, String label, int limit) => field(
      key,
      label,
      (input) => _seconds(input, limit) == null
          ? strings.text('ruleMinutesRange', value: '${limit ~/ 60}')
          : null,
    );

    final nodes = {
      for (final device in devices) device.id: device.name ?? device.id,
    };
    final metricOptions = {
      for (final metric in metrics) metric.key: metric.displayName,
    };
    final sensors = {
      '': strings.text('allSensors'),
      for (final reading in _readings ?? const <MetricReading>[])
        if (reading.metric == _metric) reading.sensorId: reading.sensorId,
      ?_sensor: ?_sensor,
    };
    return Form(
      key: _form,
      child: Column(
        key: ValueKey(_formRevision),
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 16,
        children: [
          if (_notice case final notice?)
            Semantics(liveRegion: true, child: Text(strings.text(notice))),
          if (_conflicted)
            OutlinedButton(
              onPressed: _busy ? null : () => _reloadRule(_rule!.id),
              child: Text(strings.text('retry')),
            ),
          field(
            'name',
            'ruleName',
            (value) =>
                value == null ||
                    value.isEmpty ||
                    value.contains('\u0000') ||
                    value.runes.length > 100
                ? strings.text('ruleNameInvalid')
                : null,
          ),
          select(
            'node_id',
            'ruleNode',
            nodes.containsKey(_node) ? _node : null,
            nodes,
            (node) {
              setState(() {
                _node = node;
                _sensor = null;
                _readings = null;
                _clearField('sensor_id');
              });
              unawaited(_loadSensors());
            },
          ),
          select(
            'metric',
            'ruleMetric',
            metricOptions.containsKey(_metric) ? _metric : null,
            metricOptions,
            (metric) => setState(() {
              _metric = metric;
              _sensor = null;
              _clearField('sensor_id');
            }),
          ),
          select(
            'sensor_id',
            'ruleSensor',
            _sensor ?? '',
            sensors,
            _loadingSensors
                ? null
                : (sensor) => setState(() {
                    _sensor = sensor == '' ? null : sensor;
                  }),
            required: false,
            validate: (value) =>
                value == null || value.isEmpty || _sensorKey.hasMatch(value)
                ? null
                : strings.text('ruleInvalidSensor'),
            key: (_node, _metric),
          ),
          if (_loadingSensors)
            LinearProgressIndicator(semanticsLabel: strings.text('loading')),
          if (_sensorError != null)
            AsyncStateView(
              loading: false,
              error: _sensorError,
              onRetry: _loadSensors,
            ),
          select(
            'operator',
            'ruleOperator',
            _operator,
            {'gt': strings.text('gt'), 'lt': strings.text('lt')},
            (operator) => setState(() {
              _operator = operator!;
              _clearField('recovery.operator');
              _clearField('recovery.threshold');
            }),
          ),
          field(
            'threshold',
            'ruleThreshold',
            (input) => _number(input) == null
                ? strings.text('ruleNumberInvalid')
                : null,
          ),
          duration('duration_sec', 'ruleDuration', 604800),
          Text(
            strings.text(
              'ruleRecoveryOperator',
              value: strings.text(_operator == 'gt' ? 'lt' : 'gt'),
            ),
          ),
          if (_serverFields['recovery.operator'] case final error?) Text(error),
          field('recovery.threshold', 'ruleRecoveryThreshold', (input) {
            final recovery = _number(input);
            if (recovery == null) return strings.text('ruleNumberInvalid');
            final trigger = _number(_fields['threshold']!.text);
            if (trigger == null) return null;
            if (_operator == 'gt' && recovery > trigger) {
              return strings.text('ruleRecoveryBelow');
            }
            if (_operator == 'lt' && recovery < trigger) {
              return strings.text('ruleRecoveryAbove');
            }
            return null;
          }),
          duration('recovery.duration_sec', 'ruleRecoveryDuration', 604800),
          duration('cooldown_sec', 'ruleCooldown', 86400),
          SwitchListTile(
            title: Text(strings.text('ruleEnabled')),
            subtitle: _serverFields['enabled'] == null
                ? null
                : Text(_serverFields['enabled']!),
            value: _enabled,
            onChanged: disabled
                ? null
                : (value) => setState(() {
                    _enabled = value;
                    _clearField('enabled');
                  }),
          ),
          SwitchListTile(
            title: Text(strings.text('ruleNotify')),
            subtitle: _serverFields['notify_telegram'] == null
                ? null
                : Text(_serverFields['notify_telegram']!),
            value: _notify,
            onChanged: disabled
                ? null
                : (value) => setState(() {
                    _notify = value;
                    _clearField('notify_telegram');
                  }),
          ),
          if (_busy)
            LinearProgressIndicator(semanticsLabel: strings.text('loading')),
          if (_error case final error?)
            Semantics(
              liveRegion: true,
              child: Text(problemMessage(strings, error)),
            ),
          if (_serverFields['version'] case final message?) Text(message),
          Wrap(
            spacing: 12,
            children: [
              FilledButton(
                onPressed: disabled ? null : _save,
                child: Text(strings.text('save')),
              ),
              if (_rule != null)
                OutlinedButton(
                  onPressed: disabled ? null : _delete,
                  child: Text(strings.text('deleteRule')),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

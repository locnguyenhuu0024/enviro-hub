import 'package:flutter/material.dart';

import '../../l10n/app_strings.dart';
import '../api/api_client.dart';

class AsyncStateView extends StatelessWidget {
  const AsyncStateView({
    super.key,
    required this.loading,
    this.error,
    this.onRetry,
    this.data,
  });

  final bool loading;
  final Object? error;
  final VoidCallback? onRetry;
  final Widget? data;

  @override
  Widget build(BuildContext context) {
    final strings = AppStrings.of(context);
    final problem = error;
    final previous = data;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 12,
      children: [
        if (loading)
          LinearProgressIndicator(semanticsLabel: strings.text('loading')),
        if (problem != null) ...[
          if (previous != null) Text(strings.text('previousData')),
          Semantics(
            liveRegion: true,
            child: Text(problemMessage(strings, problem)),
          ),
          if (onRetry != null)
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: OutlinedButton(
                onPressed: onRetry,
                child: Text(strings.text('retry')),
              ),
            ),
        ],
        ?previous,
        if (previous == null && !loading && problem == null)
          Text(strings.text('empty')),
      ],
    );
  }
}

String problemMessage(AppStrings strings, Object problem) {
  if (problem is AuthError) return strings.text('authRejected');
  if (problem is ApiProblem) {
    if (problem.detail case final String detail) return detail;
    if (problem.status > 0) {
      return strings.text('requestStatus', value: problem.status.toString());
    }
  }
  return strings.text('requestFailed');
}

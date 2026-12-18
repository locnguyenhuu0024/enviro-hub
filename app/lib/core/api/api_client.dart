import 'dart:async';
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:http/http.dart' as http;

import '../config/server_url.dart';
import 'dto.dart';

final httpClientProvider = Provider<http.Client>((ref) {
  final client = http.Client();
  ref.onDispose(client.close);
  return client;
});

class ApiProblem implements Exception {
  const ApiProblem({
    required this.status,
    required this.title,
    required this.detail,
    this.fields = const {},
  });

  final int status;
  final String? title;
  final String? detail;
  final Map<String, String> fields;
}

class AuthError extends ApiProblem {
  const AuthError({super.title, super.detail}) : super(status: 401);
}

abstract interface class ApiClient {
  Future<Health> health();
  Future<Readiness> ready();
  Future<SystemInfo> system();
  Future<List<MetricType>> metrics();
  Future<DevicePage> devices({DeviceState? status, int? limit, String? cursor});
  Future<DeviceDetail> device(String id);
  Future<LatestReadings> latest(String id);
  Future<HistoryPage> history(
    String id,
    String metric, {
    String? sensorId,
    DateTime? from,
    DateTime? to,
    int? limit,
    String? cursor,
  });
}

class HttpApiClient implements ApiClient {
  HttpApiClient(this._baseUrl, this._token, this._http, {this.onUnauthorized});

  final Uri _baseUrl;
  final String _token;
  final http.Client _http;
  final void Function()? onUnauthorized;

  @override
  Future<Health> health() =>
      _get(['healthz'], Health.fromJson, authenticated: false);

  @override
  Future<Readiness> ready() => _get(
    ['readyz'],
    Readiness.fromJson,
    authenticated: false,
    acceptedStatus: 503,
  );

  @override
  Future<SystemInfo> system() =>
      _get(['api', 'v1', 'system'], SystemInfo.fromJson);

  @override
  Future<List<MetricType>> metrics() =>
      _get(['api', 'v1', 'metrics'], MetricType.listFromJson);

  @override
  Future<DevicePage> devices({
    DeviceState? status,
    int? limit,
    String? cursor,
  }) => _get(
    ['api', 'v1', 'devices'],
    DevicePage.fromJson,
    query: {
      if (status != null) 'status': status.name,
      if (limit != null) 'limit': '$limit',
      'cursor': ?cursor,
    },
  );

  @override
  Future<DeviceDetail> device(String id) =>
      _get(['api', 'v1', 'devices', id], DeviceDetail.fromJson);

  @override
  Future<LatestReadings> latest(String id) =>
      _get(['api', 'v1', 'devices', id, 'latest'], LatestReadings.fromJson);

  @override
  Future<HistoryPage> history(
    String id,
    String metric, {
    String? sensorId,
    DateTime? from,
    DateTime? to,
    int? limit,
    String? cursor,
  }) => _get(
    ['api', 'v1', 'devices', id, 'history'],
    HistoryPage.fromJson,
    query: {
      'metric': metric,
      'sensor_id': ?sensorId,
      if (from != null) 'from': from.toUtc().toIso8601String(),
      if (to != null) 'to': to.toUtc().toIso8601String(),
      if (limit != null) 'limit': '$limit',
      'cursor': ?cursor,
    },
  );

  Future<List<SeriesBucket>> series(
    String id,
    String metric, {
    required String sensorId,
    required DateTime from,
    required DateTime to,
    required int bucketSeconds,
  }) => _get(
    ['api', 'v1', 'devices', id, 'series'],
    (json) => (json['items'] as List)
        .cast<Json>()
        .map(SeriesBucket.fromJson)
        .toList(),
    query: {
      'metric': metric,
      'sensor_id': sensorId,
      'from': from.toUtc().toIso8601String(),
      'to': to.toUtc().toIso8601String(),
      'bucket_sec': '$bucketSeconds',
    },
  );
  Future<T> _get<T>(
    List<String> segments,
    T Function(Json) parse, {
    Map<String, String>? query,
    bool authenticated = true,
    int? acceptedStatus,
  }) async {
    if (authenticated && isPublicHttp(_baseUrl)) {
      throw const ApiProblem(status: 0, title: null, detail: null);
    }
    final baseSegments = _baseUrl.pathSegments.toList();
    while (baseSegments.isNotEmpty && baseSegments.last.isEmpty) {
      baseSegments.removeLast();
    }
    final url = _baseUrl.replace(
      pathSegments: [...baseSegments, ...segments],
      queryParameters: query,
    );
    final request = http.Request('GET', url)
      ..followRedirects = false
      ..headers['Accept'] = 'application/json, application/problem+json';
    if (authenticated) request.headers['Authorization'] = 'Bearer $_token';
    final response = await _http
        .send(request)
        .then(http.Response.fromStream)
        .timeout(const Duration(seconds: 15));
    if (response.statusCode == 401) {
      final problem = _problem(response);
      onUnauthorized?.call();
      throw AuthError(title: problem.title, detail: problem.detail);
    }
    if ((response.statusCode < 200 || response.statusCode >= 300) &&
        response.statusCode != acceptedStatus) {
      throw _problem(response);
    }
    return parse(jsonDecode(utf8.decode(response.bodyBytes)) as Json);
  }

  ApiProblem _problem(http.Response response) {
    Json body = {};
    final type = response.headers['content-type']?.split(';').first.trim();
    if (type == 'application/problem+json') {
      try {
        final decoded = jsonDecode(utf8.decode(response.bodyBytes));
        if (decoded is Json) body = decoded;
      } on FormatException {
        // Preserve the HTTP status when a proxy sends malformed JSON.
      }
    }
    final fields = <String, String>{};
    final errors = body['errors'];
    if (errors is List) {
      for (final error in errors.whereType<Json>()) {
        final field = _safeText(error['field']);
        final message = _safeText(error['message']);
        if (field != null && message != null) fields[field] = message;
      }
    }
    return ApiProblem(
      status: response.statusCode,
      title: _safeText(body['title']),
      detail: _safeText(body['detail']),
      fields: Map.unmodifiable(fields),
    );
  }

  String? _safeText(Object? value) {
    if (value is! String || value.isEmpty) return null;
    if (_token.isNotEmpty && value.contains(_token)) return null;
    return value;
  }
}

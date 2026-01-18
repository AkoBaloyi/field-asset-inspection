import 'dart:convert';
import 'dart:io';

import 'package:http/http.dart' as http;

import '../data/models/inspection_dto.dart';

// ============================================================================
// API CLIENT - HTTP layer for backend communication
// ============================================================================

class ApiClient {
  final String baseUrl;
  final http.Client _httpClient;
  final String Function() _getAuthToken;

  ApiClient({
    required this.baseUrl,
    required String Function() getAuthToken,
    http.Client? httpClient,
  })  : _getAuthToken = getAuthToken,
        _httpClient = httpClient ?? http.Client();

  /// POST /sync - Batch upload inspections
  Future<SyncResponse> syncInspections(List<InspectionDto> inspections) async {
    final uri = Uri.parse('$baseUrl/sync');
    
    final body = jsonEncode({
      'inspections': inspections.map((e) => e.toJson()).toList(),
      'client_info': {
        'app_version': '1.0.0', // TODO: Get from package_info_plus
        'platform': Platform.operatingSystem,
        'sync_attempt': 1,
      },
    });

    try {
      final response = await _httpClient.post(
        uri,
        headers: _buildHeaders(),
        body: body,
      ).timeout(const Duration(seconds: 30));

      return _handleResponse(response);

    } on SocketException catch (e) {
      throw NetworkException('No internet connection: ${e.message}');
    } on HttpException catch (e) {
      throw NetworkException('HTTP error: ${e.message}');
    } on FormatException catch (e) {
      throw ClientException(400, 'Invalid response format: ${e.message}');
    }
  }

  Map<String, String> _buildHeaders() {
    return {
      'Content-Type': 'application/json',
      'Accept': 'application/json',
      'Authorization': 'Bearer ${_getAuthToken()}',
      'X-Client-Version': '1.0.0',
    };
  }

  SyncResponse _handleResponse(http.Response response) {
    final statusCode = response.statusCode;
    final body = response.body;

    if (statusCode >= 200 && statusCode < 300) {
      final json = jsonDecode(body) as Map<String, dynamic>;
      return SyncResponse.fromJson(json);
    }

    // Parse error message from response if available
    String errorMessage;
    try {
      final json = jsonDecode(body) as Map<String, dynamic>;
      errorMessage = json['error'] as String? ?? 'Unknown error';
    } catch (_) {
      errorMessage = body.isNotEmpty ? body : 'Unknown error';
    }

    if (statusCode >= 400 && statusCode < 500) {
      // Client error - don't retry
      throw ClientException(statusCode, errorMessage);
    } else if (statusCode >= 500) {
      // Server error - retry later
      throw ServerException(statusCode, errorMessage);
    }

    throw ServerException(statusCode, errorMessage);
  }

  void dispose() {
    _httpClient.close();
  }
}

// ============================================================================
// EXCEPTIONS
// ============================================================================

/// Network-level errors (no connectivity, DNS, timeout)
class NetworkException implements Exception {
  final String message;
  NetworkException(this.message);

  @override
  String toString() => 'NetworkException: $message';
}

/// Server errors (5xx) - retryable
class ServerException implements Exception {
  final int statusCode;
  final String message;
  ServerException(this.statusCode, this.message);

  @override
  String toString() => 'ServerException($statusCode): $message';
}

/// Client errors (4xx) - not retryable, user must fix
class ClientException implements Exception {
  final int statusCode;
  final String message;
  ClientException(this.statusCode, this.message);

  @override
  String toString() => 'ClientException($statusCode): $message';
}

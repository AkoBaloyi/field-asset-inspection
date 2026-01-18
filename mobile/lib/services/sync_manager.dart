import 'dart:async';
import 'dart:math';

import 'package:connectivity_plus/connectivity_plus.dart';
import 'package:flutter/foundation.dart';

import '../data/database/app_database.dart';
import '../data/database/inspection_dao.dart';
import '../data/models/inspection_dto.dart';
import 'api_client.dart';

// ============================================================================
// SYNC MANAGER - Handles offline-first data synchronization
// ============================================================================

/// Manages the synchronization queue between local SQLite and backend API.
/// 
/// Key responsibilities:
/// - Process pending inspections sequentially
/// - Handle network failures with exponential backoff
/// - Distinguish between retryable (5xx) and permanent (4xx) failures
/// - Auto-trigger sync when connectivity returns
class SyncManager {
  final InspectionDao _dao;
  final ApiClient _apiClient;
  final Connectivity _connectivity;

  // Configuration
  static const int _maxRetries = 5;
  static const int _batchSize = 10;
  static const Duration _baseBackoff = Duration(seconds: 2);
  static const Duration _maxBackoff = Duration(minutes: 5);

  // State
  bool _isSyncing = false;
  Timer? _retryTimer;
  StreamSubscription<List<ConnectivityResult>>? _connectivitySubscription;

  // Notifiers for UI
  final ValueNotifier<SyncState> state = ValueNotifier(SyncState.idle);
  final ValueNotifier<int> pendingCount = ValueNotifier(0);

  SyncManager({
    required InspectionDao dao,
    required ApiClient apiClient,
    Connectivity? connectivity,
  })  : _dao = dao,
        _apiClient = apiClient,
        _connectivity = connectivity ?? Connectivity();

  // ==========================================================================
  // LIFECYCLE
  // ==========================================================================

  /// Initialize the sync manager and start listening for connectivity changes.
  void initialize() {
    _connectivitySubscription = _connectivity.onConnectivityChanged.listen(
      _onConnectivityChanged,
    );

    // Initial sync attempt if we have connectivity
    _checkAndSync();
  }

  /// Clean up resources.
  void dispose() {
    _retryTimer?.cancel();
    _connectivitySubscription?.cancel();
    state.dispose();
    pendingCount.dispose();
  }

  // ==========================================================================
  // CONNECTIVITY HANDLING
  // ==========================================================================

  void _onConnectivityChanged(List<ConnectivityResult> results) {
    final hasConnection = results.any((r) => r != ConnectivityResult.none);
    
    if (hasConnection) {
      debugPrint('[SyncManager] Connectivity restored, triggering sync');
      processQueue();
    }
  }

  Future<void> _checkAndSync() async {
    final results = await _connectivity.checkConnectivity();
    final hasConnection = results.any((r) => r != ConnectivityResult.none);
    
    if (hasConnection) {
      processQueue();
    }
  }

  // ==========================================================================
  // QUEUE PROCESSING
  // ==========================================================================

  /// Process all pending inspections in the sync queue.
  /// 
  /// This is the main entry point - call after saving data locally.
  /// Safe to call multiple times; concurrent calls are ignored.
  Future<SyncResult> processQueue() async {
    // Prevent concurrent sync operations
    if (_isSyncing) {
      debugPrint('[SyncManager] Sync already in progress, skipping');
      return SyncResult.alreadyRunning;
    }

    _isSyncing = true;
    state.value = SyncState.syncing;

    try {
      final pending = await _dao.getPendingInspections();
      pendingCount.value = pending.length;

      if (pending.isEmpty) {
        debugPrint('[SyncManager] No pending inspections');
        state.value = SyncState.idle;
        return SyncResult.nothingToSync;
      }

      debugPrint('[SyncManager] Processing ${pending.length} pending inspections');

      // Process in batches for memory efficiency
      final batches = _chunk(pending, _batchSize);
      var totalSynced = 0;
      var totalFailed = 0;

      for (final batch in batches) {
        final result = await _processBatch(batch);
        totalSynced += result.synced;
        totalFailed += result.failed;
        
        // Update pending count as we progress
        pendingCount.value = pendingCount.value - result.synced;
      }

      debugPrint('[SyncManager] Sync complete: $totalSynced synced, $totalFailed failed');

      state.value = totalFailed > 0 ? SyncState.partialFailure : SyncState.idle;
      return totalFailed > 0 ? SyncResult.partialSuccess : SyncResult.success;

    } catch (e, stack) {
      debugPrint('[SyncManager] Sync error: $e\n$stack');
      state.value = SyncState.error;
      return SyncResult.error;
    } finally {
      _isSyncing = false;
    }
  }

  /// Process a batch of inspections via the sync API.
  Future<_BatchResult> _processBatch(List<InspectionWithItems> batch) async {
    var synced = 0;
    var failed = 0;

    // Mark all as syncing to prevent duplicate attempts
    for (final item in batch) {
      await _dao.markSyncing(item.inspection.id);
    }

    try {
      // Convert to DTOs for API
      final dtos = batch.map((e) => InspectionDto.fromLocal(e)).toList();
      
      // Call backend sync endpoint
      final response = await _apiClient.syncInspections(dtos);

      // Process results
      for (final id in response.processedIds) {
        await _dao.markSynced(id);
        synced++;
      }

      // Skipped = already synced (idempotency), treat as success
      for (final id in response.skippedIds) {
        await _dao.markSynced(id);
        synced++;
      }

      // Handle failures from backend validation
      for (final failure in response.failedIds) {
        await _dao.markFailed(failure.id, failure.reason);
        failed++;
      }

    } on NetworkException catch (e) {
      // Network error - mark all for retry with backoff
      debugPrint('[SyncManager] Network error: ${e.message}');
      for (final item in batch) {
        await _handleRetryableError(item.inspection.id, e.message);
      }
      failed += batch.length;
      _scheduleRetry(batch.first.inspection.retryCount);

    } on ServerException catch (e) {
      // 5xx error - server issue, retry later
      debugPrint('[SyncManager] Server error: ${e.statusCode} - ${e.message}');
      for (final item in batch) {
        await _handleRetryableError(item.inspection.id, 'Server error: ${e.statusCode}');
      }
      failed += batch.length;
      _scheduleRetry(batch.first.inspection.retryCount);

    } on ClientException catch (e) {
      // 4xx error - client issue, don't retry automatically
      debugPrint('[SyncManager] Client error: ${e.statusCode} - ${e.message}');
      for (final item in batch) {
        await _dao.markFailed(item.inspection.id, e.message);
      }
      failed += batch.length;
    }

    return _BatchResult(synced: synced, failed: failed);
  }

  // ==========================================================================
  // ERROR HANDLING & EXPONENTIAL BACKOFF
  // ==========================================================================

  /// Handle a retryable error (network/5xx) with retry count increment.
  Future<void> _handleRetryableError(String id, String error) async {
    final inspection = await _dao.getInspectionById(id);
    if (inspection == null) return;

    final retryCount = inspection.inspection.retryCount;

    if (retryCount >= _maxRetries) {
      // Max retries exceeded - mark as permanently failed
      debugPrint('[SyncManager] Max retries exceeded for $id');
      await _dao.markFailed(id, 'Max retries exceeded: $error');
    } else {
      // Increment retry count and keep as pending
      await _dao.markRetryable(id, error);
    }
  }

  /// Schedule a retry with exponential backoff.
  /// 
  /// Backoff formula: min(baseBackoff * 2^retryCount, maxBackoff) + jitter
  void _scheduleRetry(int retryCount) {
    _retryTimer?.cancel();

    // Calculate backoff with exponential increase
    final exponentialDelay = _baseBackoff * pow(2, retryCount);
    final cappedDelay = exponentialDelay > _maxBackoff ? _maxBackoff : exponentialDelay;
    
    // Add jitter (±20%) to prevent thundering herd
    final jitter = (Random().nextDouble() * 0.4 - 0.2) * cappedDelay.inMilliseconds;
    final finalDelay = Duration(
      milliseconds: cappedDelay.inMilliseconds + jitter.toInt(),
    );

    debugPrint('[SyncManager] Scheduling retry in ${finalDelay.inSeconds}s');

    _retryTimer = Timer(finalDelay, () {
      processQueue();
    });
  }

  // ==========================================================================
  // MANUAL CONTROLS
  // ==========================================================================

  /// Force retry all failed inspections (user-initiated).
  Future<void> retryAllFailed() async {
    final failed = await _dao.getPendingInspections();
    for (final item in failed) {
      if (item.inspection.syncStatus == SyncStatus.failed) {
        await _dao.resetForRetry(item.inspection.id);
      }
    }
    processQueue();
  }

  /// Retry a specific failed inspection.
  Future<void> retryInspection(String id) async {
    await _dao.resetForRetry(id);
    processQueue();
  }

  /// Cancel any pending retry timers.
  void cancelPendingRetries() {
    _retryTimer?.cancel();
    _retryTimer = null;
  }

  // ==========================================================================
  // UTILITIES
  // ==========================================================================

  /// Split a list into chunks of specified size.
  List<List<T>> _chunk<T>(List<T> list, int size) {
    final chunks = <List<T>>[];
    for (var i = 0; i < list.length; i += size) {
      chunks.add(list.sublist(i, min(i + size, list.length)));
    }
    return chunks;
  }
}

// ============================================================================
// SUPPORTING TYPES
// ============================================================================

/// Current state of the sync manager
enum SyncState {
  idle,
  syncing,
  partialFailure,
  error,
}

/// Result of a sync operation
enum SyncResult {
  success,
  partialSuccess,
  nothingToSync,
  alreadyRunning,
  error,
}

class _BatchResult {
  final int synced;
  final int failed;

  const _BatchResult({required this.synced, required this.failed});
}

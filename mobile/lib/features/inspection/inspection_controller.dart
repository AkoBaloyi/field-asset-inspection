import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:uuid/uuid.dart';

import '../../data/database/app_database.dart';
import '../../data/database/inspection_dao.dart';
import '../../data/models/inspection_dto.dart';
import '../../services/sync_manager.dart';

// ============================================================================
// PROVIDERS
// ============================================================================

/// Database provider - singleton instance
final databaseProvider = Provider<AppDatabase>((ref) {
  throw UnimplementedError('Override in main.dart with actual database');
});

/// DAO provider
final inspectionDaoProvider = Provider<InspectionDao>((ref) {
  return InspectionDao(ref.watch(databaseProvider));
});

/// Sync manager provider
final syncManagerProvider = Provider<SyncManager>((ref) {
  throw UnimplementedError('Override in main.dart with actual SyncManager');
});

/// Inspection list provider - reactive stream from database
final inspectionsProvider = StreamProvider<List<LocalInspection>>((ref) {
  return ref.watch(inspectionDaoProvider).watchAllInspections();
});

/// Pending sync count - for badge/indicator
final pendingSyncCountProvider = StreamProvider<int>((ref) {
  return ref.watch(inspectionDaoProvider).watchPendingCount();
});

/// Sync state provider - exposes SyncManager state
final syncStateProvider = Provider<ValueNotifier<SyncState>>((ref) {
  return ref.watch(syncManagerProvider).state;
});

// ============================================================================
// INSPECTION CONTROLLER - Handles user actions with optimistic updates
// ============================================================================

final inspectionControllerProvider =
    StateNotifierProvider<InspectionController, InspectionControllerState>((ref) {
  return InspectionController(
    dao: ref.watch(inspectionDaoProvider),
    syncManager: ref.watch(syncManagerProvider),
  );
});

/// State for the inspection controller
class InspectionControllerState {
  final bool isSaving;
  final String? currentInspectionId;
  final String? errorMessage;
  final SaveStatus lastSaveStatus;

  const InspectionControllerState({
    this.isSaving = false,
    this.currentInspectionId,
    this.errorMessage,
    this.lastSaveStatus = SaveStatus.idle,
  });

  InspectionControllerState copyWith({
    bool? isSaving,
    String? currentInspectionId,
    String? errorMessage,
    SaveStatus? lastSaveStatus,
  }) {
    return InspectionControllerState(
      isSaving: isSaving ?? this.isSaving,
      currentInspectionId: currentInspectionId ?? this.currentInspectionId,
      errorMessage: errorMessage,
      lastSaveStatus: lastSaveStatus ?? this.lastSaveStatus,
    );
  }
}

enum SaveStatus {
  idle,
  saving,
  savedLocally,  // Optimistic - saved to SQLite
  syncing,       // Background sync in progress
  synced,        // Confirmed synced to backend
  syncFailed,    // Sync failed, but data is safe locally
}

/// Controller for inspection CRUD operations with optimistic UI pattern
class InspectionController extends StateNotifier<InspectionControllerState> {
  final InspectionDao _dao;
  final SyncManager _syncManager;
  final _uuid = const Uuid();

  InspectionController({
    required InspectionDao dao,
    required SyncManager syncManager,
  })  : _dao = dao,
        _syncManager = syncManager,
        super(const InspectionControllerState());

  // ==========================================================================
  // CREATE NEW INSPECTION
  // ==========================================================================

  /// Start a new inspection - generates UUID locally for offline-first
  String startNewInspection({
    required String assetId,
    required String technicianId,
    double? latitude,
    double? longitude,
  }) {
    final id = _uuid.v4();
    state = state.copyWith(currentInspectionId: id);
    return id;
  }

  // ==========================================================================
  // SAVE INSPECTION (Optimistic UI Pattern)
  // ==========================================================================

  /// Save inspection with optimistic UI update.
  /// 
  /// Flow:
  /// 1. Immediately save to local SQLite (fast, always works)
  /// 2. Update UI to show "Saved" state
  /// 3. Fire-and-forget trigger sync (don't await)
  /// 4. UI shows sync indicator separately
  Future<void> saveInspection(InspectionDto dto) async {
    state = state.copyWith(
      isSaving: true,
      lastSaveStatus: SaveStatus.saving,
      errorMessage: null,
    );

    try {
      // Step 1: Save locally (this is the source of truth)
      await _dao.saveInspection(dto);

      // Step 2: Immediately update UI - user sees "Saved"
      state = state.copyWith(
        isSaving: false,
        lastSaveStatus: SaveStatus.savedLocally,
        currentInspectionId: dto.id,
      );

      debugPrint('[InspectionController] Saved locally: ${dto.id}');

      // Step 3: Fire-and-forget sync attempt
      // Don't await - let it happen in background
      _triggerBackgroundSync();

    } catch (e, stack) {
      debugPrint('[InspectionController] Save failed: $e\n$stack');
      state = state.copyWith(
        isSaving: false,
        lastSaveStatus: SaveStatus.syncFailed,
        errorMessage: 'Failed to save: ${e.toString()}',
      );
    }
  }

  /// Trigger background sync without blocking UI
  void _triggerBackgroundSync() {
    state = state.copyWith(lastSaveStatus: SaveStatus.syncing);

    // Fire and forget - don't await
    _syncManager.processQueue().then((result) {
      switch (result) {
        case SyncResult.success:
          state = state.copyWith(lastSaveStatus: SaveStatus.synced);
        case SyncResult.partialSuccess:
        case SyncResult.error:
          state = state.copyWith(lastSaveStatus: SaveStatus.syncFailed);
        case SyncResult.nothingToSync:
        case SyncResult.alreadyRunning:
          // Keep current state
          break;
      }
    });
  }

  // ==========================================================================
  // COMPLETE INSPECTION
  // ==========================================================================

  /// Mark inspection as completed and trigger sync
  Future<void> completeInspection({
    required String id,
    required String assetId,
    required String technicianId,
    required DateTime startedAt,
    required List<InspectionItemDto> items,
    double? latitude,
    double? longitude,
  }) async {
    final dto = InspectionDto(
      id: id,
      assetId: assetId,
      technicianId: technicianId,
      startedAt: startedAt,
      completedAt: DateTime.now(),
      status: InspectionStatus.completed,
      submittedLocationLat: latitude,
      submittedLocationLng: longitude,
      items: items,
    );

    await saveInspection(dto);
  }

  // ==========================================================================
  // DRAFT MANAGEMENT
  // ==========================================================================

  /// Save as draft (incomplete inspection)
  Future<void> saveDraft({
    required String id,
    required String assetId,
    required String technicianId,
    required DateTime startedAt,
    required List<InspectionItemDto> items,
  }) async {
    final dto = InspectionDto(
      id: id,
      assetId: assetId,
      technicianId: technicianId,
      startedAt: startedAt,
      status: InspectionStatus.draft,
      items: items,
    );

    await saveInspection(dto);
  }

  // ==========================================================================
  // RETRY FAILED SYNCS
  // ==========================================================================

  /// Retry a specific failed inspection
  Future<void> retrySync(String inspectionId) async {
    await _syncManager.retryInspection(inspectionId);
  }

  /// Retry all failed inspections
  Future<void> retryAllFailed() async {
    await _syncManager.retryAllFailed();
  }

  // ==========================================================================
  // MANUAL SYNC TRIGGER
  // ==========================================================================

  /// Manually trigger sync (e.g., pull-to-refresh)
  Future<void> triggerSync() async {
    _triggerBackgroundSync();
  }

  /// Clear any error state
  void clearError() {
    state = state.copyWith(errorMessage: null);
  }
}

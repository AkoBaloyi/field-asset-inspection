import 'package:drift/drift.dart';
import 'app_database.dart';
import '../models/inspection_dto.dart';

part 'inspection_dao.g.dart';

// ============================================================================
// DATA ACCESS OBJECT - Local Inspection Repository
// ============================================================================

@DriftAccessor(tables: [LocalInspections, LocalInspectionItems, SyncQueue])
class InspectionDao extends DatabaseAccessor<AppDatabase>
    with _$InspectionDaoMixin {
  InspectionDao(super.db);

  // ==========================================================================
  // SAVE INSPECTION (Insert/Update with PENDING status)
  // ==========================================================================

  /// Saves an inspection locally and marks it for sync.
  /// Uses upsert semantics - insert if new, update if exists.
  Future<void> saveInspection(InspectionDto dto) async {
    await transaction(() async {
      // Upsert the inspection record
      await into(localInspections).insertOnConflictUpdate(
        LocalInspectionsCompanion(
          id: Value(dto.id),
          assetId: Value(dto.assetId),
          technicianId: Value(dto.technicianId),
          startedAt: Value(dto.startedAt),
          completedAt: Value(dto.completedAt),
          status: Value(dto.status),
          submittedLocationLat: Value(dto.submittedLocationLat),
          submittedLocationLng: Value(dto.submittedLocationLng),
          // Reset sync state on save - needs to be synced again
          syncStatus: const Value(SyncStatus.pending),
          retryCount: const Value(0),
          lastError: const Value(null),
          updatedAt: Value(DateTime.now()),
        ),
      );

      // Delete existing items and re-insert (simpler than diffing)
      await (delete(localInspectionItems)
            ..where((t) => t.inspectionId.equals(dto.id)))
          .go();

      // Insert all items
      for (final item in dto.items) {
        await into(localInspectionItems).insert(
          LocalInspectionItemsCompanion(
            id: Value(item.id),
            inspectionId: Value(dto.id),
            checkName: Value(item.checkName),
            isPass: Value(item.isPass),
            notes: Value(item.notes),
            photoUrl: Value(item.photoUrl),
            localPhotoPath: Value(item.localPhotoPath),
            sortOrder: Value(item.sortOrder),
          ),
        );
      }
    });
  }

  // ==========================================================================
  // GET PENDING INSPECTIONS (For Sync Queue)
  // ==========================================================================

  /// Returns all inspections waiting to be synced.
  /// Ordered by creation time (FIFO) for predictable sync order.
  Future<List<InspectionWithItems>> getPendingInspections() async {
    final inspections = await (select(localInspections)
          ..where((t) => t.syncStatus.equals(SyncStatus.pending.index))
          ..orderBy([(t) => OrderingTerm.asc(t.createdAt)]))
        .get();

    return _hydrateInspections(inspections);
  }

  /// Returns inspections that failed but are eligible for retry.
  /// Excludes permanently failed (4xx) records.
  Future<List<InspectionWithItems>> getRetryableInspections({
    int maxRetries = 5,
  }) async {
    final inspections = await (select(localInspections)
          ..where((t) =>
              t.syncStatus.equals(SyncStatus.pending.index) &
              t.retryCount.isSmallerThanValue(maxRetries))
          ..orderBy([
            (t) => OrderingTerm.asc(t.retryCount),
            (t) => OrderingTerm.asc(t.createdAt),
          ]))
        .get();

    return _hydrateInspections(inspections);
  }

  /// Hydrates inspections with their child items.
  Future<List<InspectionWithItems>> _hydrateInspections(
    List<LocalInspection> inspections,
  ) async {
    final result = <InspectionWithItems>[];

    for (final inspection in inspections) {
      final items = await (select(localInspectionItems)
            ..where((t) => t.inspectionId.equals(inspection.id))
            ..orderBy([(t) => OrderingTerm.asc(t.sortOrder)]))
          .get();

      result.add(InspectionWithItems(inspection: inspection, items: items));
    }

    return result;
  }

  // ==========================================================================
  // SYNC STATUS UPDATES
  // ==========================================================================

  /// Marks an inspection as currently syncing (prevents duplicate attempts).
  Future<void> markSyncing(String id) async {
    await (update(localInspections)..where((t) => t.id.equals(id))).write(
      LocalInspectionsCompanion(
        syncStatus: const Value(SyncStatus.syncing),
        lastSyncAttempt: Value(DateTime.now()),
      ),
    );
  }

  /// Marks an inspection as successfully synced.
  Future<void> markSynced(String id) async {
    await (update(localInspections)..where((t) => t.id.equals(id))).write(
      const LocalInspectionsCompanion(
        syncStatus: Value(SyncStatus.synced),
        lastError: Value(null),
      ),
    );
  }

  /// Marks an inspection as failed with retry capability.
  /// Increments retry count for exponential backoff calculation.
  Future<void> markRetryable(String id, String error) async {
    await customStatement('''
      UPDATE local_inspections 
      SET sync_status = ${SyncStatus.pending.index},
          retry_count = retry_count + 1,
          last_error = ?,
          last_sync_attempt = ?
      WHERE id = ?
    ''', [error, DateTime.now().toIso8601String(), id]);
  }

  /// Marks an inspection as permanently failed (4xx - user must fix).
  Future<void> markFailed(String id, String error) async {
    await (update(localInspections)..where((t) => t.id.equals(id))).write(
      LocalInspectionsCompanion(
        syncStatus: const Value(SyncStatus.failed),
        lastError: Value(error),
        lastSyncAttempt: Value(DateTime.now()),
      ),
    );
  }

  /// Resets a failed inspection to pending (user fixed the issue).
  Future<void> resetForRetry(String id) async {
    await (update(localInspections)..where((t) => t.id.equals(id))).write(
      const LocalInspectionsCompanion(
        syncStatus: Value(SyncStatus.pending),
        retryCount: Value(0),
        lastError: Value(null),
      ),
    );
  }

  // ==========================================================================
  // QUERIES
  // ==========================================================================

  /// Watch all inspections for reactive UI updates.
  Stream<List<LocalInspection>> watchAllInspections() {
    return (select(localInspections)
          ..orderBy([(t) => OrderingTerm.desc(t.updatedAt)]))
        .watch();
  }

  /// Watch pending count for sync indicator badge.
  Stream<int> watchPendingCount() {
    final query = selectOnly(localInspections)
      ..addColumns([localInspections.id.count()])
      ..where(localInspections.syncStatus.equals(SyncStatus.pending.index));

    return query.map((row) => row.read(localInspections.id.count()) ?? 0).watchSingle();
  }

  /// Get a single inspection by ID with items.
  Future<InspectionWithItems?> getInspectionById(String id) async {
    final inspection = await (select(localInspections)
          ..where((t) => t.id.equals(id)))
        .getSingleOrNull();

    if (inspection == null) return null;

    final items = await (select(localInspectionItems)
          ..where((t) => t.inspectionId.equals(id))
          ..orderBy([(t) => OrderingTerm.asc(t.sortOrder)]))
        .get();

    return InspectionWithItems(inspection: inspection, items: items);
  }
}

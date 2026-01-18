import 'package:drift/drift.dart';

part 'app_database.g.dart';

// ============================================================================
// ENUMS
// ============================================================================

/// Local sync status - tracks the lifecycle of offline data
enum SyncStatus {
  pending,  // Saved locally, waiting for sync
  syncing,  // Currently being transmitted
  synced,   // Successfully synced to backend
  failed,   // Sync failed with 4xx - requires user intervention
}

/// Inspection status - mirrors backend enum
enum InspectionStatus {
  draft,
  completed,
  synced,
}

// ============================================================================
// TABLE DEFINITIONS
// ============================================================================

/// Local inspections table - mirrors backend with offline-first additions
@DataClassName('LocalInspection')
class LocalInspections extends Table {
  // Core fields (mirror backend)
  TextColumn get id => text()();
  TextColumn get assetId => text()();
  TextColumn get technicianId => text()();
  DateTimeColumn get startedAt => dateTime()();
  DateTimeColumn get completedAt => dateTime().nullable()();
  IntColumn get status => intEnum<InspectionStatus>()();
  RealColumn get submittedLocationLat => real().nullable()();
  RealColumn get submittedLocationLng => real().nullable()();
  
  // Offline-first metadata
  IntColumn get syncStatus => intEnum<SyncStatus>().withDefault(Constant(SyncStatus.pending.index))();
  IntColumn get retryCount => integer().withDefault(const Constant(0))();
  TextColumn get lastError => text().nullable()();
  DateTimeColumn get lastSyncAttempt => dateTime().nullable()();
  
  // Local timestamps
  DateTimeColumn get createdAt => dateTime().withDefault(currentDateAndTime)();
  DateTimeColumn get updatedAt => dateTime().withDefault(currentDateAndTime)();

  @override
  Set<Column> get primaryKey => {id};
}

/// Local inspection items - child records
@DataClassName('LocalInspectionItem')
class LocalInspectionItems extends Table {
  TextColumn get id => text()();
  TextColumn get inspectionId => text().references(LocalInspections, #id)();
  TextColumn get checkName => text()();
  BoolColumn get isPass => boolean().nullable()();
  TextColumn get notes => text().nullable()();
  TextColumn get photoUrl => text().nullable()();
  TextColumn get localPhotoPath => text().nullable()(); // For photos not yet uploaded
  IntColumn get sortOrder => integer().withDefault(const Constant(0))();
  DateTimeColumn get createdAt => dateTime().withDefault(currentDateAndTime)();

  @override
  Set<Column> get primaryKey => {id};
}

/// Sync queue for tracking batch operations
@DataClassName('SyncQueueEntry')
class SyncQueue extends Table {
  IntColumn get id => integer().autoIncrement()();
  TextColumn get inspectionId => text()();
  DateTimeColumn get queuedAt => dateTime().withDefault(currentDateAndTime)();
  IntColumn get priority => integer().withDefault(const Constant(0))();
}

// ============================================================================
// DATABASE
// ============================================================================

@DriftDatabase(tables: [LocalInspections, LocalInspectionItems, SyncQueue])
class AppDatabase extends _$AppDatabase {
  AppDatabase(super.e);

  @override
  int get schemaVersion => 1;

  @override
  MigrationStrategy get migration {
    return MigrationStrategy(
      onCreate: (Migrator m) async {
        await m.createAll();
      },
      onUpgrade: (Migrator m, int from, int to) async {
        // Future migrations go here
      },
    );
  }
}

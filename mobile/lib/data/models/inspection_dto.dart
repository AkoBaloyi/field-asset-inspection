import '../database/app_database.dart';

// ============================================================================
// DTOs - Data Transfer Objects for sync operations
// ============================================================================

/// DTO for creating/updating inspections locally
class InspectionDto {
  final String id;
  final String assetId;
  final String technicianId;
  final DateTime startedAt;
  final DateTime? completedAt;
  final InspectionStatus status;
  final double? submittedLocationLat;
  final double? submittedLocationLng;
  final List<InspectionItemDto> items;

  const InspectionDto({
    required this.id,
    required this.assetId,
    required this.technicianId,
    required this.startedAt,
    this.completedAt,
    required this.status,
    this.submittedLocationLat,
    this.submittedLocationLng,
    this.items = const [],
  });

  /// Convert to JSON for API sync
  Map<String, dynamic> toJson() => {
        'id': id,
        'asset_id': assetId,
        'technician_id': technicianId,
        'started_at': startedAt.toUtc().toIso8601String(),
        'completed_at': completedAt?.toUtc().toIso8601String(),
        'status': status.name.toUpperCase(),
        'submitted_location_lat': submittedLocationLat,
        'submitted_location_lng': submittedLocationLng,
        'items': items.map((e) => e.toJson()).toList(),
      };

  /// Create from local database record
  factory InspectionDto.fromLocal(InspectionWithItems data) {
    return InspectionDto(
      id: data.inspection.id,
      assetId: data.inspection.assetId,
      technicianId: data.inspection.technicianId,
      startedAt: data.inspection.startedAt,
      completedAt: data.inspection.completedAt,
      status: data.inspection.status,
      submittedLocationLat: data.inspection.submittedLocationLat,
      submittedLocationLng: data.inspection.submittedLocationLng,
      items: data.items.map((e) => InspectionItemDto.fromLocal(e)).toList(),
    );
  }
}

/// DTO for inspection checklist items
class InspectionItemDto {
  final String id;
  final String checkName;
  final bool? isPass;
  final String? notes;
  final String? photoUrl;
  final String? localPhotoPath;
  final int sortOrder;

  const InspectionItemDto({
    required this.id,
    required this.checkName,
    this.isPass,
    this.notes,
    this.photoUrl,
    this.localPhotoPath,
    this.sortOrder = 0,
  });

  Map<String, dynamic> toJson() => {
        'id': id,
        'check_name': checkName,
        'is_pass': isPass,
        'notes': notes,
        'photo_url': photoUrl,
        'sort_order': sortOrder,
      };

  factory InspectionItemDto.fromLocal(LocalInspectionItem item) {
    return InspectionItemDto(
      id: item.id,
      checkName: item.checkName,
      isPass: item.isPass,
      notes: item.notes,
      photoUrl: item.photoUrl,
      localPhotoPath: item.localPhotoPath,
      sortOrder: item.sortOrder,
    );
  }
}

/// Composite class for inspection with items
class InspectionWithItems {
  final LocalInspection inspection;
  final List<LocalInspectionItem> items;

  const InspectionWithItems({
    required this.inspection,
    required this.items,
  });
}

// ============================================================================
// API Response DTOs
// ============================================================================

/// Response from POST /sync endpoint
class SyncResponse {
  final bool success;
  final String message;
  final DateTime syncedAt;
  final List<String> processedIds;
  final List<String> skippedIds;
  final List<FailedSync> failedIds;
  final int totalReceived;
  final int totalSynced;

  const SyncResponse({
    required this.success,
    required this.message,
    required this.syncedAt,
    required this.processedIds,
    required this.skippedIds,
    required this.failedIds,
    required this.totalReceived,
    required this.totalSynced,
  });

  factory SyncResponse.fromJson(Map<String, dynamic> json) {
    return SyncResponse(
      success: json['success'] as bool,
      message: json['message'] as String,
      syncedAt: DateTime.parse(json['synced_at'] as String),
      processedIds: (json['processed_ids'] as List).cast<String>(),
      skippedIds: (json['skipped_ids'] as List).cast<String>(),
      failedIds: (json['failed_ids'] as List?)
              ?.map((e) => FailedSync.fromJson(e))
              .toList() ??
          [],
      totalReceived: json['total_received'] as int,
      totalSynced: json['total_synced'] as int,
    );
  }
}

class FailedSync {
  final String id;
  final String reason;

  const FailedSync({required this.id, required this.reason});

  factory FailedSync.fromJson(Map<String, dynamic> json) {
    return FailedSync(
      id: json['id'] as String,
      reason: json['reason'] as String,
    );
  }
}

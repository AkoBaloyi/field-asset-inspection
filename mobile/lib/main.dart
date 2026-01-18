import 'package:drift/native.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:path/path.dart' as p;
import 'package:path_provider/path_provider.dart';

import 'data/database/app_database.dart';
import 'data/database/inspection_dao.dart';
import 'features/inspection/inspection_controller.dart';
import 'services/api_client.dart';
import 'services/sync_manager.dart';

// ============================================================================
// APP INITIALIZATION
// ============================================================================

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();

  // Initialize database
  final database = await _initDatabase();
  final dao = InspectionDao(database);

  // Initialize API client
  final apiClient = ApiClient(
    baseUrl: const String.fromEnvironment(
      'API_BASE_URL',
      defaultValue: 'https://api.example.com',
    ),
    getAuthToken: () => 'TODO: Get from secure storage',
  );

  // Initialize sync manager
  final syncManager = SyncManager(
    dao: dao,
    apiClient: apiClient,
  );
  syncManager.initialize();

  runApp(
    ProviderScope(
      overrides: [
        databaseProvider.overrideWithValue(database),
        syncManagerProvider.overrideWithValue(syncManager),
      ],
      child: const FieldInspectionApp(),
    ),
  );
}

Future<AppDatabase> _initDatabase() async {
  final dir = await getApplicationDocumentsDirectory();
  final file = p.join(dir.path, 'inspections.db');
  return AppDatabase(NativeDatabase.createInBackground(file));
}

// ============================================================================
// APP ROOT
// ============================================================================

class FieldInspectionApp extends StatelessWidget {
  const FieldInspectionApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Field Inspection',
      theme: ThemeData(
        colorScheme: ColorScheme.fromSeed(seedColor: Colors.blue),
        useMaterial3: true,
      ),
      home: const InspectionListScreen(),
    );
  }
}

// ============================================================================
// EXAMPLE SCREEN - Demonstrates optimistic UI pattern
// ============================================================================

class InspectionListScreen extends ConsumerWidget {
  const InspectionListScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final inspections = ref.watch(inspectionsProvider);
    final pendingCount = ref.watch(pendingSyncCountProvider);
    final controllerState = ref.watch(inspectionControllerProvider);

    return Scaffold(
      appBar: AppBar(
        title: const Text('Inspections'),
        actions: [
          // Sync status indicator
          pendingCount.when(
            data: (count) => count > 0
                ? Badge(
                    label: Text('$count'),
                    child: IconButton(
                      icon: const Icon(Icons.sync),
                      onPressed: () => ref
                          .read(inspectionControllerProvider.notifier)
                          .triggerSync(),
                    ),
                  )
                : const Icon(Icons.cloud_done, color: Colors.green),
            loading: () => const SizedBox.shrink(),
            error: (_, __) => const Icon(Icons.cloud_off, color: Colors.red),
          ),
        ],
      ),
      body: Column(
        children: [
          // Save status banner (optimistic UI feedback)
          if (controllerState.lastSaveStatus != SaveStatus.idle)
            _SyncStatusBanner(status: controllerState.lastSaveStatus),

          // Inspection list
          Expanded(
            child: inspections.when(
              data: (list) => list.isEmpty
                  ? const Center(child: Text('No inspections yet'))
                  : ListView.builder(
                      itemCount: list.length,
                      itemBuilder: (context, index) {
                        final inspection = list[index];
                        return _InspectionTile(inspection: inspection);
                      },
                    ),
              loading: () => const Center(child: CircularProgressIndicator()),
              error: (e, _) => Center(child: Text('Error: $e')),
            ),
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton(
        onPressed: () => _startNewInspection(context, ref),
        child: const Icon(Icons.add),
      ),
    );
  }

  void _startNewInspection(BuildContext context, WidgetRef ref) {
    // In real app, navigate to inspection form
    // For demo, create a dummy inspection
    final controller = ref.read(inspectionControllerProvider.notifier);
    final id = controller.startNewInspection(
      assetId: 'asset-123',
      technicianId: 'tech-456',
    );

    // Simulate completing an inspection
    controller.completeInspection(
      id: id,
      assetId: 'asset-123',
      technicianId: 'tech-456',
      startedAt: DateTime.now().subtract(const Duration(minutes: 30)),
      items: [],
      latitude: 37.7749,
      longitude: -122.4194,
    );

    ScaffoldMessenger.of(context).showSnackBar(
      const SnackBar(content: Text('Inspection saved!')),
    );
  }
}

class _SyncStatusBanner extends StatelessWidget {
  final SaveStatus status;

  const _SyncStatusBanner({required this.status});

  @override
  Widget build(BuildContext context) {
    final (color, icon, text) = switch (status) {
      SaveStatus.saving => (Colors.blue, Icons.save, 'Saving...'),
      SaveStatus.savedLocally => (Colors.green, Icons.check, 'Saved locally'),
      SaveStatus.syncing => (Colors.orange, Icons.sync, 'Syncing...'),
      SaveStatus.synced => (Colors.green, Icons.cloud_done, 'Synced'),
      SaveStatus.syncFailed => (Colors.red, Icons.cloud_off, 'Sync pending'),
      SaveStatus.idle => (Colors.transparent, Icons.check, ''),
    };

    if (status == SaveStatus.idle) return const SizedBox.shrink();

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      color: color.withOpacity(0.1),
      child: Row(
        children: [
          Icon(icon, size: 16, color: color),
          const SizedBox(width: 8),
          Text(text, style: TextStyle(color: color)),
        ],
      ),
    );
  }
}

class _InspectionTile extends StatelessWidget {
  final LocalInspection inspection;

  const _InspectionTile({required this.inspection});

  @override
  Widget build(BuildContext context) {
    return ListTile(
      leading: _buildSyncIcon(),
      title: Text('Inspection ${inspection.id.substring(0, 8)}...'),
      subtitle: Text(
        'Asset: ${inspection.assetId.substring(0, 8)}... • ${inspection.status.name}',
      ),
      trailing: Text(
        _formatDate(inspection.startedAt),
        style: Theme.of(context).textTheme.bodySmall,
      ),
    );
  }

  Widget _buildSyncIcon() {
    return switch (inspection.syncStatus) {
      SyncStatus.pending => const Icon(Icons.cloud_upload, color: Colors.orange),
      SyncStatus.syncing => const SizedBox(
          width: 24,
          height: 24,
          child: CircularProgressIndicator(strokeWidth: 2),
        ),
      SyncStatus.synced => const Icon(Icons.cloud_done, color: Colors.green),
      SyncStatus.failed => const Icon(Icons.error, color: Colors.red),
    };
  }

  String _formatDate(DateTime date) {
    return '${date.month}/${date.day} ${date.hour}:${date.minute.toString().padLeft(2, '0')}';
  }
}

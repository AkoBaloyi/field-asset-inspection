# Himpela — Field Asset Inspection System

> **"Himpela" (Xitsonga): "Is it true?" — This system closes the 'last-mile trust gap' between physical assets and digital records.**

A production-ready, offline-first mobile inspection platform for field technicians. Built with high data integrity, synchronization safety, and strict schema validation as core priorities.

## The Problem We Solve

Field inspections are the critical link between physical infrastructure and digital compliance records. Traditional systems fail because:
- **Offline reality**: Technicians work in basements, tunnels, and remote sites with no connectivity
- **Trust gap**: How do you know an inspection actually happened? At that location? By that person?
- **Data integrity**: Sync conflicts, duplicate submissions, and lost data erode confidence
- **Compliance burden**: Auditors need proof, not promises

This system provides **verifiable, tamper-evident inspection records** that work offline-first and scale to enterprise requirements.

## Architecture Overview

```
┌─────────────────┐     ┌─────────────────┐     ┌─────────────────┐     ┌─────────────────┐
│  Flutter App    │────▶│   Go API        │────▶│  PostgreSQL     │────▶│  S3 (Media)     │
│  (Offline-First)│     │   (Chi Router)  │     │  (RLS Enabled)  │     │  (Presigned)    │
└─────────────────┘     └─────────────────┘     └─────────────────┘     └─────────────────┘
        │                       │                       │
   SQLite/Drift            JWT Auth              Row Level Security
   Local Queue          set_config()            Temporal Constraints
   Exponential          Transaction             Check Constraints
   Backoff              Isolation               Audit Trail
```

## Tech Stack

| Layer | Technology |
|-------|------------|
| Mobile | Flutter + Drift (SQLite) + Riverpod |
| API | Go 1.22 + Chi Router |
| Database | PostgreSQL 16 with Row Level Security |
| Auth | JWT (HS256) with 24h expiration |
| Storage | S3-compatible (AWS S3, MinIO) |
| Infrastructure | Docker + Docker Compose |

## Key Features

### 1. Offline-First Mobile Architecture
- Local SQLite database mirrors backend schema
- Inspections saved locally first, synced when online
- Sync queue with retry tracking and error handling
- Exponential backoff (2^n seconds, max 5 min) for failed syncs
- Automatic sync trigger when connectivity returns
- Optimistic UI updates (immediate feedback, background sync)

### 2. Data Integrity Guarantees
- **Temporal Constraints**: `completed_at >= started_at`, `synced_at >= completed_at`
- **Status Consistency**: COMPLETED requires completed_at, SYNCED requires synced_at
- **Coordinate Validation**: Latitude (-90 to 90), Longitude (-180 to 180)
- **Referential Integrity**: RESTRICT on user/asset deletion (audit trail preservation)
- **Atomic Operations**: CASCADE delete for inspection items
- **Media Immutability**: Confirmed media records cannot be modified

### 3. Row Level Security (RLS)
- Technicians can only view/modify their own inspections
- Admins have full access to all records
- Enforced at database level (defense in depth)
- Context propagated via `set_config()` in transactions

### 4. Idempotent Sync Protocol
- Client-generated UUIDs enable offline creation
- `ON CONFLICT DO NOTHING` handles duplicate submissions
- Network retries don't create duplicate records
- Response includes processed/skipped/failed IDs

### 5. Error Classification
- **4xx errors**: Validation failures, marked as FAILED, require user intervention
- **5xx errors**: Server issues, automatically retried with backoff
- **Network errors**: Queued for retry when connectivity returns

### 6. User Management (Admin)
- Full CRUD for user accounts
- Soft delete (deactivation) - no hard deletes
- Password reset via secure token flow
- Account lockout after failed attempts
- All changes audited

### 7. Media Evidence Capture
- S3 presigned URL workflow (backend never handles binary)
- Photos linked to inspections and items
- GPS coordinates and timestamps captured
- SHA-256 hash for tamper detection
- Immutable after confirmation

### 8. Production Hardening (Phase 2)
- **Rate Limiting**: Token bucket algorithm with IP + User tracking
- **Login Protection**: Progressive backoff on failed attempts (5 attempts → lockout)
- **Metrics Endpoint**: Prometheus-compatible `/metrics` for observability
- **Cursor-Based Pagination**: Stable (timestamp, id) cursors for large datasets
- **Request Validation**: Schema-driven validation middleware with struct tags

### 9. SLA Alerts & Notifications (Phase 3)
- **SLA Violation Detection**: Automatic detection of overdue inspections
- **Severity Calculation**: WARNING → CRITICAL → SEVERE based on days overdue + asset criticality
- **Webhook Integration**: POST violations to external systems (Slack, PagerDuty, etc.)
- **Email Alerts**: Configurable email notifications via external service
- **Alert Subscriptions**: Admin-managed subscriptions by alert type and channel

### 10. Compliance Exports (Phase 3)
- **CSV Exports**: Inspections, assets, audit logs with date/filter support
- **JSON Exports**: Machine-readable inspection data for integrations
- **Audit Trail Export**: Full audit log export for compliance reviews
- **Export Logging**: All exports tracked in audit log for accountability

### 11. Trust & Intelligence Layer (Phase 4)
- **Inspection Integrity**: SHA-256 hash chaining for tamper detection
- **Technician Trust Scores**: Reliability index based on consistency, completeness, timeliness, accuracy
- **Asset Risk Scores**: Predictive risk assessment with failure date projection
- **Anomaly Detection**: Suspicious sync pattern identification (too fast, too perfect, high volume)
- **Device Fingerprinting**: Track and trust/untrust client devices
- **Executive Dashboard**: High-level trust overview with actionable recommendations
- **Multi-Tenant Ready**: tenant_id foundation for future SaaS deployment

## Project Structure

```
field-asset-inspection/
├── cmd/server/main.go           # Application entrypoint
├── internal/
│   ├── audit/
│   │   └── logger.go            # Immutable audit trail
│   ├── auth/
│   │   ├── jwt.go               # JWT generation/validation
│   │   └── middleware.go        # Auth middleware + RLS propagation
│   ├── handler/
│   │   ├── auth_handler.go      # Authentication
│   │   ├── user_handler.go      # User management (Admin)
│   │   ├── media_handler.go     # S3 presigned URL workflow
│   │   ├── inspection_handler.go # Inspection CRUD
│   │   ├── sync_handler.go      # Batch upload (mobile)
│   │   ├── asset_handler.go     # Asset management
│   │   ├── template_handler.go  # Inspection templates
│   │   ├── dashboard_handler.go # Analytics
│   │   ├── alert_handler.go     # SLA alerts & notifications
│   │   ├── export_handler.go    # Compliance exports
│   │   ├── trust_handler.go     # Trust & intelligence layer
│   │   └── *_test.go            # Unit tests
│   ├── middleware/
│   │   ├── ratelimit.go         # Token bucket rate limiter
│   │   └── validation.go        # Schema-driven request validation
│   ├── metrics/
│   │   └── metrics.go           # Prometheus-compatible metrics
│   └── pagination/
│       └── cursor.go            # Cursor-based pagination helpers
├── migrations/
│   ├── 001_initial_schema.*.sql
│   ├── 002_templates_and_reporting.*.sql
│   ├── 003_user_management_and_media.*.sql
│   ├── 004_alerts_and_exports.*.sql
│   └── 005_trust_and_intelligence.*.sql
├── mobile/lib/
│   ├── data/database/           # Drift schema + DAO
│   ├── data/models/             # DTOs
│   ├── services/                # SyncManager, ApiClient
│   └── features/inspection/     # Riverpod controller
├── Dockerfile
├── docker-compose.yml
└── go.mod
```

## API Endpoints (v1)

All endpoints prefixed with `/v1/`. Legacy routes without prefix maintained for backward compatibility.

### Authentication
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/health` | No | Health check |
| GET | `/metrics` | No | Prometheus metrics |
| POST | `/v1/auth/login` | No | Login with email/password (rate limited) |
| POST | `/v1/auth/refresh` | Yes | Refresh JWT token |

### Users (Admin Only)
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/v1/users` | Admin | List all users |
| POST | `/v1/users` | Admin | Create new user |
| GET | `/v1/users/{id}` | Admin | Get user details |
| PATCH | `/v1/users/{id}` | Admin | Update user |
| DELETE | `/v1/users/{id}` | Admin | Deactivate user (soft delete) |
| POST | `/v1/users/password-reset/request` | No | Request password reset |
| POST | `/v1/users/password-reset/confirm` | No | Confirm password reset |

### Media (Photo Evidence)
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| POST | `/v1/media/presign` | Yes | Get presigned S3 upload URL |
| POST | `/v1/media/confirm` | Yes | Confirm upload completed |
| GET | `/v1/inspections/{id}/media` | Yes | List media for inspection |

### Sync
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| POST | `/sync` | Yes | Batch upload inspections (idempotent) |

### Assets
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/assets` | Yes | List all assets (paginated) |
| GET | `/assets/{id}` | Yes | Get single asset |
| POST | `/assets` | Admin | Create new asset |
| PUT | `/assets/{id}` | Admin | Update asset |
| DELETE | `/assets/{id}` | Admin | Soft-delete asset |

### Templates
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/templates` | Yes | List templates (filter by status) |
| GET | `/templates/{id}` | Yes | Get template with checklist items |
| POST | `/templates` | Admin | Create template with items |
| POST | `/templates/{id}/activate` | Admin | Activate template (DRAFT → ACTIVE) |
| POST | `/templates/{id}/archive` | Admin | Archive template (ACTIVE → ARCHIVED) |

### Inspections
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/inspections` | Yes | List inspections (own for technicians, all for admins) |
| GET | `/inspections/{id}` | Yes | Get inspection with items |
| GET | `/assets/{id}/inspections` | Yes | Get inspections for an asset |

### Dashboard
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/dashboard/stats` | Admin | Overall system statistics |
| GET | `/dashboard/assets` | Admin | Asset health overview |
| GET | `/dashboard/technicians` | Admin | Technician performance metrics |
| GET | `/dashboard/overdue` | Admin | SLA violations (overdue inspections) |
| GET | `/dashboard/inspections` | Admin | Inspection list with filters |
| GET | `/dashboard/me` | Yes | Personal stats (any user) |

### Alerts (Admin Only)
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/v1/alerts/sla-violations` | Admin | List current SLA violations |
| POST | `/v1/alerts/trigger` | Admin | Manually trigger alert notifications |
| GET | `/v1/alerts/subscriptions` | Admin | List alert subscriptions |
| POST | `/v1/alerts/subscriptions` | Admin | Create alert subscription |
| DELETE | `/v1/alerts/subscriptions/{id}` | Admin | Delete subscription (soft) |

### Exports (Admin Only)
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/v1/exports/inspections.csv` | Admin | Export inspections as CSV |
| GET | `/v1/exports/inspections.json` | Admin | Export inspections as JSON |
| GET | `/v1/exports/assets.csv` | Admin | Export assets as CSV |
| GET | `/v1/exports/audit.csv` | Admin | Export audit log as CSV |

### Trust & Intelligence (Admin Only)
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/v1/trust/executive-summary` | Admin | High-level trust overview |
| POST | `/v1/trust/verify/{id}` | Admin | Verify inspection integrity |
| GET | `/v1/trust/technicians` | Admin | List technician trust scores |
| POST | `/v1/trust/technicians/{id}/calculate` | Admin | Recalculate trust score |
| GET | `/v1/trust/assets/risk` | Admin | List asset risk scores |
| POST | `/v1/trust/assets/{id}/calculate` | Admin | Recalculate asset risk |
| GET | `/v1/trust/anomalies` | Admin | List suspicious activity |
| POST | `/v1/trust/analyze-sync` | Admin | Analyze sync patterns |
| GET | `/v1/trust/devices` | Admin | List registered devices |
| PATCH | `/v1/trust/devices/{id}/trust` | Admin | Update device trust status |

## Database Schema

### Enums
- `inspection_status`: DRAFT → COMPLETED → SYNCED
- `criticality_level`: LOW, MEDIUM, HIGH, CRITICAL
- `user_role`: ADMIN, TECHNICIAN

### Tables
- `users`: Authentication and authorization
- `assets`: Physical equipment being inspected (with SLA tracking)
- `inspections`: Core inspection records (RLS enabled, hash chaining)
- `inspection_items`: Checklist items within inspections
- `inspection_templates`: Reusable inspection checklists (versioned)
- `template_items`: Checklist items within templates
- `inspection_media`: Photos, signatures, documents (with GPS + hash)
- `audit_log`: Immutable audit trail (triggers prevent modification)
- `alert_subscriptions`: Notification subscriptions by type/channel
- `export_log`: Compliance tracking for data exports
- `tenants`: Multi-tenant organization support
- `device_registrations`: Client device fingerprinting and trust
- `sync_patterns`: Daily sync behavior for anomaly detection
- `technician_trust_scores`: Reliability index per technician
- `asset_risk_scores`: Predictive risk assessment per asset

### Views (Dashboard)
- `v_asset_health`: Asset inspection status and health metrics
- `v_technician_performance`: Technician productivity metrics
- `v_inspection_summary`: Detailed inspection data for reports
- `v_overdue_inspections`: SLA violations (assets needing inspection)
- `v_high_risk_assets`: Assets with elevated risk scores
- `v_suspicious_activity`: Flagged sync patterns
- `v_technician_trust_leaderboard`: Trust score rankings

## Quick Start

```bash
# Clone and navigate
cd field-asset-inspection

# Start all services
docker-compose up -d

# Run migrations (auto-runs on startup)
docker-compose up migrator

# Seed test data
Get-Content scripts/seed.sql | docker exec -i fai-postgres psql -U postgres -d inspections

# Test login
curl -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email": "admin@test.com", "password": "test123"}'
```

## Running Tests

```bash
# Unit tests (Go)
docker run --rm -v "${PWD}:/app" -w /app golang:1.22-alpine sh -c "go mod tidy && go test -v ./internal/..."

# Integration tests (PowerShell)
powershell -ExecutionPolicy Bypass -File scripts/test_api.ps1
```

## Security Features

- **JWT Authentication**: HS256 signed tokens with configurable expiration
- **Password Hashing**: bcrypt with default cost
- **RLS Enforcement**: Database-level access control
- **Non-root Container**: Distroless base image with nonroot user
- **Read-only Filesystem**: Container runs with read_only: true
- **Capability Dropping**: All Linux capabilities dropped
- **No New Privileges**: seccomp profile enforced

## Configuration

Environment variables (see `.env.example`):

| Variable | Description | Default |
|----------|-------------|---------|
| `PORT` | API server port | 8080 |
| `DATABASE_URL` | PostgreSQL connection string | - |
| `JWT_SECRET` | Secret for signing JWTs | - |
| `POSTGRES_USER` | Database user | postgres |
| `POSTGRES_PASSWORD` | Database password | - |
| `POSTGRES_DB` | Database name | inspections |
| `S3_BUCKET` | S3 bucket for media | field-inspection-media |
| `AWS_REGION` | AWS region | us-east-1 |
| `S3_ENDPOINT` | Custom S3 endpoint (MinIO) | - |
| `RATE_LIMIT_RPS` | Requests per second | 10 |
| `RATE_LIMIT_BURST` | Burst size | 20 |
| `RATE_LIMIT_BLOCK_DURATION` | Block duration | 1m |
| `LOGIN_MAX_ATTEMPTS` | Max login failures | 5 |
| `LOGIN_LOCKOUT_DURATION` | Initial lockout | 1m |
| `LOGIN_MAX_LOCKOUT` | Maximum lockout | 30m |
| `ALERT_WEBHOOK_URL` | Webhook URL for alerts | - |
| `ALERT_EMAIL_ENDPOINT` | Email service endpoint | - |
| `ALERT_EMAIL_API_KEY` | Email service API key | - |
| `ALERT_FROM_EMAIL` | From address for alerts | alerts@field-inspection.local |

## Mobile App Setup

```bash
cd mobile
flutter pub get
flutter pub run build_runner build  # Generate Drift code
flutter run
```

## License

MIT

---

## System Differentiators

| Traditional Systems | This System |
|---------------------|-------------|
| Trust the client | Verify everything |
| Store data | Prove integrity |
| Report violations | Predict failures |
| Track technicians | Score reliability |
| Export reports | Audit everything |

**Built for**: hostile networks, untrusted clients, regulatory scrutiny, and scale.

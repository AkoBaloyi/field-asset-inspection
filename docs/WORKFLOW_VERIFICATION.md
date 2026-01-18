# Himpela Workflow Verification Report

## System Overview

The Himpela Trust-Centric Field Operations Platform implements a complete end-to-end workflow system with strict role separation, audit trails, and integrity verification.

## Core Roles & Authority Boundaries

### 1. Issue Reporter (INTAKE)
- **Can**: Create problem tickets, attach evidence
- **Cannot**: Assign work, edit after submission, modify inspection results
- **Verification**: Tickets are immutable after creation, evidence hashes stored

### 2. Dispatcher / Operations Coordinator
- **Can**: Review tickets, validate legitimacy, set priority/SLA, assign to technicians
- **Cannot**: Modify inspection results, approve work
- **Verification**: All assignments logged with reason, SLA clock starts at assignment

### 3. Technician
- **Can**: View assigned jobs only, perform inspections, upload photos/videos, submit inspections
- **Cannot**: See dispatcher notes, approve own work, close jobs, edit after submission
- **Verification**: Submission locks inspection permanently, minimum 3 photos required

### 4. Engineer / Supervisor
- **Can**: Review inspections, validate correctness, request rework, approve/reject, add notes
- **Cannot**: Alter raw inspection data, close jobs directly
- **Verification**: Reviews are final and immutable, cannot edit technician evidence

### 5. Admin / Compliance
- **Can**: View everything, export records, review audit trails, monitor trust/anomaly signals
- **Verification**: Full audit trail access, system integrity checks

## Workflow Phases

### Phase 1: Problem Intake
```
POST /v1/tickets
```
- Tickets created with unique trace ID (TKT-YYYY-NNNNNN)
- Evidence hash (SHA-256) stored for integrity
- Immutable after creation
- Status: OPEN

### Phase 2: Triage & Assignment
```
POST /v1/tickets/{id}/triage
POST /v1/tickets/{id}/assign
```
- Dispatcher validates and sets priority (1-5)
- SLA deadline calculated from assignment time
- Internal notes NOT visible to technician
- Status: OPEN → TRIAGED → ASSIGNED

### Phase 3: Technician Execution
```
GET /v1/my-work
POST /v1/work-orders/{id}/start
POST /v1/work-orders/{id}/submit
```
- Technician sees only assigned work
- GPS validation required
- Minimum 3 photos per inspection
- Submission is FINAL and immutable
- Status: ASSIGNED → IN_PROGRESS → PENDING_REVIEW

### Phase 4: Engineering Verification
```
GET /v1/reviews/pending
POST /v1/work-orders/{id}/review
```
- Engineer reviews completeness, photo quality, measurements
- Decisions: APPROVED, REWORK_REQUIRED, ESCALATED
- Cannot modify raw inspection data
- Rework preserves history
- Status: PENDING_REVIEW → APPROVED/REWORK

### Phase 5: Closure & Trust Scoring
```
POST /v1/tickets/{id}/close
```
- Only approved tickets can be closed
- SLA compliance calculated
- Technician trust score updated
- Asset risk score recalculated
- PDF report generated with hash proof
- Status: APPROVED → CLOSED

## Verification Checklist

| Check | Status | Endpoint |
|-------|--------|----------|
| Every role sees only what they should | ✅ | RLS + API filters |
| No one can approve their own work | ✅ | Self-approval check |
| All state transitions logged | ✅ | ticket_state_transitions |
| Photos appear in UI, PDF, audit trail | ✅ | inspection_items.photo_url |
| Rework loops are traceable | ✅ | rework_history table |
| Trust scores change only after approval | ✅ | job_closures trigger |
| Engineers cannot edit technician evidence | ✅ | Separate tables |
| Dispatchers cannot alter inspections | ✅ | Role checks |

## Failure Conditions (System Flags)

The system automatically detects and reports:

1. **Technician closes job** - Blocked by role check
2. **Engineer edits raw inspection data** - Audit log monitoring
3. **Dispatcher changes inspection content** - Role-based access
4. **Images disappear or mismatch** - Hash verification
5. **SLA clock starts at wrong phase** - Transition validation
6. **Hash verification fails** - Integrity check endpoint
7. **Rework does not preserve history** - rework_history table

## API Endpoints

### Tickets (Intake)
- `POST /v1/tickets` - Create ticket
- `GET /v1/tickets` - List tickets
- `GET /v1/tickets/{id}` - Get ticket details
- `GET /v1/tickets/{id}/timeline` - Full lifecycle timeline
- `GET /v1/tickets/{id}/reviews` - All reviews for ticket

### Dispatcher Operations
- `POST /v1/tickets/{id}/triage` - Triage ticket
- `POST /v1/tickets/{id}/assign` - Assign to technician
- `POST /v1/tickets/{id}/close` - Close approved ticket

### Technician Operations
- `GET /v1/my-work` - View assigned work
- `POST /v1/work-orders/{id}/start` - Start work
- `POST /v1/work-orders/{id}/submit` - Submit inspection

### Engineering Reviews
- `GET /v1/reviews/pending` - View pending reviews
- `POST /v1/work-orders/{id}/review` - Submit review

### System Verification
- `GET /v1/system/verify` - Integrity verification

## Database Schema

### Core Tables
- `problem_tickets` - Intake records (immutable)
- `ticket_assignments` - Dispatcher decisions
- `work_orders` - Links tickets to inspections
- `engineering_reviews` - Verification records (immutable)
- `rework_history` - Preserves all iterations
- `ticket_state_transitions` - Full audit trail
- `job_closures` - Final closure records

### Trust Tables
- `technician_trust_scores` - Trust metrics
- `asset_risk_scores` - Risk assessment

## Running the Simulation

```powershell
cd field-asset-inspection
.\scripts\simulate_workflow.ps1
```

This script demonstrates:
1. Creating 3 problem tickets from different sources
2. Dispatcher triage and assignment
3. Technician work execution
4. Engineering review and approval
5. Job closure with trust score updates
6. Full lifecycle timeline verification
7. System integrity check

## Trust Score Calculation

Trust scores are calculated based on:
- **Consistency** (25%): Inspection frequency variance
- **Completeness** (25%): Notes and data quality
- **Timeliness** (25%): Completion rate
- **Accuracy** (25%): Inverse of flagged ratio

Tiers:
- EXCELLENT: 80-100
- GOOD: 60-79
- FAIR: 40-59
- NEEDS_IMPROVEMENT: 0-39

## Compliance & Audit

All actions are logged to `audit_log` table with:
- Timestamp
- Actor ID and role
- Action type
- Resource type and ID
- Old/new values
- IP address
- Correlation ID

Export endpoints:
- `GET /v1/exports/audit.csv` - Audit log export
- `GET /v1/exports/inspections.csv` - Inspection records
- `GET /v1/exports/assets.csv` - Asset inventory

# Himpela — Quick Start Guide

> "Himpela" (Xitsonga): "Is it true?" — Enterprise Inspection Intelligence

## Prerequisites
- Docker Desktop installed and running
- PowerShell (Windows)

## Step 1: Start the Backend

Open PowerShell in the `field-asset-inspection` folder and run:

```powershell
# Start all services (PostgreSQL + API)
docker-compose up -d

# Wait for services to be ready (about 30 seconds)
# Check if API is running:
curl http://localhost:8080/health
```

Or use the startup script:
```powershell
.\scripts\start_dev.ps1
```

## Step 2: Seed Test Data

```powershell
# Load test users and assets
Get-Content .\scripts\seed_full.sql | docker exec -i fai-postgres psql -U postgres -d inspections
```

## Step 3: Test the Application

### Option A: Himpela Web UI (Recommended)
1. Open `web-test-ui/index.html` in your browser
2. Click "Login" (default: admin@test.com / test123)
3. Explore: Dashboard, Job Queue, Assets, Trust Scores, Anomalies, Risk, SLA, Reports, Audit Log

### Option B: PowerShell
```powershell
# Login
$response = Invoke-RestMethod -Uri "http://localhost:8080/v1/auth/login" -Method Post -ContentType "application/json" -Body '{"email":"admin@test.com","password":"test123"}'
$token = $response.token

# Get assets
Invoke-RestMethod -Uri "http://localhost:8080/v1/assets" -Headers @{Authorization="Bearer $token"}

# Get inspections
Invoke-RestMethod -Uri "http://localhost:8080/v1/inspections" -Headers @{Authorization="Bearer $token"}

# Get trust scores (admin only)
Invoke-RestMethod -Uri "http://localhost:8080/v1/trust/technicians" -Headers @{Authorization="Bearer $token"}

# Get executive summary (admin only)
Invoke-RestMethod -Uri "http://localhost:8080/v1/trust/executive-summary" -Headers @{Authorization="Bearer $token"}
```

### Option C: curl
```bash
# Login
curl -X POST http://localhost:8080/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@test.com","password":"test123"}'

# Use the token from response
TOKEN="your-token-here"

# Get assets
curl http://localhost:8080/v1/assets -H "Authorization: Bearer $TOKEN"
```

## Test Credentials

| Email | Password | Role |
|-------|----------|------|
| admin@test.com | test123 | ADMIN |
| alice@test.com | test123 | TECHNICIAN |
| bob@test.com | test123 | TECHNICIAN |
| charlie@test.com | test123 | TECHNICIAN |

## Available Endpoints

### Public
- `GET /health` - Health check
- `GET /metrics` - Prometheus metrics
- `POST /v1/auth/login` - Login

### Authenticated (Any Role)
- `GET /v1/assets` - List assets
- `GET /v1/inspections` - List inspections
- `GET /v1/templates` - List templates
- `GET /v1/dashboard/me` - Personal stats

### Admin Only
- `GET /v1/users` - List users
- `GET /v1/dashboard/stats` - System stats
- `GET /v1/trust/technicians` - Trust scores
- `GET /v1/trust/anomalies` - Suspicious activity
- `GET /v1/trust/assets/risk` - Asset risk scores
- `GET /v1/trust/executive-summary` - Executive overview
- `GET /v1/exports/inspections.csv` - Export data

## Run E2E Test Scenarios

```powershell
.\tests\e2e\run_scenarios.ps1
```

## Flutter Mobile App

If you have Flutter installed:
```bash
cd mobile
flutter pub get
flutter run -d chrome --dart-define=API_BASE_URL=http://localhost:8080
```

## Troubleshooting

### API not responding
```powershell
# Check container status
docker-compose ps

# View API logs
docker-compose logs -f api

# Restart services
docker-compose restart
```

### Database issues
```powershell
# Reset everything
docker-compose down -v
Remove-Item -Recurse -Force .\pgdata
docker-compose up -d
```

### View database directly
```powershell
docker exec -it fai-postgres psql -U postgres -d inspections

# Useful queries:
SELECT * FROM users;
SELECT * FROM assets;
SELECT * FROM inspections;
SELECT * FROM technician_trust_scores;
```

## Stop Services

```powershell
docker-compose down      # Stop containers
docker-compose down -v   # Stop and remove data
```

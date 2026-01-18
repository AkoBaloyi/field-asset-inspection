# ============================================================================
# Development Environment Startup Script
# Field Asset Inspection System
# ============================================================================

param(
    [switch]$Reset,      # Reset database and start fresh
    [switch]$SeedOnly,   # Only seed data, don't start services
    [switch]$NoSeed      # Start without seeding
)

$ErrorActionPreference = "Stop"
$ProjectRoot = Split-Path -Parent $PSScriptRoot

Write-Host "`n========================================" -ForegroundColor Cyan
Write-Host "  Field Asset Inspection - Dev Setup" -ForegroundColor Cyan
Write-Host "========================================`n" -ForegroundColor Cyan

# Navigate to project root
Set-Location $ProjectRoot

# ============================================================================
# STEP 1: Check Docker
# ============================================================================

Write-Host "[1/5] Checking Docker..." -ForegroundColor Yellow

try {
    docker --version | Out-Null
    Write-Host "  ✓ Docker is available" -ForegroundColor Green
} catch {
    Write-Host "  ✗ Docker not found. Please install Docker Desktop." -ForegroundColor Red
    exit 1
}

# ============================================================================
# STEP 2: Reset if requested
# ============================================================================

if ($Reset) {
    Write-Host "`n[2/5] Resetting environment..." -ForegroundColor Yellow
    
    Write-Host "  → Stopping containers..."
    docker-compose down -v 2>$null
    
    Write-Host "  → Removing database volume..."
    if (Test-Path "./pgdata") {
        Remove-Item -Recurse -Force "./pgdata"
    }
    
    Write-Host "  ✓ Environment reset" -ForegroundColor Green
} else {
    Write-Host "`n[2/5] Skipping reset (use -Reset to reset)" -ForegroundColor Gray
}

# ============================================================================
# STEP 3: Start services
# ============================================================================

if (-not $SeedOnly) {
    Write-Host "`n[3/5] Starting services..." -ForegroundColor Yellow
    
    Write-Host "  → Starting PostgreSQL..."
    docker-compose up -d postgres
    
    Write-Host "  → Waiting for PostgreSQL to be healthy..."
    $attempts = 0
    $maxAttempts = 30
    while ($attempts -lt $maxAttempts) {
        $health = docker inspect --format='{{.State.Health.Status}}' fai-postgres 2>$null
        if ($health -eq "healthy") {
            break
        }
        Start-Sleep -Seconds 1
        $attempts++
        Write-Host "    Waiting... ($attempts/$maxAttempts)" -NoNewline
        Write-Host "`r" -NoNewline
    }
    
    if ($attempts -ge $maxAttempts) {
        Write-Host "  ✗ PostgreSQL failed to start" -ForegroundColor Red
        exit 1
    }
    Write-Host "  ✓ PostgreSQL is healthy" -ForegroundColor Green
    
    Write-Host "  → Running migrations..."
    docker-compose up migrator
    Write-Host "  ✓ Migrations complete" -ForegroundColor Green
    
    Write-Host "  → Starting API server..."
    docker-compose up -d api
    
    # Wait for API to be ready
    Start-Sleep -Seconds 3
    Write-Host "  ✓ API server started" -ForegroundColor Green
}

# ============================================================================
# STEP 4: Seed data
# ============================================================================

if (-not $NoSeed) {
    Write-Host "`n[4/5] Seeding test data..." -ForegroundColor Yellow
    
    $seedFile = "./scripts/seed_full.sql"
    if (Test-Path $seedFile) {
        Get-Content $seedFile | docker exec -i fai-postgres psql -U postgres -d inspections
        Write-Host "  ✓ Test data seeded" -ForegroundColor Green
    } else {
        Write-Host "  ⚠ Seed file not found: $seedFile" -ForegroundColor Yellow
    }
} else {
    Write-Host "`n[4/5] Skipping seed (use without -NoSeed to seed)" -ForegroundColor Gray
}

# ============================================================================
# STEP 5: Verify
# ============================================================================

Write-Host "`n[5/5] Verifying services..." -ForegroundColor Yellow

try {
    $health = Invoke-RestMethod -Uri "http://localhost:8080/health" -Method Get
    Write-Host "  ✓ API is responding: $($health.status)" -ForegroundColor Green
} catch {
    Write-Host "  ⚠ API not responding yet (may still be starting)" -ForegroundColor Yellow
}

# ============================================================================
# SUMMARY
# ============================================================================

Write-Host "`n========================================" -ForegroundColor Cyan
Write-Host "  Setup Complete!" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan

Write-Host "`nServices:" -ForegroundColor White
Write-Host "  • API:        http://localhost:8080" -ForegroundColor Gray
Write-Host "  • Health:     http://localhost:8080/health" -ForegroundColor Gray
Write-Host "  • Metrics:    http://localhost:8080/metrics" -ForegroundColor Gray
Write-Host "  • PostgreSQL: localhost:5432" -ForegroundColor Gray

Write-Host "`nTest Credentials:" -ForegroundColor White
Write-Host "  • Admin:      admin@test.com / test123" -ForegroundColor Gray
Write-Host "  • Technician: alice@test.com / test123" -ForegroundColor Gray
Write-Host "  • Technician: bob@test.com / test123" -ForegroundColor Gray
Write-Host "  • Technician: charlie@test.com / test123" -ForegroundColor Gray

Write-Host "`nQuick Test:" -ForegroundColor White
Write-Host '  curl -X POST http://localhost:8080/v1/auth/login -H "Content-Type: application/json" -d "{\"email\":\"admin@test.com\",\"password\":\"test123\"}"' -ForegroundColor Gray

Write-Host "`nFlutter App:" -ForegroundColor White
Write-Host "  cd mobile" -ForegroundColor Gray
Write-Host "  flutter pub get" -ForegroundColor Gray
Write-Host "  flutter run -d chrome --dart-define=API_BASE_URL=http://localhost:8080" -ForegroundColor Gray

Write-Host "`nUseful Commands:" -ForegroundColor White
Write-Host "  docker-compose logs -f api     # View API logs" -ForegroundColor Gray
Write-Host "  docker-compose down            # Stop services" -ForegroundColor Gray
Write-Host "  docker-compose down -v         # Stop and remove data" -ForegroundColor Gray

Write-Host ""

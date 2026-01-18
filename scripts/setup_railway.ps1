# ============================================================================
# Railway Database Setup Script
# ============================================================================
# This script runs all migrations and seeds test data for Railway deployment
# ============================================================================

Write-Host "🚂 Railway Database Setup" -ForegroundColor Cyan
Write-Host "================================" -ForegroundColor Cyan
Write-Host ""

# Get DATABASE_URL from Railway
Write-Host "📋 Getting DATABASE_URL from Railway..." -ForegroundColor Yellow

# Run railway variables and capture output
$varsOutput = railway variables 2>&1 | Out-String

# Extract DATABASE_URL using regex
if ($varsOutput -match 'DATABASE_URL\s*=\s*(.+)') {
    $dbUrl = $matches[1].Trim()
    Write-Host "✅ Got DATABASE_URL" -ForegroundColor Green
} else {
    Write-Host "❌ Could not get DATABASE_URL from Railway" -ForegroundColor Red
    Write-Host ""
    Write-Host "Please run manually:" -ForegroundColor Yellow
    Write-Host "  railway variables" -ForegroundColor Cyan
    Write-Host ""
    Write-Host "Then copy the DATABASE_URL and run:" -ForegroundColor Yellow
    Write-Host '  $env:DATABASE_URL = "your-database-url-here"' -ForegroundColor Cyan
    Write-Host "  migrate -path ./migrations -database `$env:DATABASE_URL up" -ForegroundColor Cyan
    exit 1
}

Write-Host ""

# Check if migrate CLI is installed
Write-Host "🔍 Checking for migrate CLI..." -ForegroundColor Yellow
$migrateExists = Get-Command migrate -ErrorAction SilentlyContinue

if (-not $migrateExists) {
    Write-Host "❌ migrate CLI not found" -ForegroundColor Red
    Write-Host ""
    Write-Host "Install it with:" -ForegroundColor Yellow
    Write-Host "  go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest" -ForegroundColor Cyan
    Write-Host ""
    Write-Host "Or download from: https://github.com/golang-migrate/migrate/releases" -ForegroundColor Cyan
    exit 1
}

Write-Host "✅ migrate CLI found" -ForegroundColor Green
Write-Host ""

# Run migrations
Write-Host "🔄 Running migrations..." -ForegroundColor Yellow
$env:DATABASE_URL = $dbUrl
migrate -path ./migrations -database $dbUrl up

if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Migration failed" -ForegroundColor Red
    exit 1
}

Write-Host "✅ Migrations complete" -ForegroundColor Green
Write-Host ""

# Seed test data
Write-Host "🌱 Seeding test data..." -ForegroundColor Yellow

# Create seed file for Railway
$seedSql = @"
-- Create admin user (password: test123)
INSERT INTO users (id, email, password_hash, name, role, is_active, created_at, updated_at)
VALUES (
    gen_random_uuid(),
    'admin@test.com',
    '\$2a\$10\$N9qo8uLOickgx2ZMRZoMyeQpYvWwR1ltJxVXqWxlW5Q1iDQhSjOaq',
    'Admin User',
    'ADMIN',
    true,
    NOW(),
    NOW()
) ON CONFLICT (email) DO NOTHING;

-- Create test technician (password: test123)
INSERT INTO users (id, email, password_hash, name, role, is_active, created_at, updated_at)
VALUES (
    gen_random_uuid(),
    'tech@test.com',
    '\$2a\$10\$N9qo8uLOickgx2ZMRZoMyeQpYvWwR1ltJxVXqWxlW5Q1iDQhSjOaq',
    'Test Technician',
    'TECHNICIAN',
    true,
    NOW(),
    NOW()
) ON CONFLICT (email) DO NOTHING;

-- Create sample assets
INSERT INTO assets (id, serial_number, name, location_lat, location_lng, criticality, is_active, created_at, updated_at)
VALUES 
    (gen_random_uuid(), 'PUMP-001', 'Main Water Pump', 40.7128, -74.0060, 'HIGH', true, NOW(), NOW()),
    (gen_random_uuid(), 'VALVE-042', 'Control Valve 42', 40.7580, -73.9855, 'MEDIUM', true, NOW(), NOW()),
    (gen_random_uuid(), 'TANK-003', 'Storage Tank 3', 40.7489, -73.9680, 'CRITICAL', true, NOW(), NOW())
ON CONFLICT (serial_number) DO NOTHING;

SELECT 'Setup complete!' as status;
SELECT 'Users:' as info, count(*) as count FROM users;
SELECT 'Assets:' as info, count(*) as count FROM assets;
"@

# Save to temp file
$tempSeedFile = [System.IO.Path]::GetTempFileName() + ".sql"
$seedSql | Out-File -FilePath $tempSeedFile -Encoding UTF8

# Run seed via Railway CLI
railway run psql $dbUrl -f $tempSeedFile

if ($LASTEXITCODE -ne 0) {
    Write-Host "⚠️  Seeding may have failed (or data already exists)" -ForegroundColor Yellow
} else {
    Write-Host "✅ Test data seeded" -ForegroundColor Green
}

# Cleanup
Remove-Item $tempSeedFile -ErrorAction SilentlyContinue

Write-Host ""
Write-Host "================================" -ForegroundColor Cyan
Write-Host "✅ Setup Complete!" -ForegroundColor Green
Write-Host ""
Write-Host "🌐 Your app: https://field-asset-inspection-production.up.railway.app" -ForegroundColor Cyan
Write-Host ""
Write-Host "Test credentials:" -ForegroundColor Yellow
Write-Host "  Admin:      admin@test.com / test123" -ForegroundColor White
Write-Host "  Technician: tech@test.com / test123" -ForegroundColor White
Write-Host ""
Write-Host "Test the API:" -ForegroundColor Yellow
Write-Host "  curl https://field-asset-inspection-production.up.railway.app/health" -ForegroundColor White
Write-Host ""

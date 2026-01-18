# Run migrations on Railway database
Write-Host "🔄 Running migrations on Railway..." -ForegroundColor Cyan

# Get the DATABASE_URL
$dbUrl = "postgresql://postgres:jkokTpjaqOroHjXQcWJWOshTYGoSfxZM@postgres.railway.internal:5432/railway"

# Run migrations through Railway's network
Write-Host "Executing migrations via Railway run..." -ForegroundColor Yellow
railway run -- bash -c "migrate -path ./migrations -database `$DATABASE_URL up"

if ($LASTEXITCODE -eq 0) {
    Write-Host "✅ Migrations complete!" -ForegroundColor Green
} else {
    Write-Host "❌ Migration failed" -ForegroundColor Red
    exit 1
}

# Seed data
Write-Host ""
Write-Host "🌱 Seeding test data..." -ForegroundColor Cyan
$seedSql = @'
INSERT INTO users (id, email, password_hash, name, role, is_active, created_at, updated_at)
VALUES (
    gen_random_uuid(),
    'admin@test.com',
    '$2a$10$N9qo8uLOickgx2ZMRZoMyeQpYvWwR1ltJxVXqWxlW5Q1iDQhSjOaq',
    'Admin User',
    'ADMIN',
    true,
    NOW(),
    NOW()
) ON CONFLICT (email) DO NOTHING;

INSERT INTO users (id, email, password_hash, name, role, is_active, created_at, updated_at)
VALUES (
    gen_random_uuid(),
    'tech@test.com',
    '$2a$10$N9qo8uLOickgx2ZMRZoMyeQpYvWwR1ltJxVXqWxlW5Q1iDQhSjOaq',
    'Test Technician',
    'TECHNICIAN',
    true,
    NOW(),
    NOW()
) ON CONFLICT (email) DO NOTHING;

INSERT INTO assets (id, serial_number, name, location_lat, location_lng, criticality, is_active, created_at, updated_at)
VALUES 
    (gen_random_uuid(), 'PUMP-001', 'Main Water Pump', 40.7128, -74.0060, 'HIGH', true, NOW(), NOW()),
    (gen_random_uuid(), 'VALVE-042', 'Control Valve 42', 40.7580, -73.9855, 'MEDIUM', true, NOW(), NOW()),
    (gen_random_uuid(), 'TANK-003', 'Storage Tank 3', 40.7489, -73.9680, 'CRITICAL', true, NOW(), NOW())
ON CONFLICT (serial_number) DO NOTHING;
'@

# Save to temp file
$tempFile = [System.IO.Path]::GetTempFileName() + ".sql"
$seedSql | Out-File -FilePath $tempFile -Encoding UTF8 -NoNewline

# Run seed via Railway
railway run -- bash -c "psql `$DATABASE_URL < $tempFile"

Remove-Item $tempFile -ErrorAction SilentlyContinue

Write-Host "✅ Setup complete!" -ForegroundColor Green
Write-Host ""
Write-Host "Test your API:" -ForegroundColor Yellow
Write-Host "  https://field-asset-inspection-production.up.railway.app/health" -ForegroundColor White

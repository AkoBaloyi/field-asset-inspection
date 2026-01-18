# Railway Setup Guide

Your app is deployed at: **https://field-asset-inspection-production.up.railway.app**

Now you need to run migrations and seed test data.

## Step 1: Get DATABASE_URL

```powershell
railway variables
```

Copy the `DATABASE_URL` value (it looks like `postgresql://postgres:...@...railway.app:5432/railway`)

## Step 2: Run Migrations

```powershell
# Set the DATABASE_URL
$env:DATABASE_URL = "paste-your-database-url-here"

# Run migrations
migrate -path ./migrations -database $env:DATABASE_URL up
```

If you don't have `migrate` CLI installed:
```powershell
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
```

## Step 3: Seed Test Data

Connect to the database:
```powershell
railway connect postgres
```

Then paste this SQL:
```sql
-- Create admin user (password: test123)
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

-- Create test technician (password: test123)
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

-- Create sample assets
INSERT INTO assets (id, serial_number, name, location_lat, location_lng, criticality, is_active, created_at, updated_at)
VALUES 
    (gen_random_uuid(), 'PUMP-001', 'Main Water Pump', 40.7128, -74.0060, 'HIGH', true, NOW(), NOW()),
    (gen_random_uuid(), 'VALVE-042', 'Control Valve 42', 40.7580, -73.9855, 'MEDIUM', true, NOW(), NOW()),
    (gen_random_uuid(), 'TANK-003', 'Storage Tank 3', 40.7489, -73.9680, 'CRITICAL', true, NOW(), NOW())
ON CONFLICT (serial_number) DO NOTHING;

-- Verify
SELECT 'Users:' as info, count(*) as count FROM users;
SELECT 'Assets:' as info, count(*) as count FROM assets;
```

Type `\q` to exit psql.

## Step 4: Test Your API

```powershell
# Health check
curl https://field-asset-inspection-production.up.railway.app/health

# Login test
curl -X POST https://field-asset-inspection-production.up.railway.app/v1/auth/login -H "Content-Type: application/json" -d '{\"email\":\"admin@test.com\",\"password\":\"test123\"}'
```

## Test Credentials

- **Admin**: admin@test.com / test123
- **Technician**: tech@test.com / test123

## Done!

Your app is now live and ready for testing! 🎉

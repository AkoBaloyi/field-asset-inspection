# Railway Setup - Final Steps

Your app is **LIVE** at: https://field-asset-inspection-production.up.railway.app

The API is running and connected to the database, but we need to run migrations and seed data.

## Option 1: Use Railway Dashboard (Easiest)

1. Go to https://railway.com/project/974bdbd6-b718-4e1e-a364-e04cf9015f50
2. Click on your **Postgres** database service
3. Click **"Data"** tab
4. Click **"Query"** button
5. Copy and paste ALL the SQL from `scripts/seed_and_setup.sql`
6. Click **"Run"**

## Option 2: Use Railway CLI with Public Connection

1. Get the public DATABASE_URL:
```powershell
railway variables
```

2. Look for the DATABASE_URL and replace `postgres.railway.internal` with the public hostname (usually shown in the Postgres service settings)

3. Run migrations locally against the public URL:
```powershell
$env:DATABASE_URL = "postgresql://postgres:PASSWORD@containers-us-west-XXX.railway.app:PORT/railway"
.\migrate_tool.exe
```

## Option 3: Manual SQL Execution

Run this SQL in Railway's Query interface:

```sql
-- (Copy all content from scripts/seed_and_setup.sql)
```

## Verify Setup

Once complete, test the API:

```powershell
# Health check
Invoke-WebRequest -Uri "https://field-asset-inspection-production.up.railway.app/health" -UseBasicParsing

# Login test
Invoke-WebRequest -Uri "https://field-asset-inspection-production.up.railway.app/v1/auth/login" `
  -Method POST `
  -Headers @{"Content-Type"="application/json"} `
  -Body '{"email":"admin@test.com","password":"test123"}' `
  -UseBasicParsing
```

You should get a JWT token back!

## Test Credentials

- **Admin**: admin@test.com / test123
- **Technician**: tech@test.com / test123

## Next Steps

Once migrations are complete:
1. Share the URL with your testers
2. Use the web-test-ui to interact with the API
3. Test the mobile app against the live API

Your app is production-ready! 🎉

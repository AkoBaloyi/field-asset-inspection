# Free Deployment Options for Demo/Alpha Testing

No credit card required! Perfect for showing someone the app before committing.

## Option 1: Railway (Recommended - Fastest)

**Free tier:** $5/month credit, PostgreSQL included

### Steps:

1. **Go to Railway**: https://railway.app
2. **Sign up** with GitHub (free)
3. **Click "New Project"**
4. **Select "Deploy from GitHub repo"**
5. **Connect your repo** (or fork this one)
6. **Add PostgreSQL**: Click "New" → "Database" → "PostgreSQL"
7. **Set Variables**: Click on your service → Variables:
   - `JWT_SECRET`: (click Generate)
   - `PORT`: `8080`
   - `DATABASE_URL`: (auto-linked from PostgreSQL)
8. **Deploy!** Railway auto-deploys on push

**Your app will be live at:** `https://your-app.up.railway.app`

### Run Migrations (one-time):
```bash
# In Railway dashboard, open "Settings" → "Run Command":
migrate -path ./migrations -database $DATABASE_URL up
```

---

## Option 2: Render

**Free tier:** 750 hours/month, PostgreSQL free for 90 days

### Steps:

1. **Go to Render**: https://render.com
2. **Sign up** with GitHub
3. **New → PostgreSQL** (free tier)
   - Name: `fai-db`
   - Save the Internal Database URL
4. **New → Web Service**
   - Connect GitHub repo
   - Name: `field-asset-inspection`
   - Environment: Docker
   - Add environment variables:
     - `DATABASE_URL`: (paste from step 3)
     - `JWT_SECRET`: (generate random 32 chars)
     - `PORT`: `8080`
5. **Create Web Service**

**Your app will be live at:** `https://field-asset-inspection.onrender.com`

---

## Option 3: Fly.io

**Free tier:** 3 shared VMs, 3GB storage

### Steps:

```powershell
# Install Fly CLI
iwr https://fly.io/install.ps1 -useb | iex

# Login (creates free account)
fly auth signup

# Deploy
cd field-asset-inspection
fly launch

# Add PostgreSQL (free tier)
fly postgres create --name fai-db
fly postgres attach fai-db

# Set JWT secret
fly secrets set JWT_SECRET=your-32-char-secret-here

# Deploy
fly deploy
```

**Your app will be live at:** `https://field-asset-inspection.fly.dev`

---

## After Deployment: Seed Test Data

Once deployed, you need to add test users. Connect to your database and run:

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
);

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
);
```

## Test Your Deployment

```bash
# Health check
curl https://YOUR-APP-URL/health

# Login
curl -X POST https://YOUR-APP-URL/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@test.com","password":"test123"}'
```

## Share with Testers

Send them:
1. **URL**: `https://YOUR-APP-URL`
2. **Web UI**: Open `web-test-ui/index.html` locally, change API URL to your deployed URL
3. **Credentials**: admin@test.com / test123

---

## Cost Comparison

| Platform | Free Tier | After Free |
|----------|-----------|------------|
| Railway | $5/month credit | ~$5-10/month |
| Render | 750 hrs + 90 day DB | ~$7/month |
| Fly.io | 3 VMs + 3GB | ~$5/month |
| AWS | None | ~$42/month |

**Recommendation:** Start with Railway for the quickest demo, move to AWS when ready for production.

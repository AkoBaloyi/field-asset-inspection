# Himpela — Production Deployment Guide

This guide covers deploying the Field Asset Inspection system for alpha/production testing.

## Quick Deploy Options

### Option 1: Railway (Fastest - 5 minutes)

Railway provides instant PostgreSQL and container hosting with free tier.

1. **Create Railway Account**: https://railway.app

2. **Deploy via CLI**:
   ```bash
   npm install -g @railway/cli
   railway login
   railway init
   railway add --database postgresql
   railway up
   ```

3. **Set Environment Variables** in Railway dashboard:
   - `JWT_SECRET` - Generate with `openssl rand -base64 32`
   - `DATABASE_URL` - Auto-configured by Railway
   - `PORT` - Set to 8080

4. **Run Migrations**:
   ```bash
   railway run migrate -path ./migrations -database $DATABASE_URL up
   ```

### Option 2: Render (Easy - 10 minutes)

1. **Create Render Account**: https://render.com

2. **Create PostgreSQL Database**:
   - Dashboard → New → PostgreSQL
   - Note the Internal Database URL

3. **Create Web Service**:
   - Dashboard → New → Web Service
   - Connect your GitHub repo
   - Build Command: `go build -o server ./cmd/server`
   - Start Command: `./server`

4. **Set Environment Variables**:
   - `DATABASE_URL` - From PostgreSQL service
   - `JWT_SECRET` - Generate secure secret
   - `PORT` - 8080

### Option 3: Fly.io (10 minutes)

1. **Install Fly CLI**:
   ```bash
   # Windows (PowerShell)
   iwr https://fly.io/install.ps1 -useb | iex
   ```

2. **Deploy**:
   ```bash
   fly auth login
   fly launch
   fly postgres create
   fly postgres attach
   fly secrets set JWT_SECRET=$(openssl rand -base64 32)
   fly deploy
   ```


### Option 4: AWS (ECS + RDS) - Production Grade

Full AWS infrastructure with VPC, ECS Fargate, RDS, and ALB.

#### Prerequisites
1. **Install AWS CLI**: https://aws.amazon.com/cli/
2. **Install Docker Desktop**: https://docker.com/products/docker-desktop/
3. **Configure AWS**: `aws configure`

#### Quick Deploy (Automated)
```powershell
cd deploy/aws
.\deploy.ps1
```

This creates everything: VPC, subnets, security groups, RDS, ECS cluster, ALB.

#### Manual Steps

**Step 1: Create ECR Repository**
```powershell
aws ecr create-repository --repository-name field-asset-inspection --region us-east-1
```

**Step 2: Build and Push Image**
```powershell
# Get account ID
$AccountId = aws sts get-caller-identity --query Account --output text

# Login to ECR
aws ecr get-login-password --region us-east-1 | docker login --username AWS --password-stdin "$AccountId.dkr.ecr.us-east-1.amazonaws.com"

# Build and push
docker build -t field-asset-inspection .
docker tag field-asset-inspection:latest "$AccountId.dkr.ecr.us-east-1.amazonaws.com/field-asset-inspection:latest"
docker push "$AccountId.dkr.ecr.us-east-1.amazonaws.com/field-asset-inspection:latest"
```

**Step 3: Deploy CloudFormation**
```powershell
aws cloudformation create-stack `
  --stack-name fai-production `
  --template-body file://deploy/aws/cloudformation.yaml `
  --parameters `
    ParameterKey=DBPassword,ParameterValue=YourSecurePassword123 `
    ParameterKey=JWTSecret,ParameterValue=YourJWTSecretAtLeast32Characters `
    ParameterKey=ContainerImage,ParameterValue=$AccountId.dkr.ecr.us-east-1.amazonaws.com/field-asset-inspection:latest `
  --capabilities CAPABILITY_IAM `
  --region us-east-1
```

**Step 4: Wait for Deployment (~15 min)**
```powershell
aws cloudformation wait stack-create-complete --stack-name fai-production
```

**Step 5: Get API URL**
```powershell
aws cloudformation describe-stacks --stack-name fai-production --query "Stacks[0].Outputs"
```

**Step 6: Run Migrations**
```powershell
# Get RDS endpoint from outputs, then:
cd deploy/aws
.\run-migrations.ps1 -DBHost YOUR_RDS_ENDPOINT -DBPassword YourSecurePassword123
```

#### Estimated Cost: ~$42/month
- RDS db.t3.micro: $15
- ECS Fargate: $10
- ALB: $16
- Data transfer: $1

### Option 5: Azure Container Apps

```bash
# Login
az login

# Create resource group
az group create --name fai-rg --location eastus

# Create PostgreSQL
az postgres flexible-server create \
  --resource-group fai-rg \
  --name fai-postgres \
  --admin-user postgres \
  --admin-password YOUR_SECURE_PASSWORD \
  --sku-name Standard_B1ms

# Create Container App
az containerapp create \
  --name fai-api \
  --resource-group fai-rg \
  --image YOUR_ACR.azurecr.io/field-asset-inspection:latest \
  --target-port 8080 \
  --ingress external \
  --env-vars DATABASE_URL=secretref:dburl JWT_SECRET=secretref:jwt
```

## Running Migrations in Production

After deploying, run migrations against your production database:

```bash
# Using migrate CLI
migrate -path ./migrations -database "YOUR_DATABASE_URL" up

# Or via Docker
docker run --rm -v "$(pwd)/migrations:/migrations" migrate/migrate:v4.17.0 \
  -path /migrations \
  -database "YOUR_DATABASE_URL" \
  up
```

## Seeding Initial Data

For alpha testing, seed admin user and test data:

```sql
-- Create admin user (password: admin123)
INSERT INTO users (id, email, password_hash, name, role, is_active)
VALUES (
  gen_random_uuid(),
  'admin@yourcompany.com',
  '$2a$10$N9qo8uLOickgx2ZMRZoMy.MqrqQlPJmx2UtKVqcPe4Y7aR7UsKi/a',
  'Admin User',
  'ADMIN',
  true
);
```

## Health Checks

Verify deployment:
```bash
# Health endpoint
curl https://your-app-url/health

# Should return: {"status":"ok"}
```

## SSL/TLS

All cloud platforms above provide automatic HTTPS. For self-hosted:
- Use Caddy or nginx as reverse proxy
- Let's Encrypt for free certificates

## Monitoring

### Prometheus Metrics
The `/metrics` endpoint exposes Prometheus-compatible metrics:
```bash
curl https://your-app-url/metrics
```

### Recommended Monitoring Stack
- Prometheus for metrics collection
- Grafana for dashboards
- AlertManager for alerts

## Security Checklist

Before going live:

- [ ] Change default JWT_SECRET
- [ ] Use strong database password
- [ ] Enable SSL for database connection (`sslmode=require`)
- [ ] Configure rate limiting appropriately
- [ ] Set up monitoring and alerting
- [ ] Enable database backups
- [ ] Review security group/firewall rules
- [ ] Test login lockout functionality
- [ ] Verify RLS is working correctly

## Troubleshooting

### Container won't start
```bash
# Check logs
docker logs fai-api

# Common issues:
# - DATABASE_URL not set or incorrect
# - JWT_SECRET not set
# - Database not accessible (firewall/security group)
```

### Database connection failed
- Verify DATABASE_URL format: `postgres://user:pass@host:5432/db?sslmode=require`
- Check security groups allow connection from app
- Ensure database is running and accessible

### Migrations failed
- Check database user has CREATE TABLE permissions
- Verify migrations folder is accessible
- Check for existing partial migrations (may need to fix schema_migrations table)

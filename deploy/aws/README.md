# AWS Deployment Guide

This directory contains everything needed to deploy Field Asset Inspection to AWS.

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                         AWS Cloud                                │
│  ┌─────────────────────────────────────────────────────────┐   │
│  │                        VPC                               │   │
│  │  ┌─────────────┐    ┌─────────────┐                     │   │
│  │  │ Public      │    │ Public      │                     │   │
│  │  │ Subnet 1    │    │ Subnet 2    │                     │   │
│  │  │             │    │             │                     │   │
│  │  │  ┌───────┐  │    │  ┌───────┐  │                     │   │
│  │  │  │  ALB  │◄─┼────┼──│  ALB  │  │ ◄── Internet        │   │
│  │  │  └───┬───┘  │    │  └───────┘  │                     │   │
│  │  │      │      │    │             │                     │   │
│  │  │  ┌───▼───┐  │    │  ┌───────┐  │                     │   │
│  │  │  │Fargate│  │    │  │Fargate│  │  ECS Service        │   │
│  │  │  │ Task  │  │    │  │ Task  │  │                     │   │
│  │  │  └───┬───┘  │    │  └───┬───┘  │                     │   │
│  │  └──────┼──────┘    └──────┼──────┘                     │   │
│  │         │                  │                             │   │
│  │  ┌──────┼──────┐    ┌──────┼──────┐                     │   │
│  │  │ Private     │    │ Private     │                     │   │
│  │  │ Subnet 1    │    │ Subnet 2    │                     │   │
│  │  │      │      │    │      │      │                     │   │
│  │  │  ┌───▼──────┴────┴──────▼───┐  │                     │   │
│  │  │  │      RDS PostgreSQL      │  │                     │   │
│  │  │  │      (Multi-AZ)          │  │                     │   │
│  │  │  └──────────────────────────┘  │                     │   │
│  │  └────────────────────────────────┘                     │   │
│  └─────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────┘
```

## Prerequisites

1. **AWS CLI** installed and configured
   ```powershell
   aws configure
   ```

2. **Docker Desktop** installed and running

3. **AWS Permissions** - Your IAM user/role needs:
   - ECR: CreateRepository, GetAuthorizationToken, PutImage
   - CloudFormation: CreateStack, UpdateStack, DescribeStacks
   - ECS: CreateCluster, CreateService, RegisterTaskDefinition
   - RDS: CreateDBInstance
   - EC2: CreateVPC, CreateSubnet, CreateSecurityGroup
   - IAM: CreateRole, AttachRolePolicy

## Quick Deploy

```powershell
cd deploy/aws
.\deploy.ps1
```

This will:
1. Create ECR repository
2. Build and push Docker image
3. Deploy CloudFormation stack (VPC, RDS, ECS, ALB)
4. Output the API URL

## Manual Steps

### 1. Create ECR Repository
```powershell
aws ecr create-repository --repository-name field-asset-inspection --region us-east-1
```

### 2. Build and Push Image
```powershell
# Login to ECR
aws ecr get-login-password --region us-east-1 | docker login --username AWS --password-stdin YOUR_ACCOUNT_ID.dkr.ecr.us-east-1.amazonaws.com

# Build
docker build -t field-asset-inspection .

# Tag
docker tag field-asset-inspection:latest YOUR_ACCOUNT_ID.dkr.ecr.us-east-1.amazonaws.com/field-asset-inspection:latest

# Push
docker push YOUR_ACCOUNT_ID.dkr.ecr.us-east-1.amazonaws.com/field-asset-inspection:latest
```

### 3. Deploy CloudFormation
```powershell
aws cloudformation create-stack `
  --stack-name fai-production `
  --template-body file://cloudformation.yaml `
  --parameters `
    ParameterKey=DBPassword,ParameterValue=YOUR_SECURE_PASSWORD `
    ParameterKey=JWTSecret,ParameterValue=YOUR_32_CHAR_SECRET `
    ParameterKey=ContainerImage,ParameterValue=YOUR_ECR_IMAGE_URI `
  --capabilities CAPABILITY_IAM `
  --region us-east-1
```

### 4. Run Migrations
```powershell
.\run-migrations.ps1 -DBHost YOUR_RDS_ENDPOINT -DBPassword YOUR_PASSWORD
```

### 5. Seed Data
```powershell
psql -h YOUR_RDS_ENDPOINT -U postgres -d inspections -f ../../scripts/seed_production.sql
```

## Estimated Costs (us-east-1)

| Resource | Type | Monthly Cost |
|----------|------|--------------|
| RDS PostgreSQL | db.t3.micro | ~$15 |
| ECS Fargate | 0.25 vCPU, 0.5GB | ~$10 |
| ALB | Application LB | ~$16 |
| Data Transfer | 10GB | ~$1 |
| **Total** | | **~$42/month** |

For alpha testing, this is a cost-effective setup. Scale up for production.

## Adding HTTPS

1. Request ACM certificate:
   ```powershell
   aws acm request-certificate --domain-name api.yourdomain.com --validation-method DNS
   ```

2. Add DNS validation record

3. Update CloudFormation to add HTTPS listener with certificate

## Monitoring

- **CloudWatch Logs**: `/ecs/fai-api-production`
- **Metrics**: ECS Service metrics in CloudWatch
- **Health**: `http://ALB_URL/health`
- **Prometheus**: `http://ALB_URL/metrics`

## Cleanup

```powershell
# Delete stack (this will delete all resources)
aws cloudformation delete-stack --stack-name fai-production --region us-east-1

# Delete ECR repository
aws ecr delete-repository --repository-name field-asset-inspection --force --region us-east-1
```

## Troubleshooting

### Container won't start
```powershell
# Check ECS task logs
aws logs get-log-events --log-group-name /ecs/fai-api-production --log-stream-name api/api/TASK_ID
```

### Database connection failed
- Verify security group allows ECS → RDS on port 5432
- Check DATABASE_URL format in task definition
- Ensure RDS is in AVAILABLE state

### ALB returns 502
- Container health check failing
- Check container logs for startup errors
- Verify PORT environment variable is 8080

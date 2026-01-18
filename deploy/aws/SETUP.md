# AWS Setup Guide

## Step 1: Install AWS CLI

### Windows (PowerShell as Administrator)
```powershell
# Download and install AWS CLI v2
msiexec.exe /i https://awscli.amazonaws.com/AWSCLIV2.msi

# Or using winget
winget install Amazon.AWSCLI

# Verify installation (restart PowerShell first)
aws --version
```

### Configure AWS CLI
```powershell
aws configure
```
Enter:
- AWS Access Key ID
- AWS Secret Access Key  
- Default region: `us-east-1`
- Default output format: `json`

## Step 2: Install Docker Desktop

Download from: https://www.docker.com/products/docker-desktop/

After installation, ensure Docker is running (whale icon in system tray).

## Step 3: Deploy

Once AWS CLI and Docker are ready:

```powershell
cd field-asset-inspection/deploy/aws
.\deploy.ps1
```

## Alternative: AWS Console Deployment

If you prefer using the AWS Console:

### 1. Create ECR Repository
- Go to ECR in AWS Console
- Create repository: `field-asset-inspection`

### 2. Create RDS Database
- Go to RDS → Create database
- Engine: PostgreSQL 16
- Template: Free tier
- DB instance identifier: `fai-postgres`
- Master username: `postgres`
- Master password: (save this!)
- Database name: `inspections`
- Public access: No (for security)

### 3. Create ECS Cluster
- Go to ECS → Create cluster
- Name: `fai-cluster`
- Infrastructure: AWS Fargate

### 4. Create Task Definition
- Go to ECS → Task definitions → Create
- Family: `fai-api`
- Container:
  - Name: `api`
  - Image: `YOUR_ECR_URI:latest`
  - Port: 8080
  - Environment variables:
    - `PORT`: `8080`
    - `DATABASE_URL`: `postgres://postgres:PASSWORD@RDS_ENDPOINT:5432/inspections?sslmode=require`
    - `JWT_SECRET`: (generate 32+ char secret)

### 5. Create Service
- Go to your cluster → Create service
- Task definition: `fai-api`
- Service name: `fai-api-service`
- Desired tasks: 1
- Load balancer: Application Load Balancer

### 6. Run Migrations
Connect to RDS and run migrations using a bastion host or temporarily enable public access.

## Getting AWS Credentials

If you don't have AWS credentials:

1. Go to AWS Console → IAM → Users
2. Create new user or select existing
3. Security credentials → Create access key
4. Choose "Command Line Interface (CLI)"
5. Save the Access Key ID and Secret Access Key

# ============================================================================
# AWS Deployment Script - Field Asset Inspection
# ============================================================================
# Prerequisites:
#   1. AWS CLI installed and configured (aws configure)
#   2. Docker installed and running
#   3. Appropriate AWS permissions (ECR, ECS, RDS, CloudFormation)
# ============================================================================

param(
    [Parameter(Mandatory=$false)]
    [string]$Environment = "production",
    
    [Parameter(Mandatory=$false)]
    [string]$Region = "us-east-1",
    
    [Parameter(Mandatory=$false)]
    [switch]$SkipBuild,
    
    [Parameter(Mandatory=$false)]
    [switch]$SkipInfra
)

$ErrorActionPreference = "Stop"
$AppName = "field-asset-inspection"

Write-Host "============================================" -ForegroundColor Cyan
Write-Host " Field Asset Inspection - AWS Deployment" -ForegroundColor Cyan
Write-Host "============================================" -ForegroundColor Cyan
Write-Host "Environment: $Environment" -ForegroundColor Yellow
Write-Host "Region: $Region" -ForegroundColor Yellow
Write-Host ""

# Get AWS Account ID
$AccountId = aws sts get-caller-identity --query Account --output text
if ($LASTEXITCODE -ne 0) {
    Write-Host "ERROR: Failed to get AWS account ID. Is AWS CLI configured?" -ForegroundColor Red
    exit 1
}
Write-Host "AWS Account: $AccountId" -ForegroundColor Green

$ECRRepo = "$AccountId.dkr.ecr.$Region.amazonaws.com/$AppName"
$ImageTag = "latest"

# ==========================================================================
# Step 1: Create ECR Repository (if not exists)
# ==========================================================================
Write-Host ""
Write-Host "Step 1: Setting up ECR Repository..." -ForegroundColor Cyan

$repoExists = aws ecr describe-repositories --repository-names $AppName --region $Region 2>$null
if ($LASTEXITCODE -ne 0) {
    Write-Host "Creating ECR repository..." -ForegroundColor Yellow
    aws ecr create-repository --repository-name $AppName --region $Region --image-scanning-configuration scanOnPush=true
    if ($LASTEXITCODE -ne 0) {
        Write-Host "ERROR: Failed to create ECR repository" -ForegroundColor Red
        exit 1
    }
} else {
    Write-Host "ECR repository already exists" -ForegroundColor Green
}

# ==========================================================================
# Step 2: Build and Push Docker Image
# ==========================================================================
if (-not $SkipBuild) {
    Write-Host ""
    Write-Host "Step 2: Building and pushing Docker image..." -ForegroundColor Cyan
    
    # Login to ECR
    Write-Host "Logging into ECR..." -ForegroundColor Yellow
    aws ecr get-login-password --region $Region | docker login --username AWS --password-stdin "$AccountId.dkr.ecr.$Region.amazonaws.com"
    if ($LASTEXITCODE -ne 0) {
        Write-Host "ERROR: Failed to login to ECR" -ForegroundColor Red
        exit 1
    }
    
    # Build image
    Write-Host "Building Docker image..." -ForegroundColor Yellow
    Push-Location ..\..\
    docker build -t "${AppName}:${ImageTag}" .
    if ($LASTEXITCODE -ne 0) {
        Pop-Location
        Write-Host "ERROR: Docker build failed" -ForegroundColor Red
        exit 1
    }
    Pop-Location
    
    # Tag and push
    Write-Host "Tagging and pushing image..." -ForegroundColor Yellow
    docker tag "${AppName}:${ImageTag}" "${ECRRepo}:${ImageTag}"
    docker push "${ECRRepo}:${ImageTag}"
    if ($LASTEXITCODE -ne 0) {
        Write-Host "ERROR: Failed to push image to ECR" -ForegroundColor Red
        exit 1
    }
    
    Write-Host "Image pushed: ${ECRRepo}:${ImageTag}" -ForegroundColor Green
} else {
    Write-Host ""
    Write-Host "Step 2: Skipping Docker build (--SkipBuild)" -ForegroundColor Yellow
}

# ==========================================================================
# Step 3: Deploy CloudFormation Stack
# ==========================================================================
if (-not $SkipInfra) {
    Write-Host ""
    Write-Host "Step 3: Deploying CloudFormation stack..." -ForegroundColor Cyan
    
    $StackName = "fai-$Environment"
    
    # Generate secure passwords if not provided
    $DBPassword = -join ((65..90) + (97..122) + (48..57) | Get-Random -Count 16 | ForEach-Object {[char]$_})
    $JWTSecret = -join ((65..90) + (97..122) + (48..57) | Get-Random -Count 32 | ForEach-Object {[char]$_})
    
    Write-Host "DB Password: $DBPassword" -ForegroundColor Magenta
    Write-Host "JWT Secret: $JWTSecret" -ForegroundColor Magenta
    Write-Host "SAVE THESE CREDENTIALS SECURELY!" -ForegroundColor Red
    
    # Check if stack exists
    $stackExists = aws cloudformation describe-stacks --stack-name $StackName --region $Region 2>$null
    
    if ($LASTEXITCODE -eq 0) {
        Write-Host "Updating existing stack..." -ForegroundColor Yellow
        aws cloudformation update-stack `
            --stack-name $StackName `
            --template-body file://cloudformation.yaml `
            --parameters `
                ParameterKey=Environment,ParameterValue=$Environment `
                ParameterKey=DBPassword,ParameterValue=$DBPassword `
                ParameterKey=JWTSecret,ParameterValue=$JWTSecret `
                ParameterKey=ContainerImage,ParameterValue="${ECRRepo}:${ImageTag}" `
            --capabilities CAPABILITY_IAM `
            --region $Region
    } else {
        Write-Host "Creating new stack..." -ForegroundColor Yellow
        aws cloudformation create-stack `
            --stack-name $StackName `
            --template-body file://cloudformation.yaml `
            --parameters `
                ParameterKey=Environment,ParameterValue=$Environment `
                ParameterKey=DBPassword,ParameterValue=$DBPassword `
                ParameterKey=JWTSecret,ParameterValue=$JWTSecret `
                ParameterKey=ContainerImage,ParameterValue="${ECRRepo}:${ImageTag}" `
            --capabilities CAPABILITY_IAM `
            --region $Region
    }
    
    if ($LASTEXITCODE -ne 0) {
        Write-Host "ERROR: CloudFormation deployment failed" -ForegroundColor Red
        exit 1
    }
    
    Write-Host "Waiting for stack deployment (this may take 10-15 minutes)..." -ForegroundColor Yellow
    aws cloudformation wait stack-create-complete --stack-name $StackName --region $Region 2>$null
    if ($LASTEXITCODE -ne 0) {
        aws cloudformation wait stack-update-complete --stack-name $StackName --region $Region
    }
    
    # Get outputs
    Write-Host ""
    Write-Host "============================================" -ForegroundColor Green
    Write-Host " Deployment Complete!" -ForegroundColor Green
    Write-Host "============================================" -ForegroundColor Green
    
    $outputs = aws cloudformation describe-stacks --stack-name $StackName --region $Region --query "Stacks[0].Outputs" --output json | ConvertFrom-Json
    foreach ($output in $outputs) {
        Write-Host "$($output.OutputKey): $($output.OutputValue)" -ForegroundColor Cyan
    }
} else {
    Write-Host ""
    Write-Host "Step 3: Skipping infrastructure deployment (--SkipInfra)" -ForegroundColor Yellow
}

# ==========================================================================
# Step 4: Run Migrations
# ==========================================================================
Write-Host ""
Write-Host "Step 4: Database migrations..." -ForegroundColor Cyan
Write-Host "Run migrations manually after deployment:" -ForegroundColor Yellow
Write-Host "  1. Get the RDS endpoint from CloudFormation outputs" -ForegroundColor White
Write-Host "  2. Run: migrate -path ./migrations -database 'postgres://postgres:PASSWORD@RDS_ENDPOINT:5432/inspections?sslmode=require' up" -ForegroundColor White

Write-Host ""
Write-Host "============================================" -ForegroundColor Green
Write-Host " Next Steps:" -ForegroundColor Green
Write-Host "============================================" -ForegroundColor Green
Write-Host "1. Run database migrations" -ForegroundColor White
Write-Host "2. Seed initial admin user" -ForegroundColor White
Write-Host "3. Test health endpoint: curl http://ALB_URL/health" -ForegroundColor White
Write-Host "4. (Optional) Add HTTPS with ACM certificate" -ForegroundColor White

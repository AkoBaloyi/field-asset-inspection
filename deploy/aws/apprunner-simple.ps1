# ============================================================================
# AWS App Runner Deployment (Simpler Alternative)
# ============================================================================
# App Runner is simpler than ECS - no VPC/ALB/cluster management needed
# Great for alpha testing, scales automatically
# ============================================================================

param(
    [Parameter(Mandatory=$false)]
    [string]$Region = "us-east-1",
    
    [Parameter(Mandatory=$true)]
    [string]$DBHost,
    
    [Parameter(Mandatory=$true)]
    [string]$DBPassword
)

$ErrorActionPreference = "Stop"
$AppName = "field-asset-inspection"

Write-Host "============================================" -ForegroundColor Cyan
Write-Host " AWS App Runner Deployment" -ForegroundColor Cyan
Write-Host "============================================" -ForegroundColor Cyan

# Get AWS Account ID
$AccountId = aws sts get-caller-identity --query Account --output text
if ($LASTEXITCODE -ne 0) {
    Write-Host "ERROR: AWS CLI not configured. Run 'aws configure' first." -ForegroundColor Red
    exit 1
}

$ECRRepo = "$AccountId.dkr.ecr.$Region.amazonaws.com/$AppName"

# Step 1: Create ECR and push image
Write-Host "Step 1: Setting up ECR..." -ForegroundColor Yellow
aws ecr create-repository --repository-name $AppName --region $Region 2>$null

Write-Host "Logging into ECR..." -ForegroundColor Yellow
aws ecr get-login-password --region $Region | docker login --username AWS --password-stdin "$AccountId.dkr.ecr.$Region.amazonaws.com"

Write-Host "Building and pushing image..." -ForegroundColor Yellow
Push-Location ..\..
docker build -t "${AppName}:latest" .
docker tag "${AppName}:latest" "${ECRRepo}:latest"
docker push "${ECRRepo}:latest"
Pop-Location

# Step 2: Create App Runner service
Write-Host ""
Write-Host "Step 2: Creating App Runner service..." -ForegroundColor Yellow

$JWTSecret = -join ((65..90) + (97..122) + (48..57) | Get-Random -Count 32 | ForEach-Object {[char]$_})
$DatabaseURL = "postgres://postgres:${DBPassword}@${DBHost}:5432/inspections?sslmode=require"

# Create service configuration
$serviceConfig = @{
    ServiceName = "fai-api"
    SourceConfiguration = @{
        AuthenticationConfiguration = @{
            AccessRoleArn = "arn:aws:iam::${AccountId}:role/AppRunnerECRAccessRole"
        }
        ImageRepository = @{
            ImageIdentifier = "${ECRRepo}:latest"
            ImageRepositoryType = "ECR"
            ImageConfiguration = @{
                Port = "8080"
                RuntimeEnvironmentVariables = @{
                    PORT = "8080"
                    DATABASE_URL = $DatabaseURL
                    JWT_SECRET = $JWTSecret
                    LOG_LEVEL = "info"
                }
            }
        }
    }
    InstanceConfiguration = @{
        Cpu = "0.25 vCPU"
        Memory = "0.5 GB"
    }
    HealthCheckConfiguration = @{
        Protocol = "HTTP"
        Path = "/health"
        Interval = 10
        Timeout = 5
        HealthyThreshold = 1
        UnhealthyThreshold = 5
    }
} | ConvertTo-Json -Depth 10

$serviceConfig | Out-File -FilePath "apprunner-service.json" -Encoding UTF8

Write-Host "Creating App Runner service (this takes 3-5 minutes)..." -ForegroundColor Yellow
aws apprunner create-service --cli-input-json file://apprunner-service.json --region $Region

Write-Host ""
Write-Host "============================================" -ForegroundColor Green
Write-Host " Deployment initiated!" -ForegroundColor Green
Write-Host "============================================" -ForegroundColor Green
Write-Host ""
Write-Host "JWT Secret: $JWTSecret" -ForegroundColor Magenta
Write-Host "SAVE THIS SECURELY!" -ForegroundColor Red
Write-Host ""
Write-Host "Check status:" -ForegroundColor Yellow
Write-Host "  aws apprunner list-services --region $Region" -ForegroundColor White
Write-Host ""
Write-Host "Get service URL:" -ForegroundColor Yellow
Write-Host "  aws apprunner describe-service --service-arn SERVICE_ARN --region $Region" -ForegroundColor White

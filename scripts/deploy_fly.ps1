# ============================================================================
# Deploy to Fly.io - Field Asset Inspection
# ============================================================================
# Prerequisites:
#   1. Install Fly CLI: iwr https://fly.io/install.ps1 -useb | iex
#   2. Login: fly auth login
# ============================================================================

Write-Host "=== Deploying Field Asset Inspection to Fly.io ===" -ForegroundColor Cyan

# Check if fly is installed
if (-not (Get-Command fly -ErrorAction SilentlyContinue)) {
    Write-Host "Fly CLI not found. Installing..." -ForegroundColor Yellow
    iwr https://fly.io/install.ps1 -useb | iex
    Write-Host "Please restart PowerShell and run this script again." -ForegroundColor Yellow
    exit 1
}

# Check if logged in
$authStatus = fly auth whoami 2>&1
if ($LASTEXITCODE -ne 0) {
    Write-Host "Not logged in. Please login first:" -ForegroundColor Yellow
    fly auth login
}

# Check if app exists
$appExists = fly apps list 2>&1 | Select-String "field-asset-inspection"
if (-not $appExists) {
    Write-Host "Creating new Fly app..." -ForegroundColor Yellow
    fly apps create field-asset-inspection
    
    Write-Host "Creating PostgreSQL database..." -ForegroundColor Yellow
    fly postgres create --name fai-postgres-prod --region iad --initial-cluster-size 1 --vm-size shared-cpu-1x --volume-size 1
    
    Write-Host "Attaching database to app..." -ForegroundColor Yellow
    fly postgres attach fai-postgres-prod --app field-asset-inspection
    
    Write-Host "Setting JWT secret..." -ForegroundColor Yellow
    $jwtSecret = -join ((65..90) + (97..122) + (48..57) | Get-Random -Count 32 | ForEach-Object {[char]$_})
    fly secrets set JWT_SECRET=$jwtSecret --app field-asset-inspection
}

Write-Host "Deploying application..." -ForegroundColor Green
fly deploy

Write-Host ""
Write-Host "=== Deployment Complete ===" -ForegroundColor Green
Write-Host "App URL: https://field-asset-inspection.fly.dev" -ForegroundColor Cyan
Write-Host ""
Write-Host "Next steps:" -ForegroundColor Yellow
Write-Host "1. Run migrations: fly ssh console -C 'cd /migrations && migrate -database `$DATABASE_URL up'"
Write-Host "2. Check health: curl https://field-asset-inspection.fly.dev/health"
Write-Host "3. View logs: fly logs"

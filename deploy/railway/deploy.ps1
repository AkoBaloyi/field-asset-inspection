# ============================================================================
# Railway Deployment - FREE TIER
# ============================================================================
# Railway gives you $5/month free credit - enough for demo/alpha testing
# No credit card required to start!
# ============================================================================

Write-Host "============================================" -ForegroundColor Cyan
Write-Host " Railway Deployment (Free Tier)" -ForegroundColor Cyan
Write-Host "============================================" -ForegroundColor Cyan
Write-Host ""

# Check if Railway CLI is installed
$railwayInstalled = Get-Command railway -ErrorAction SilentlyContinue
if (-not $railwayInstalled) {
    Write-Host "Installing Railway CLI..." -ForegroundColor Yellow
    npm install -g @railway/cli
    if ($LASTEXITCODE -ne 0) {
        Write-Host "Trying with PowerShell..." -ForegroundColor Yellow
        iwr https://railway.app/install.ps1 -useb | iex
    }
}

Write-Host ""
Write-Host "Step 1: Login to Railway" -ForegroundColor Cyan
Write-Host "This will open your browser to authenticate" -ForegroundColor Yellow
railway login

Write-Host ""
Write-Host "Step 2: Initialize Project" -ForegroundColor Cyan
Push-Location ..\..
railway init

Write-Host ""
Write-Host "Step 3: Add PostgreSQL Database" -ForegroundColor Cyan
railway add --database postgresql

Write-Host ""
Write-Host "Step 4: Set Environment Variables" -ForegroundColor Cyan
$jwtSecret = -join ((65..90) + (97..122) + (48..57) | Get-Random -Count 32 | ForEach-Object {[char]$_})
railway variables set JWT_SECRET=$jwtSecret
railway variables set PORT=8080
railway variables set LOG_LEVEL=info

Write-Host ""
Write-Host "Step 5: Deploy!" -ForegroundColor Cyan
railway up

Pop-Location

Write-Host ""
Write-Host "============================================" -ForegroundColor Green
Write-Host " Deployment Complete!" -ForegroundColor Green
Write-Host "============================================" -ForegroundColor Green
Write-Host ""
Write-Host "Get your app URL:" -ForegroundColor Yellow
Write-Host "  railway open" -ForegroundColor White
Write-Host ""
Write-Host "View logs:" -ForegroundColor Yellow
Write-Host "  railway logs" -ForegroundColor White
Write-Host ""
Write-Host "Run migrations:" -ForegroundColor Yellow
Write-Host "  railway run migrate -path ./migrations -database `$DATABASE_URL up" -ForegroundColor White

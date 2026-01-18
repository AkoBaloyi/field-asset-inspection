# ============================================================================
# Run Database Migrations on AWS RDS
# ============================================================================
# This script runs migrations against your production RDS instance
# ============================================================================

param(
    [Parameter(Mandatory=$true)]
    [string]$DBHost,
    
    [Parameter(Mandatory=$true)]
    [string]$DBPassword,
    
    [Parameter(Mandatory=$false)]
    [string]$DBUser = "postgres",
    
    [Parameter(Mandatory=$false)]
    [string]$DBName = "inspections"
)

$ErrorActionPreference = "Stop"

Write-Host "============================================" -ForegroundColor Cyan
Write-Host " Running Database Migrations" -ForegroundColor Cyan
Write-Host "============================================" -ForegroundColor Cyan
Write-Host "Host: $DBHost" -ForegroundColor Yellow
Write-Host "Database: $DBName" -ForegroundColor Yellow
Write-Host ""

$DatabaseURL = "postgres://${DBUser}:${DBPassword}@${DBHost}:5432/${DBName}?sslmode=require"

# Check if migrate CLI is installed
$migrateInstalled = Get-Command migrate -ErrorAction SilentlyContinue
if (-not $migrateInstalled) {
    Write-Host "Installing golang-migrate..." -ForegroundColor Yellow
    
    # Download migrate for Windows
    $migrateUrl = "https://github.com/golang-migrate/migrate/releases/download/v4.17.0/migrate.windows-amd64.zip"
    $zipPath = "$env:TEMP\migrate.zip"
    $extractPath = "$env:TEMP\migrate"
    
    Invoke-WebRequest -Uri $migrateUrl -OutFile $zipPath
    Expand-Archive -Path $zipPath -DestinationPath $extractPath -Force
    
    # Add to PATH for this session
    $env:PATH += ";$extractPath"
    
    Write-Host "migrate CLI installed" -ForegroundColor Green
}

# Run migrations
Write-Host "Running migrations..." -ForegroundColor Yellow
Push-Location ..\..\migrations

migrate -path . -database $DatabaseURL up

if ($LASTEXITCODE -eq 0) {
    Write-Host ""
    Write-Host "Migrations completed successfully!" -ForegroundColor Green
} else {
    Write-Host ""
    Write-Host "Migration failed!" -ForegroundColor Red
}

Pop-Location

# Seed production data
Write-Host ""
Write-Host "To seed initial data, run:" -ForegroundColor Yellow
Write-Host "psql -h $DBHost -U $DBUser -d $DBName -f scripts/seed_production.sql" -ForegroundColor White

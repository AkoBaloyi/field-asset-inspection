# ============================================================================
# E2E Test Scenario Runner
# Field Asset Inspection Intelligence Platform
# ============================================================================

param(
    [string]$BaseUrl = "http://localhost:8080",
    [switch]$SeedOnly,
    [switch]$Verbose
)

$ErrorActionPreference = "Stop"

# Colors for output
function Write-Success { param($msg) Write-Host "✓ $msg" -ForegroundColor Green }
function Write-Failure { param($msg) Write-Host "✗ $msg" -ForegroundColor Red }
function Write-Info { param($msg) Write-Host "→ $msg" -ForegroundColor Cyan }
function Write-Warning { param($msg) Write-Host "⚠ $msg" -ForegroundColor Yellow }

# ============================================================================
# CONFIGURATION
# ============================================================================

$TestPassword = "test123"
$Users = @{
    "alice"   = @{ email = "alice@acme.com"; role = "TECHNICIAN" }
    "bob"     = @{ email = "bob@acme.com"; role = "TECHNICIAN" }
    "charlie" = @{ email = "charlie@acme.com"; role = "TECHNICIAN" }
    "dave"    = @{ email = "dave@acme.com"; role = "TECHNICIAN" }
    "admin"   = @{ email = "admin@acme.com"; role = "ADMIN" }
}

$Assets = @{
    "A1" = "a-001"  # Transformer-North (CRITICAL)
    "A2" = "a-002"  # HVAC-Unit-Main (HIGH)
    "A3" = "a-003"  # Generator-Backup (CRITICAL)
    "A4" = "a-004"  # Fire-Panel-East (MEDIUM)
    "A5" = "a-005"  # Elevator-Motor-1 (LOW)
}

$Tokens = @{}

# ============================================================================
# HELPER FUNCTIONS
# ============================================================================

function Login {
    param([string]$Email)
    
    $body = @{ email = $Email; password = $TestPassword } | ConvertTo-Json
    $response = Invoke-RestMethod -Uri "$BaseUrl/v1/auth/login" -Method Post -Body $body -ContentType "application/json"
    return $response.token
}

function Create-Inspection {
    param(
        [string]$Token,
        [string]$AssetId,
        [int]$DurationMinutes,
        [int]$PassedItems,
        [string]$Notes,
        [double]$Lat,
        [double]$Lng
    )
    
    $id = [guid]::NewGuid().ToString()
    $startedAt = (Get-Date).AddMinutes(-$DurationMinutes).ToString("yyyy-MM-ddTHH:mm:ssZ")
    $completedAt = (Get-Date).ToString("yyyy-MM-ddTHH:mm:ssZ")
    
    $items = @()
    for ($i = 1; $i -le 10; $i++) {
        $items += @{
            id = [guid]::NewGuid().ToString()
            name = "Item $i"
            passed = ($i -le $PassedItems)
            notes = ""
        }
    }
    
    $body = @{
        id = $id
        asset_id = $AssetId
        notes = $Notes
        latitude = $Lat
        longitude = $Lng
        started_at = $startedAt
        completed_at = $completedAt
        items = $items
    } | ConvertTo-Json -Depth 3
    
    $headers = @{ Authorization = "Bearer $Token" }
    
    try {
        $response = Invoke-RestMethod -Uri "$BaseUrl/v1/inspections" -Method Post -Body $body -ContentType "application/json" -Headers $headers
        return $id
    } catch {
        Write-Warning "Failed to create inspection: $_"
        return $null
    }
}

function Get-TrustScores {
    param([string]$AdminToken)
    
    $headers = @{ Authorization = "Bearer $AdminToken" }
    $response = Invoke-RestMethod -Uri "$BaseUrl/v1/trust/technicians" -Method Get -Headers $headers
    return $response.technicians
}

function Get-Anomalies {
    param([string]$AdminToken)
    
    $headers = @{ Authorization = "Bearer $AdminToken" }
    $response = Invoke-RestMethod -Uri "$BaseUrl/v1/trust/anomalies" -Method Get -Headers $headers
    return $response.anomalies
}

function Invoke-SyncAnalysis {
    param([string]$AdminToken)
    
    $headers = @{ Authorization = "Bearer $AdminToken" }
    Invoke-RestMethod -Uri "$BaseUrl/v1/trust/analyze-sync" -Method Post -Headers $headers | Out-Null
}

function Invoke-TrustCalculation {
    param([string]$AdminToken, [string]$UserId)
    
    $headers = @{ Authorization = "Bearer $AdminToken" }
    Invoke-RestMethod -Uri "$BaseUrl/v1/trust/technicians/$UserId/calculate" -Method Post -Headers $headers | Out-Null
}

function Get-ExecutiveSummary {
    param([string]$AdminToken)
    
    $headers = @{ Authorization = "Bearer $AdminToken" }
    $response = Invoke-RestMethod -Uri "$BaseUrl/v1/trust/executive-summary" -Method Get -Headers $headers
    return $response
}

# ============================================================================
# SCENARIO EXECUTION
# ============================================================================

Write-Host "`n========================================" -ForegroundColor White
Write-Host "  E2E Test Scenarios" -ForegroundColor White
Write-Host "  Field Asset Inspection Platform" -ForegroundColor White
Write-Host "========================================`n" -ForegroundColor White

# Login all users
Write-Info "Logging in test users..."
foreach ($user in $Users.Keys) {
    try {
        $Tokens[$user] = Login -Email $Users[$user].email
        Write-Success "Logged in: $user"
    } catch {
        Write-Failure "Failed to login: $user - $_"
        exit 1
    }
}

if ($SeedOnly) {
    Write-Info "Seed only mode - exiting"
    exit 0
}

# ============================================================================
# SCENARIO 1: EXEMPLARY TECHNICIAN (ALICE)
# ============================================================================

Write-Host "`n--- Scenario 1: Exemplary Technician (Alice) ---" -ForegroundColor Yellow

$lat = 40.7128
$lng = -74.0060

Write-Info "Creating thorough inspections..."
Create-Inspection -Token $Tokens["alice"] -AssetId $Assets["A1"] -DurationMinutes 18 -PassedItems 10 -Notes "Excellent condition, all systems nominal" -Lat $lat -Lng $lng | Out-Null
Create-Inspection -Token $Tokens["alice"] -AssetId $Assets["A3"] -DurationMinutes 22 -PassedItems 9 -Notes "Minor rust on panel - flagged for follow-up" -Lat ($lat+0.001) -Lng ($lng+0.001) | Out-Null
Create-Inspection -Token $Tokens["alice"] -AssetId $Assets["A2"] -DurationMinutes 15 -PassedItems 10 -Notes "Standard inspection complete" -Lat ($lat+0.002) -Lng $lng | Out-Null
Create-Inspection -Token $Tokens["alice"] -AssetId $Assets["A4"] -DurationMinutes 12 -PassedItems 10 -Notes "All clear" -Lat ($lat+0.003) -Lng ($lng+0.001) | Out-Null

Write-Success "Alice: 4 inspections created"

# ============================================================================
# SCENARIO 2: CARELESS TECHNICIAN (CHARLIE)
# ============================================================================

Write-Host "`n--- Scenario 2: Careless Technician (Charlie) ---" -ForegroundColor Yellow

Write-Info "Creating rushed inspections..."
Create-Inspection -Token $Tokens["charlie"] -AssetId $Assets["A2"] -DurationMinutes 4 -PassedItems 7 -Notes "" -Lat $lat -Lng $lng | Out-Null
Create-Inspection -Token $Tokens["charlie"] -AssetId $Assets["A4"] -DurationMinutes 3 -PassedItems 6 -Notes "ok" -Lat $lat -Lng $lng | Out-Null
Create-Inspection -Token $Tokens["charlie"] -AssetId $Assets["A1"] -DurationMinutes 5 -PassedItems 8 -Notes "fine" -Lat $lat -Lng $lng | Out-Null
Create-Inspection -Token $Tokens["charlie"] -AssetId $Assets["A3"] -DurationMinutes 4 -PassedItems 7 -Notes "" -Lat $lat -Lng $lng | Out-Null

Write-Success "Charlie: 4 rushed inspections created"

# ============================================================================
# SCENARIO 3: SUSPICIOUS TECHNICIAN (DAVE)
# ============================================================================

Write-Host "`n--- Scenario 3: Suspicious Technician (Dave) ---" -ForegroundColor Yellow

$officeLat = 40.7500
$officeLng = -73.9800

Write-Info "Creating fraudulent inspections (5 in rapid succession)..."
foreach ($asset in @("A1", "A2", "A3", "A4", "A5")) {
    Create-Inspection -Token $Tokens["dave"] -AssetId $Assets[$asset] -DurationMinutes 2 -PassedItems 10 -Notes "Perfect" -Lat $officeLat -Lng $officeLng | Out-Null
}

Write-Success "Dave: 5 suspicious inspections created"

# ============================================================================
# ANALYSIS & VERIFICATION
# ============================================================================

Write-Host "`n--- Running Analysis ---" -ForegroundColor Yellow

Write-Info "Analyzing sync patterns..."
Invoke-SyncAnalysis -AdminToken $Tokens["admin"]

Write-Info "Calculating trust scores..."
Invoke-TrustCalculation -AdminToken $Tokens["admin"] -UserId "u-alice-001"
Invoke-TrustCalculation -AdminToken $Tokens["admin"] -UserId "u-charlie-001"
Invoke-TrustCalculation -AdminToken $Tokens["admin"] -UserId "u-dave-001"

Start-Sleep -Seconds 1

# Get results
$trustScores = Get-TrustScores -AdminToken $Tokens["admin"]
$anomalies = Get-Anomalies -AdminToken $Tokens["admin"]
$summary = Get-ExecutiveSummary -AdminToken $Tokens["admin"]

# ============================================================================
# RESULTS
# ============================================================================

Write-Host "`n========================================" -ForegroundColor White
Write-Host "  RESULTS" -ForegroundColor White
Write-Host "========================================`n" -ForegroundColor White

Write-Host "Trust Scores:" -ForegroundColor Cyan
foreach ($ts in $trustScores) {
    $color = switch ($ts.trust_tier) {
        "EXCELLENT" { "Green" }
        "GOOD" { "Cyan" }
        "FAIR" { "Yellow" }
        default { "Red" }
    }
    Write-Host "  $($ts.user_id): $($ts.overall_score) ($($ts.trust_tier))" -ForegroundColor $color
}

Write-Host "`nAnomalies Detected:" -ForegroundColor Cyan
if ($anomalies.Count -eq 0) {
    Write-Host "  None" -ForegroundColor Green
} else {
    foreach ($a in $anomalies) {
        Write-Host "  $($a.user_id): Score=$($a.anomaly_score), Flags=$($a.anomaly_flags -join ', ')" -ForegroundColor Red
    }
}

Write-Host "`nExecutive Summary:" -ForegroundColor Cyan
Write-Host "  High Risk Assets: $($summary.high_risk_assets)"
Write-Host "  Suspicious Activity: $($summary.suspicious_activity_count)"
Write-Host "  Low Trust Technicians: $($summary.low_trust_technicians)"

# ============================================================================
# ASSERTIONS
# ============================================================================

Write-Host "`n--- Assertions ---" -ForegroundColor Yellow

$passed = 0
$failed = 0

# Alice should have high trust
$aliceScore = $trustScores | Where-Object { $_.user_id -eq "u-alice-001" }
if ($aliceScore -and $aliceScore.overall_score -ge 60) {
    Write-Success "Alice trust score >= 60"
    $passed++
} else {
    Write-Failure "Alice trust score < 60 (got: $($aliceScore.overall_score))"
    $failed++
}

# Charlie should have low trust
$charlieScore = $trustScores | Where-Object { $_.user_id -eq "u-charlie-001" }
if ($charlieScore -and $charlieScore.overall_score -lt 50) {
    Write-Success "Charlie trust score < 50"
    $passed++
} else {
    Write-Failure "Charlie trust score >= 50 (got: $($charlieScore.overall_score))"
    $failed++
}

# Dave should have anomalies
$daveAnomaly = $anomalies | Where-Object { $_.user_id -eq "u-dave-001" }
if ($daveAnomaly -and $daveAnomaly.anomaly_score -ge 50) {
    Write-Success "Dave anomaly score >= 50"
    $passed++
} else {
    Write-Failure "Dave anomaly score < 50"
    $failed++
}

Write-Host "`n========================================" -ForegroundColor White
Write-Host "  SUMMARY: $passed passed, $failed failed" -ForegroundColor $(if ($failed -eq 0) { "Green" } else { "Red" })
Write-Host "========================================`n" -ForegroundColor White

exit $failed

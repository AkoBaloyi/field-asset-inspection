# ============================================================================
# HIMPELA - Technician Behavior Simulation Script
# "Is it true?" - Testing the trust intelligence system
# ============================================================================

$API = "http://localhost:8080"

# ============================================================================
# TECHNICIAN PROFILES
# ============================================================================

$technicians = @(
    @{
        email = "alice@test.com"
        password = "test123"
        name = "Alice"
        profile = @{
            experience = "Senior (5 years)"
            workload = "6-8 inspections/day"
            attitude = "Careful, thorough"
            device = "Samsung Galaxy Tab S8"
            network = "Good connectivity"
        }
        behavior = @{
            avgDuration = 15  # minutes
            photoRate = 0.9   # 90% attach photos
            noteRate = 0.8    # 80% add notes
            passRate = 0.85   # 85% items pass
            locationCapture = $true
        }
    },
    @{
        email = "bob@test.com"
        password = "test123"
        name = "Bob"
        profile = @{
            experience = "Mid-level (2 years)"
            workload = "10-12 inspections/day"
            attitude = "Rushed, cuts corners"
            device = "iPhone 13"
            network = "Intermittent"
        }
        behavior = @{
            avgDuration = 3   # minutes - TOO FAST
            photoRate = 0.4   # Often skips photos
            noteRate = 0.2    # Rarely adds notes
            passRate = 0.95   # Suspiciously high pass rate
            locationCapture = $false
        }
    },
    @{
        email = "charlie@test.com"
        password = "test123"
        name = "Charlie"
        profile = @{
            experience = "Junior (6 months)"
            workload = "4-5 inspections/day"
            attitude = "Learning, inconsistent"
            device = "Budget Android"
            network = "Often offline"
        }
        behavior = @{
            avgDuration = 25  # minutes - slow but learning
            photoRate = 0.7
            noteRate = 0.6
            passRate = 0.7    # Finds more issues (good)
            locationCapture = $true
        }
    }
)

# ============================================================================
# HELPER FUNCTIONS
# ============================================================================

function Get-AuthToken {
    param($email, $password)
    $body = @{ email = $email; password = $password } | ConvertTo-Json
    $response = Invoke-RestMethod -Uri "$API/v1/auth/login" -Method POST -Body $body -ContentType "application/json"
    return @{
        token = $response.token
        user_id = $response.user_id
    }
}

function Get-Assets {
    param($token)
    $headers = @{ Authorization = "Bearer $token" }
    $response = Invoke-RestMethod -Uri "$API/v1/assets" -Headers $headers
    return $response.assets
}

function Create-Inspection {
    param($token, $assetId, $technicianId, $durationMinutes, $withLocation, $passRate, $noteRate, $itemCount)
    
    $headers = @{ Authorization = "Bearer $token" }
    
    # Calculate timestamps
    $startTime = (Get-Date).AddMinutes(-$durationMinutes).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    $endTime = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    
    # Generate inspection items with UUIDs
    $items = @()
    for ($i = 1; $i -le $itemCount; $i++) {
        $passed = (Get-Random -Minimum 0 -Maximum 100) -lt ($passRate * 100)
        $hasNote = (Get-Random -Minimum 0 -Maximum 100) -lt ($noteRate * 100)
        
        $item = @{
            id = [guid]::NewGuid().ToString()
            check_name = "Check Item $i"
            sort_order = $i
            is_pass = $passed
        }
        
        if ($hasNote) {
            if ($passed) {
                $item.notes = "Verified and functioning correctly"
            } else {
                $item.notes = "Issue found - requires attention"
            }
        }
        
        $items += $item
    }
    
    # Build inspection object
    $inspection = @{
        id = [guid]::NewGuid().ToString()
        asset_id = $assetId
        technician_id = $technicianId
        started_at = $startTime
        completed_at = $endTime
        status = "COMPLETED"
        items = $items
    }
    
    if ($withLocation) {
        # Simulate location near asset (with slight variation)
        $inspection.submitted_location_lat = -25.7479 + (Get-Random -Minimum -10 -Maximum 10) / 10000
        $inspection.submitted_location_lng = 28.2293 + (Get-Random -Minimum -10 -Maximum 10) / 10000
    }
    
    # Wrap in sync request format
    $body = @{
        inspections = @($inspection)
        client_info = @{
            app_version = "1.0.0"
            device_id = "sim-device-001"
            platform = "android"
            sync_attempt = 1
        }
    }
    
    $jsonBody = $body | ConvertTo-Json -Depth 6
    
    try {
        $response = Invoke-RestMethod -Uri "$API/v1/sync" -Method POST -Body $jsonBody -Headers $headers -ContentType "application/json"
        return $response
    } catch {
        Write-Host "  ERROR: $($_.Exception.Message)" -ForegroundColor Red
        return $null
    }
}

# ============================================================================
# SIMULATION EXECUTION
# ============================================================================

Write-Host ""
Write-Host "============================================================" -ForegroundColor Cyan
Write-Host "  HIMPELA - Technician Behavior Simulation" -ForegroundColor Cyan
Write-Host "  'Is it true?' - Testing trust intelligence" -ForegroundColor Cyan
Write-Host "============================================================" -ForegroundColor Cyan
Write-Host ""

# Get assets first
$adminAuth = Get-AuthToken -email "admin@test.com" -password "test123"
$adminToken = $adminAuth.token
$assets = Get-Assets -token $adminToken

if ($assets.Count -eq 0) {
    Write-Host "ERROR: No assets found. Run seed_full.sql first." -ForegroundColor Red
    exit 1
}

Write-Host "Found $($assets.Count) assets for inspection" -ForegroundColor Green
Write-Host ""


# ============================================================================
# RUN SIMULATIONS FOR EACH TECHNICIAN
# ============================================================================

foreach ($tech in $technicians) {
    Write-Host "============================================================" -ForegroundColor Yellow
    Write-Host "TECHNICIAN: $($tech.name) ($($tech.email))" -ForegroundColor Yellow
    Write-Host "============================================================" -ForegroundColor Yellow
    Write-Host ""
    Write-Host "PROFILE:" -ForegroundColor Cyan
    Write-Host "  Experience: $($tech.profile.experience)"
    Write-Host "  Workload: $($tech.profile.workload)"
    Write-Host "  Attitude: $($tech.profile.attitude)"
    Write-Host "  Device: $($tech.profile.device)"
    Write-Host "  Network: $($tech.profile.network)"
    Write-Host ""
    Write-Host "BEHAVIOR PARAMETERS:" -ForegroundColor Cyan
    Write-Host "  Avg Duration: $($tech.behavior.avgDuration) minutes"
    Write-Host "  Photo Rate: $($tech.behavior.photoRate * 100)%"
    Write-Host "  Note Rate: $($tech.behavior.noteRate * 100)%"
    Write-Host "  Pass Rate: $($tech.behavior.passRate * 100)%"
    Write-Host "  Location Capture: $($tech.behavior.locationCapture)"
    Write-Host ""
    
    # Login as technician
    try {
        $authResult = Get-AuthToken -email $tech.email -password $tech.password
        $token = $authResult.token
        $technicianId = $authResult.user_id
        Write-Host "  Logged in successfully (ID: $technicianId)" -ForegroundColor Green
    } catch {
        Write-Host "  ERROR: Failed to login - $($_.Exception.Message)" -ForegroundColor Red
        continue
    }
    
    # Simulate inspections
    $inspectionCount = Get-Random -Minimum 3 -Maximum 6
    Write-Host ""
    Write-Host "SIMULATING $inspectionCount INSPECTIONS:" -ForegroundColor Cyan
    Write-Host ""
    
    for ($i = 1; $i -le $inspectionCount; $i++) {
        # Pick random asset
        $asset = $assets | Get-Random
        
        # Vary duration based on behavior (add some randomness)
        $baseDuration = $tech.behavior.avgDuration
        $duration = $baseDuration + (Get-Random -Minimum -2 -Maximum 5)
        if ($duration -lt 1) { $duration = 1 }
        
        # Random item count
        $itemCount = Get-Random -Minimum 3 -Maximum 8
        
        Write-Host "  [$i/$inspectionCount] Asset: $($asset.name)" -ForegroundColor White
        Write-Host "           Duration: $duration min | Items: $itemCount | Location: $($tech.behavior.locationCapture)"
        
        $result = Create-Inspection `
            -token $token `
            -assetId $asset.id `
            -technicianId $technicianId `
            -durationMinutes $duration `
            -withLocation $tech.behavior.locationCapture `
            -passRate $tech.behavior.passRate `
            -noteRate $tech.behavior.noteRate `
            -itemCount $itemCount
        
        if ($result) {
            Write-Host "           Status: SYNCED" -ForegroundColor Green
        } else {
            Write-Host "           Status: FAILED" -ForegroundColor Red
        }
        
        # Small delay between inspections
        Start-Sleep -Milliseconds 500
    }
    
    Write-Host ""
}

# ============================================================================
# TRIGGER ANALYSIS
# ============================================================================

Write-Host "============================================================" -ForegroundColor Magenta
Write-Host "TRIGGERING SYSTEM ANALYSIS" -ForegroundColor Magenta
Write-Host "============================================================" -ForegroundColor Magenta
Write-Host ""

$headers = @{ Authorization = "Bearer $adminToken" }

# Analyze sync patterns
Write-Host "Analyzing sync patterns for anomalies..." -ForegroundColor Cyan
try {
    $analysis = Invoke-RestMethod -Uri "$API/v1/trust/analyze-sync" -Method POST -Headers $headers
    Write-Host "  Analyzed $($analysis.analyzed) patterns" -ForegroundColor Green
} catch {
    Write-Host "  Analysis failed: $($_.Exception.Message)" -ForegroundColor Red
}

# Calculate trust scores
Write-Host "Recalculating technician trust scores..." -ForegroundColor Cyan
foreach ($tech in $technicians) {
    try {
        # Get user ID first
        $users = Invoke-RestMethod -Uri "$API/v1/users" -Headers $headers
        $user = $users.users | Where-Object { $_.email -eq $tech.email }
        if ($user) {
            $score = Invoke-RestMethod -Uri "$API/v1/trust/technicians/$($user.id)/calculate" -Method POST -Headers $headers
            Write-Host "  $($tech.name): Trust Score = $($score.overall_score) ($($score.trust_tier))" -ForegroundColor $(if ($score.overall_score -ge 70) { "Green" } elseif ($score.overall_score -ge 50) { "Yellow" } else { "Red" })
        }
    } catch {
        Write-Host "  $($tech.name): Score calculation failed" -ForegroundColor Red
    }
}

Write-Host ""


# ============================================================================
# FETCH AND DISPLAY RESULTS
# ============================================================================

Write-Host "============================================================" -ForegroundColor Cyan
Write-Host "SYSTEM REACTIONS - HIMPELA INTELLIGENCE" -ForegroundColor Cyan
Write-Host "============================================================" -ForegroundColor Cyan
Write-Host ""

# Trust Scores
Write-Host "TECHNICIAN TRUST SCORES:" -ForegroundColor Yellow
try {
    $trustData = Invoke-RestMethod -Uri "$API/v1/trust/technicians" -Headers $headers
    foreach ($t in $trustData.technicians) {
        $color = if ($t.overall_score -ge 70) { "Green" } elseif ($t.overall_score -ge 50) { "Yellow" } else { "Red" }
        Write-Host "  $($t.email.Split('@')[0].PadRight(12)) | Score: $($t.overall_score.ToString().PadLeft(3)) | Tier: $($t.trust_tier.PadRight(16)) | Inspections: $($t.total_inspections)" -ForegroundColor $color
    }
} catch {
    Write-Host "  Failed to fetch trust scores" -ForegroundColor Red
}
Write-Host ""

# Anomalies
Write-Host "DETECTED ANOMALIES:" -ForegroundColor Yellow
try {
    $anomalies = Invoke-RestMethod -Uri "$API/v1/trust/anomalies" -Headers $headers
    if ($anomalies.count -gt 0) {
        foreach ($a in $anomalies.anomalies) {
            Write-Host "  $($a.email.Split('@')[0].PadRight(12)) | Score: $($a.anomaly_score.ToString().PadLeft(3)) | Flags: $($a.anomaly_flags -join ', ')" -ForegroundColor Red
        }
    } else {
        Write-Host "  No anomalies detected" -ForegroundColor Green
    }
} catch {
    Write-Host "  Failed to fetch anomalies" -ForegroundColor Red
}
Write-Host ""

# Asset Risk
Write-Host "ASSET RISK SCORES (Top 5):" -ForegroundColor Yellow
try {
    $riskData = Invoke-RestMethod -Uri "$API/v1/trust/assets/risk" -Headers $headers
    $topRisk = $riskData.assets | Sort-Object -Property risk_score -Descending | Select-Object -First 5
    foreach ($r in $topRisk) {
        $color = if ($r.risk_score -ge 70) { "Red" } elseif ($r.risk_score -ge 50) { "Yellow" } else { "Green" }
        Write-Host "  $($r.asset_name.PadRight(20)) | Risk: $($r.risk_score.ToString().PadLeft(3)) | Trend: $($r.trend.PadRight(10)) | Factors: $($r.risk_factors -join ', ')" -ForegroundColor $color
    }
} catch {
    Write-Host "  Failed to fetch risk scores" -ForegroundColor Red
}
Write-Host ""

# SLA Violations
Write-Host "SLA VIOLATIONS:" -ForegroundColor Yellow
try {
    $sla = Invoke-RestMethod -Uri "$API/v1/alerts/sla-violations" -Headers $headers
    if ($sla.count -gt 0) {
        foreach ($v in $sla.violations | Select-Object -First 5) {
            Write-Host "  $($v.asset_name.PadRight(20)) | Overdue: $($v.days_overdue) days | Severity: $($v.severity)" -ForegroundColor Red
        }
    } else {
        Write-Host "  No SLA violations" -ForegroundColor Green
    }
} catch {
    Write-Host "  Failed to fetch SLA violations" -ForegroundColor Red
}
Write-Host ""

# ============================================================================
# ANALYSIS QUESTIONS
# ============================================================================

Write-Host "============================================================" -ForegroundColor Magenta
Write-Host "VERIFICATION QUESTIONS - 'HIMPELA?'" -ForegroundColor Magenta
Write-Host "============================================================" -ForegroundColor Magenta
Write-Host ""
Write-Host "Review the Himpela web UI and answer:" -ForegroundColor Cyan
Write-Host ""
Write-Host "1. Did Bob's rushed behavior (3 min inspections) trigger anomalies?" -ForegroundColor White
Write-Host "2. Did Bob's high pass rate (95%) raise SUSPICIOUSLY_PERFECT flags?" -ForegroundColor White
Write-Host "3. Did Alice's thorough work result in higher trust scores?" -ForegroundColor White
Write-Host "4. Did Charlie's learning curve show in inconsistent patterns?" -ForegroundColor White
Write-Host "5. Are inspections without GPS flagged appropriately?" -ForegroundColor White
Write-Host "6. Would an auditor trust these records? Why or why not?" -ForegroundColor White
Write-Host ""
Write-Host "Open the Himpela web UI to verify:" -ForegroundColor Yellow
Write-Host "  file:///$((Get-Location).Path)/web-test-ui/index.html" -ForegroundColor Yellow
Write-Host ""
Write-Host "============================================================" -ForegroundColor Cyan
Write-Host "Simulation complete. Review results in Himpela dashboard." -ForegroundColor Cyan
Write-Host "============================================================" -ForegroundColor Cyan

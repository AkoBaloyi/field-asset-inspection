# API Integration Test Script
# Run: .\scripts\test_api.ps1

$baseUrl = "http://localhost:8080"
$passed = 0
$failed = 0

function Test-Endpoint {
    param(
        [string]$Name,
        [string]$Method,
        [string]$Url,
        [string]$Body,
        [hashtable]$Headers,
        [int]$ExpectedStatus
    )
    
    try {
        $params = @{
            Uri = $Url
            Method = $Method
            ContentType = "application/json"
            ErrorAction = "Stop"
        }
        
        if ($Body) { $params.Body = $Body }
        if ($Headers) { $params.Headers = $Headers }
        
        $response = Invoke-WebRequest @params
        $status = $response.StatusCode
        
        if ($status -eq $ExpectedStatus) {
            Write-Host "[PASS] $Name" -ForegroundColor Green
            $script:passed++
            return $response.Content | ConvertFrom-Json
        } else {
            Write-Host "[FAIL] $Name - Expected $ExpectedStatus, got $status" -ForegroundColor Red
            $script:failed++
            return $null
        }
    }
    catch {
        $status = $_.Exception.Response.StatusCode.value__
        if ($status -eq $ExpectedStatus) {
            Write-Host "[PASS] $Name (expected error)" -ForegroundColor Green
            $script:passed++
        } else {
            Write-Host "[FAIL] $Name - $($_.Exception.Message)" -ForegroundColor Red
            $script:failed++
        }
        return $null
    }
}

Write-Host "`n=== Field Asset Inspection API Tests ===" -ForegroundColor Cyan
Write-Host ""

# Test 1: Health check
Test-Endpoint -Name "Health Check" -Method "GET" -Url "$baseUrl/health" -ExpectedStatus 200

# Test 2: Login with valid credentials
$loginBody = '{"email": "admin@test.com", "password": "test123"}'
$loginResult = Test-Endpoint -Name "Login (valid)" -Method "POST" -Url "$baseUrl/auth/login" -Body $loginBody -ExpectedStatus 200

# Test 3: Login with invalid credentials
$badLoginBody = '{"email": "admin@test.com", "password": "wrongpassword"}'
Test-Endpoint -Name "Login (invalid)" -Method "POST" -Url "$baseUrl/auth/login" -Body $badLoginBody -ExpectedStatus 401

# Test 4: Login with missing fields
Test-Endpoint -Name "Login (missing fields)" -Method "POST" -Url "$baseUrl/auth/login" -Body '{"email": ""}' -ExpectedStatus 400

# Test 5: Protected endpoint without token
Test-Endpoint -Name "Sync (no auth)" -Method "POST" -Url "$baseUrl/sync" -Body '{"inspections":[]}' -ExpectedStatus 401

if ($loginResult -and $loginResult.token) {
    $token = $loginResult.token
    $authHeaders = @{ Authorization = "Bearer $token" }
    
    # Test 6: Protected endpoint with valid token
    Test-Endpoint -Name "Sync (empty array)" -Method "POST" -Url "$baseUrl/sync" -Body '{"inspections":[]}' -Headers $authHeaders -ExpectedStatus 400
    
    # Test 7: Sync with valid inspection
    $inspectionId = [guid]::NewGuid().ToString()
    $assetId = "b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22"
    $technicianId = "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"
    $startedAt = (Get-Date).AddHours(-1).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    $completedAt = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    
    $syncBody = @"
{
    "inspections": [{
        "id": "$inspectionId",
        "asset_id": "$assetId",
        "technician_id": "$technicianId",
        "started_at": "$startedAt",
        "completed_at": "$completedAt",
        "status": "COMPLETED",
        "items": []
    }]
}
"@
    
    $syncResult = Test-Endpoint -Name "Sync (valid inspection)" -Method "POST" -Url "$baseUrl/sync" -Body $syncBody -Headers $authHeaders -ExpectedStatus 200
    
    if ($syncResult) {
        Write-Host "  -> Synced: $($syncResult.total_synced), Skipped: $($syncResult.skipped_ids.Count)" -ForegroundColor Gray
    }
    
    # Test 8: Idempotency - sync same inspection again
    $syncResult2 = Test-Endpoint -Name "Sync (idempotency check)" -Method "POST" -Url "$baseUrl/sync" -Body $syncBody -Headers $authHeaders -ExpectedStatus 200
    
    if ($syncResult2 -and $syncResult2.skipped_ids.Count -gt 0) {
        Write-Host "  -> Correctly skipped duplicate" -ForegroundColor Gray
    }
    
    # Test 9: Token refresh
    Test-Endpoint -Name "Token Refresh" -Method "POST" -Url "$baseUrl/auth/refresh" -Headers $authHeaders -ExpectedStatus 200
    
    # Test 10: Invalid token
    $badHeaders = @{ Authorization = "Bearer invalid.token.here" }
    Test-Endpoint -Name "Sync (invalid token)" -Method "POST" -Url "$baseUrl/sync" -Body '{"inspections":[]}' -Headers $badHeaders -ExpectedStatus 401
    
    # ========== ASSET MANAGEMENT TESTS ==========
    Write-Host "`n--- Asset Management ---" -ForegroundColor Yellow
    
    # Test 11: List assets
    Test-Endpoint -Name "List Assets" -Method "GET" -Url "$baseUrl/assets" -Headers $authHeaders -ExpectedStatus 200
    
    # Test 12: Create asset
    $newAssetId = $null
    $assetBody = @"
{
    "serial_number": "TEST-$(Get-Random -Maximum 99999)",
    "name": "Test Asset $(Get-Date -Format 'HHmmss')",
    "location_lat": 40.7128,
    "location_lng": -74.0060,
    "criticality": "LOW"
}
"@
    $createResult = Test-Endpoint -Name "Create Asset" -Method "POST" -Url "$baseUrl/assets" -Body $assetBody -Headers $authHeaders -ExpectedStatus 201
    if ($createResult) {
        $newAssetId = $createResult.id
        Write-Host "  -> Created asset: $newAssetId" -ForegroundColor Gray
    }
    
    # Test 13: Get single asset
    if ($newAssetId) {
        Test-Endpoint -Name "Get Asset" -Method "GET" -Url "$baseUrl/assets/$newAssetId" -Headers $authHeaders -ExpectedStatus 200
    }
    
    # Test 14: Update asset
    if ($newAssetId) {
        $updateBody = '{"name": "Updated Test Asset", "criticality": "MEDIUM"}'
        Test-Endpoint -Name "Update Asset" -Method "PUT" -Url "$baseUrl/assets/$newAssetId" -Body $updateBody -Headers $authHeaders -ExpectedStatus 200
    }
    
    # Test 15: Delete asset
    if ($newAssetId) {
        Test-Endpoint -Name "Delete Asset" -Method "DELETE" -Url "$baseUrl/assets/$newAssetId" -Headers $authHeaders -ExpectedStatus 200
    }
    
    # ========== TEMPLATE TESTS ==========
    Write-Host "`n--- Template Management ---" -ForegroundColor Yellow
    
    # Test 16: List templates
    Test-Endpoint -Name "List Templates" -Method "GET" -Url "$baseUrl/templates" -Headers $authHeaders -ExpectedStatus 200
    
    # Test 17: Create template
    $newTemplateId = $null
    $templateBody = @"
{
    "name": "Test Template $(Get-Date -Format 'HHmmss')",
    "description": "Auto-generated test template",
    "asset_type": "TEST",
    "criticality": "LOW",
    "items": [
        {"check_name": "Visual inspection", "is_required": true},
        {"check_name": "Photo documentation", "is_required": false, "requires_photo": true}
    ]
}
"@
    $templateResult = Test-Endpoint -Name "Create Template" -Method "POST" -Url "$baseUrl/templates" -Body $templateBody -Headers $authHeaders -ExpectedStatus 201
    if ($templateResult) {
        $newTemplateId = $templateResult.id
        Write-Host "  -> Created template: $newTemplateId" -ForegroundColor Gray
    }
    
    # Test 18: Get template with items
    if ($newTemplateId) {
        Test-Endpoint -Name "Get Template" -Method "GET" -Url "$baseUrl/templates/$newTemplateId" -Headers $authHeaders -ExpectedStatus 200
    }
    
    # Test 19: Activate template
    if ($newTemplateId) {
        Test-Endpoint -Name "Activate Template" -Method "POST" -Url "$baseUrl/templates/$newTemplateId/activate" -Headers $authHeaders -ExpectedStatus 200
    }
    
    # Test 20: Archive template
    if ($newTemplateId) {
        Test-Endpoint -Name "Archive Template" -Method "POST" -Url "$baseUrl/templates/$newTemplateId/archive" -Headers $authHeaders -ExpectedStatus 200
    }
    
    # ========== DASHBOARD TESTS ==========
    Write-Host "`n--- Dashboard ---" -ForegroundColor Yellow
    
    # Test 21: Dashboard stats
    Test-Endpoint -Name "Dashboard Stats" -Method "GET" -Url "$baseUrl/dashboard/stats" -Headers $authHeaders -ExpectedStatus 200
    
    # Test 22: Asset health
    Test-Endpoint -Name "Asset Health" -Method "GET" -Url "$baseUrl/dashboard/assets" -Headers $authHeaders -ExpectedStatus 200
    
    # Test 23: Technician performance
    Test-Endpoint -Name "Technician Performance" -Method "GET" -Url "$baseUrl/dashboard/technicians" -Headers $authHeaders -ExpectedStatus 200
    
    # Test 24: Overdue inspections
    Test-Endpoint -Name "Overdue Inspections" -Method "GET" -Url "$baseUrl/dashboard/overdue" -Headers $authHeaders -ExpectedStatus 200
    
    # Test 25: My stats (personal dashboard)
    Test-Endpoint -Name "My Stats" -Method "GET" -Url "$baseUrl/dashboard/me" -Headers $authHeaders -ExpectedStatus 200
}

Write-Host ""
Write-Host "=== Results ===" -ForegroundColor Cyan
Write-Host "Passed: $passed" -ForegroundColor Green
Write-Host "Failed: $failed" -ForegroundColor $(if ($failed -gt 0) { "Red" } else { "Green" })
Write-Host ""

if ($failed -gt 0) {
    exit 1
}

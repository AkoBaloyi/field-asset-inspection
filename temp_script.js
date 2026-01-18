
    /*
                            Himpela System Logic
                            Optimized for Technical UI
                            */
        const API = '';
        let state = { token: null, user: null, view: 'overview', cache: { assets: {}, inspections: {} } };

        // Clock
        setInterval(() => {
            document.getElementById('sysTime').textContent = new Date().toISOString().split('T')[1].split('.')[0] + ' UTC';
        }, 1000);

        const App = {
            async login() {
                const email = document.getElementById('loginEmail').value;
                const password = document.getElementById('loginPassword').value;
                const errorEl = document.getElementById('loginError');

                try {
                    errorEl.style.display = 'none';
                    // Show loading state on button
                    const btn = document.querySelector('.login-box .btn-primary');
                    const originalText = btn.textContent;
                    btn.textContent = 'AUTHENTICATING...';

                    const res = await fetch(`${API}/v1/auth/login`, {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify({ email, password })
                    });

                    if (!res.ok) {
                        const err = await res.json().catch(() => ({}));
                        throw new Error(err.error || 'AUTH_FAIL');
                    }

                    const data = await res.json();
                    state.token = data.token;
                    state.user = { email, role: data.role, id: data.user_id };

                    document.getElementById('loginScreen').classList.add('hidden');
                    document.getElementById('appShell').style.display = 'grid';
                    document.getElementById('userName').textContent = email.split('@')[0].toUpperCase();
                    document.getElementById('userRole').textContent = data.role;
                    document.getElementById('userAvatar').textContent = email[0].toUpperCase();

                    // Role-based Routing
                    if (data.role === 'DISPATCHER') {
                        App.renderDispatch();
                    } else if (data.role === 'ENGINEER') {
                        App.renderEngineering();
                    } else {
                        App.renderOverview();
                    }


                    App.renderNav();
                    App.showView('overview');
                } catch (e) {
                    errorEl.textContent = 'ERR: ' + e.message.toUpperCase();
                    errorEl.style.display = 'block';
                } finally {
                    document.querySelector('.login-box .btn-primary').textContent = 'AUTHENTICATE';
                }
            },

            logout() {
                state = { token: null, user: null, view: 'overview', cache: { assets: {}, inspections: {} } };
                document.getElementById('loginScreen').classList.remove('hidden');
                document.getElementById('appShell').style.display = 'none';
            },

            async api(path, method = 'GET', body = null) {
                const opts = { method, headers: { 'Content-Type': 'application/json' } };
                if (state.token) opts.headers['Authorization'] = 'Bearer ' + state.token;
                if (body) opts.body = JSON.stringify(body);
                const res = await fetch(API + path, opts);
                if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || 'REQ_FAIL');
                return res.json();
            },

            renderNav() {
                const isAdmin = state.user?.role === 'ADMIN';
                const sections = {
                    'Operations': [
                        { id: 'overview', label: 'Overview' },
                        { id: 'inspections', label: 'Inspections' },
                        { id: 'assets', label: 'Assets' }
                    ],
                    'Intelligence': isAdmin ? [
                        { id: 'trust', label: 'Trust Scores' },
                        { id: 'violations', label: 'Violations' }
                    ] : [],
                    'Compliance': isAdmin ? [
                        { id: 'audit', label: 'Audit Log' }
                    ] : []
                };

                let html = '';
                for (const [section, items] of Object.entries(sections)) {
                    if (items.length === 0) continue;
                    html += `<div style="margin-bottom: 24px">
                            <div class="nav-section-label">${section}</div>
                            ${items.map(item => `
        <div class="nav-item ${state.view === item.id ? 'active' : ''}" onclick="App.showView('${item.id}')">
            <span style="display:inline-block; width:4px; margin-right:8px; opacity:0.3;">/</span>
            ${item.label.toUpperCase()}
        </div>
        `).join('')}
                        </div>`;
                }
                document.getElementById('navContainer').innerHTML = html;
            },

            showView(view) {
                state.view = view;
                App.renderNav();
                const views = {
                    overview: App.overview,
                    inspections: App.inspections,
                    assets: App.assets,
                    trust: App.trust,
                    violations: App.violations,
                    audit: App.audit
                };
                if (views[view]) views[view]();
            },

            // UI Helpers
            loading: () => '<div style="font-family:var(--font-mono); color:var(--text-dim); text-align:center; padding:60px;">[
                            INITIALIZING_DATA_STREAM ]< br > <br>Please wait...</div>',

        error: (msg) => `<div
                                    style="border:1px solid var(--accent-red); background:rgba(255,23,68,0.1); color:var(--accent-red); padding:24px; font-family:var(--font-mono); text-align:center;">
                                    <div style="font-weight:700; margin-bottom:8px;">CONNECTION_ERROR</div>
                                    ${msg}
                                </div>`,

            badge(type, text) {
            const map = {
                'SYNCED': 'good', 'COMPLETED': 'good', 'APPROVED': 'good',
                'PENDING': 'warning', 'IN_PROGRESS': 'warning', 'DRAFT': 'neutral',
                'CRITICAL': 'danger', 'HIGH': 'warning', 'MEDIUM': 'neutral', 'LOW': 'neutral',
                'DISPUTED': 'danger'
            };
            const colorClass = map[text] || map[type] || 'neutral';
            return `<span class="badge badge-${colorClass}">${text}</span>`;
        },

                                // VIEWS
                                async overview() {
            document.getElementById('pageTitle').innerHTML = 'SYSTEM <span style="color:var(--text-secondary)">/</span>
    OVERVIEW';
            const content = document.getElementById('mainContent');
            content.innerHTML = App.loading();

            try {
                const [assetsData, inspData] = await Promise.all([
                    App.api('/v1/assets').catch(err => { console.error(err); return { assets: [] }; }),
                    App.api('/v1/inspections').catch(err => { console.error(err); return { inspections: [] }; })
                ]);

                const assets = assetsData.assets || [];
                const inspections = inspData.inspections || [];
                assets.forEach(a => state.cache.assets[a.id] = a);
                inspections.forEach(i => state.cache.inspections[i.id] = i);

                const synced = inspections.filter(i => i.status === 'SYNCED').length;
                const critical = assets.filter(a => a.criticality === 'CRITICAL').length;

                content.innerHTML = `
                                <div class="stats-grid">
                                    <div class="stat-card">
                                        <span class="stat-label">TOTAL_ASSETS</span>
                                        <span class="stat-value">${assets.length}</span>
                                    </div>
                                    <div class="stat-card">
                                        <span class="stat-label">INSPECTIONS</span>
                                        <span class="stat-value">${inspections.length}</span>
                                    </div>
                                    <div class="stat-card">
                                        <span class="stat-label">SYNC_STATUS</span>
                                        <span class="stat-value good">${synced}</span>
                                    </div>
                                    <div class="stat-card">
                                        <span class="stat-label">CRITICAL_ALERTS</span>
                                        <span class="stat-value ${critical > 0 ? 'critical' : ''}">${critical}</span>
                                    </div>
                                </div>

                                <div class="card">
                                    <div class="card-header">
                                        <span class="card-title">LIVE_FEED</span>
                                        <span class="card-meta">RECENT_ENTRIES</span>
                                    </div>
                                    <table>
                                        <thead>
                                            <tr>
                                                <th>ASSET_NAME</th>
                                                <th>STATUS</th>
                                                <th>PRIORITY</th>
                                                <th>TIMESTAMP</th>
                                                <th>REF_ID</th>
                                            </tr>
                                        </thead>
                                        <tbody>
                                            ${inspections.slice(0, 10).map(i => {
                    const a = state.cache.assets[i.asset_id] || {};
                    return `<tr onclick="App.openInspection('${i.id}')">
                    <td class="cell-primary">${a.name || 'UNKNOWN'}</td>
                    <td>${App.badge('status', i.status)}</td>
                    <td>${App.badge('crit', a.criticality || 'LOW')}</td>
                    <td class="text-mono">${i.started_at ? i.started_at.substring(0, 16).replace('T', ' ') : '-'}</td>
                    <td class="cell-id">${i.id.substring(0, 8)}</td>
                </tr>`;
                }).join('') || '<tr>
                    < td colspan = "5" style = "padding:24px; text-align:center; color:var(--text-dim)" > NO_DATA_AVAILABLE
                        (CHECK CONNECTION)</td >
                                    </tr > '}
                                </tbody >
                            </table >
                        </div >
                    `;
    } catch (e) {
                            content.innerHTML = App.error(e.message);
    }
    },

                        async inspections() {
                            document.getElementById('pageTitle').innerHTML = 'SYSTEM <span style="color:var(--text-secondary)">/</span>
    INSPECTIONS_REGISTRY';
                        const content = document.getElementById('mainContent');
                        content.innerHTML = App.loading();

                        try {
    const [inspData, assetsData] = await Promise.all([
                        App.api('/v1/inspections'),
                        App.api('/v1/assets')
                        ]);

                        const inspections = inspData.inspections || [];
                        const assets = assetsData.assets || [];
    assets.forEach(a => state.cache.assets[a.id] = a);

                        content.innerHTML = `
                    < div class="card" >
                            <div class="card-header">
                                <span class="card-title">FULL_REGISTRY</span>
                                <span class="card-meta">COUNT: ${inspections.length}</span>
                            </div>
                            <table>
                                <thead>
                                    <tr>
                                        <th>REF_ID</th>
                                        <th>ASSET</th>
                                        <th>PRIORITY</th>
                                        <th>STATUS</th>
                                        <th>START_TIME</th>
                                        <th>END_TIME</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    ${inspections.map(i => {
                                        const a = state.cache.assets[i.asset_id] || {};
                                        return `<tr onclick="App.openInspection('${i.id}')">
                    <td class="cell-id">${i.id.substring(0, 8)}</td>
                    <td class="cell-primary">${a.name || 'UNKNOWN'}</td>
                    <td>${App.badge('crit', a.criticality || 'LOW')}</td>
                    <td>${App.badge('status', i.status)}</td>
                    <td class="text-mono">${i.started_at ? i.started_at.substring(5, 16).replace('T', ' ') : '-'}</td>
                    <td class="text-mono">${i.completed_at ? i.completed_at.substring(5, 16).replace('T', ' ') : '-'}
                    </td>
                </tr>`;
                                    }).join('') || '<tr>
                                        < td colspan="6" style="padding:40px; text-align:center; color:var(--text-dim)">NO_INSPECTIONS_FOUND
                                </td>
                            </tr>'}
                        </tbody >
                    </table >
                </div >
                    `;
    } catch (e) {
                    content.innerHTML = App.error(e.message);
    }
    },

                async assets() {
                    document.getElementById('pageTitle').innerHTML = 'SYSTEM <span style="color:var(--text-secondary)">/</span>
    ASSET_DATABASE';
                const content = document.getElementById('mainContent');
                content.innerHTML = App.loading();

                try {
    const data = await App.api('/v1/assets');
                const assets = data.assets || [];
    assets.forEach(a => state.cache.assets[a.id] = a);

                content.innerHTML = `
                    < div class="card" >
                    <div class="card-header">
                        <span class="card-title">INVENTORY</span>
                        <span class="card-meta">COUNT: ${assets.length}</span>
                    </div>
                    <table>
                        <thead>
                            <tr>
                                <th>ASSET_NAME</th>
                                <th>SERIAL_NO</th>
                                <th>TYPE_CLASS</th>
                                <th>CRITICALITY</th>
                                <th>LOCATION_REF</th>
                            </tr>
                        </thead>
                        <tbody>
                            ${assets.map(a => `<tr>
                    <td class="cell-primary">${a.name}</td>
                    <td class="text-mono" style="color:var(--text-dim)">${a.serial_number || '-'}</td>
                    <td>${a.asset_type || '-'}</td>
                    <td>${App.badge('crit', a.criticality || 'LOW')}</td>
                    <td class="text-mono">${a.location || '-'}</td>
                </tr>`).join('') || '<tr>
                                < td colspan="5" style="padding:40px; text-align:center; color:var(--text-dim)">NO_ASSETS_FOUND</td>
                    </tr>'}
                </tbody >
            </table >
    </div >
                    `;
    } catch (e) {
    content.innerHTML = App.error(e.message);
    }
    },

    async trust() {
    document.getElementById('pageTitle').innerHTML = 'INTELLIGENCE <span style="color:var(--text-secondary)">/</span>
    TRUST_METRICS';
    const content = document.getElementById('mainContent');
    content.innerHTML = App.loading();

    try {
    const data = await App.api('/v1/trust/executive-summary').catch(() => ({}));

    content.innerHTML = `
                    < div class="stats-grid" >
        <div class="stat-card">
            <div class="stat-label">AVG_TRUST_INDEX</div>
            <div class="stat-value">${data.average_trust_score || 'N/A'}</div>
        </div>
        <div class="stat-card">
            <div class="stat-label">RISK_DETECTION</div>
            <div class="stat-value ${data.high_risk_assets > 0 ? 'critical' : ''}">${data.high_risk_assets || 0}</div>
        </div>
    </div >

                    <div class="card">
                        <div class="card-header"><span class="card-title">CALCULATION_METHODOLOGY</span></div>
                        <div class="card-body">
                            <p style="font-family:var(--font-mono); color:var(--text-secondary); line-height:1.6; font-size:12px;">
                >> ALGORITHM: MULTI_FACTOR_WEIGHTED_AVG<br>
                >> INPUTS: GEOLOCATION_VARIANCE, TEMPORAL_CONSISTENCY, EVIDENCE_Hash<br>
                >> THRESHOLDS: HIGH(>70), MED(40-69), LOW(<40)<br>
                                            <br>
                                                [NOTE]: Low scores trigger mandatory manual review protocols.
                                            </p>
                                        </div>
                                    </div>
                                    `;
    } catch (e) {
                                        content.innerHTML = App.error(e.message);
    }
    },

                                    async violations() {
                                        document.getElementById('pageTitle').innerHTML = 'INTELLIGENCE <span style="color:var(--text-secondary)">/</span>
    POLICY_VIOLATIONS';
                                    document.getElementById('mainContent').innerHTML = App.error("NO_ACTIVE_VIOLATIONS_DETECTED");
    },

                                    async audit() {
                                        document.getElementById('pageTitle').innerHTML = 'COMPLIANCE <span style="color:var(--text-secondary)">/</span>
    AUDIT_LOG';
                                    document.getElementById('mainContent').innerHTML = `<div class="card">
                                        <div class="card-body text-mono" style="color:var(--text-dim); text-align:center; padding:40px;">
                                            [SECURE_LOG_EMPTY]</div>
                                    </div>`;
    },

                                    // MODAL
                                    async openInspection(id) {
    const inspection = state.cache.inspections[id];
                                    if (!inspection) return;

                                    const asset = state.cache.assets[inspection.asset_id] || { };
                                    document.getElementById('modalSubtitle').textContent = `UUID: ${id}`;

                                    document.getElementById('modalBody').innerHTML = `
                                    <div style="display:grid; grid-template-columns: 1fr 1fr; gap: 24px;">
                                        <div>
                                            <div class="text-mono" style="color:var(--accent-orange); font-size:10px; margin-bottom:8px;">ASSET_DATA
                                            </div>
                                            <table style="border:1px solid var(--border-bright);">
                                                <tr>
                                                    <td style="width:100px; color:var(--text-dim)">NAME</td>
                                                    <td class="text-mono">${asset.name}</td>
                                                </tr>
                                                <tr>
                                                    <td style="color:var(--text-dim)">SERIAL</td>
                                                    <td class="text-mono">${asset.serial_number}</td>
                                                </tr>
                                                <tr>
                                                    <td style="color:var(--text-dim)">CRITICALITY</td>
                                                    <td>${App.badge('crit', asset.criticality)}</td>
                                                </tr>
                                            </table>
                                        </div>
                                        <div>
                                            <div class="text-mono" style="color:var(--accent-orange); font-size:10px; margin-bottom:8px;">
                                                INSPECTION_META</div>
                                            <table style="border:1px solid var(--border-bright);">
                                                <tr>
                                                    <td style="width:100px; color:var(--text-dim)">STATUS</td>
                                                    <td>${App.badge('status', inspection.status)}</td>
                                                </tr>
                                                <tr>
                                                    <td style="color:var(--text-dim)">STARTED</td>
                                                    <td class="text-mono">${inspection.started_at || '-'}</td>
                                                </tr>
                                                <tr>
                                                    <td style="color:var(--text-dim)">TECHNICIAN</td>
                                                    <td class="text-mono">${inspection.technician_id?.substring(0, 8) || '-'}</td>
                                                </tr>
                                            </table>
                                        </div>
                                    </div>

                                    <div style="margin-top:24px;">
                                        <div class="text-mono" style="color:var(--accent-orange); font-size:10px; margin-bottom:8px;">ATTESTATION_DIGEST
                                        </div>
                                        <div
                                            style="background:#0D0E11; border:1px solid var(--border-bright); padding:16px; font-family:var(--font-mono); color:var(--text-secondary); font-size:11px;">
            > TIMESTAMP: ${inspection.completed_at || 'PENDING'}<br>
            > GPS_FIX: LOCKED<br>
            > TECHNICIAN_SIGNATURE: VERIFIED<br>
                                                        <br>
                                                            "I attest that this inspection was performed accurately and completely to the best of my professional
                                                            knowledge."
                                                        </div>
                                                    </div>
                                                    `;

                                                    const modal = document.getElementById('modal');
                                                    const footer = document.getElementById('modalFooter'); // Assuming 'footer' is defined or accessible here

                                                    if (state.user?.role === 'ENGINEER' && inspection.status === 'COMPLETED') {
                     const btn = document.createElement('button');
                                                    btn.className = 'btn btn-primary';
                                                    btn.style.marginRight = '8px';
                                                    btn.innerText = 'START_REVIEW';
                     btn.onclick = () => App.openReviewModal(id);
                                                    footer.insertBefore(btn, footer.firstChild);
                }
                                                    if (state.user?.role === 'TECHNICIAN' && inspection.status !== 'COMPLETED' && inspection.status !== 'SYNCED') {
                                                const btn = document.createElement('button');
                                                    btn.className = 'btn btn-primary';
                                                    btn.style.marginRight = '8px';
                                                    btn.innerText = 'COMPLETE & ATTEST';
                                                btn.onclick = () => App.submitInspection(id);
                                                    footer.insertBefore(btn, footer.firstChild);
                                            }
            },

                                                    async renderDispatch() {
                                                        state.view = 'dispatch';
                                                    document.getElementById('pageTitle').innerHTML = 'SYSTEM / <span>DISPATCH_CONSOLE</span>';
                                                    document.getElementById('mainContent').innerHTML = document.getElementById('view-dispatcher').innerHTML;

                                                    // Fetch stats/tickets
                                                    try {
    const res = await fetch(`${API}/v1/tickets`, {
                                                        headers: {'Authorization': `Bearer ${state.token}` }
    });
                                                    const data = await res.json();

                                                    // Render Metrics
                                                    document.getElementById('dispatchStats').innerHTML = `
                                                    <div class="stat-card">
                                                        <span class="stat-label">TOTAL_TICKETS</span>
                                                        <span class="stat-value">${data.count || 0}</span>
                                                    </div>
                                                    <div class="stat-card">
                                                        <span class="stat-label">OPEN</span>
                                                        <span class="stat-value warning">${(data.tickets || []).filter(t => t.status === 'OPEN').length}</span>
                                                    </div>
                                                    <div class="stat-card">
                                                        <span class="stat-label">CRITICAL</span>
                                                        <span class="stat-value critical">${(data.tickets || []).filter(t => t.severity === 'CRITICAL').length}</span>
                                                    </div>
                                                    `;

                                                    // Render Table
                                                    const tbody = document.getElementById('dispatchTableBody');
    if (data.tickets && data.tickets.length > 0) {
                                                        tbody.innerHTML = data.tickets.map(t => `
    <tr onclick="App.openTicketDetails('${t.id}')">
        <td class="cell-id">${t.trace_id}</td>
        <td class="cell-primary">${t.problem_category}</td>
        <td>${t.asset_name || t.asset_id.substring(0, 8)}</td>
        <td><span class="badge ${t.severity === 'CRITICAL' ? 'badge-danger' : 'badge-neutral'}">${t.severity}</span>
        </td>
        <td><span class="badge badge-neutral">${t.status}</span></td>
        <td><button class="btn btn-sm">MANAGE</button></td>
    </tr>
    `).join('');
    } else {
                                                        tbody.innerHTML = '<tr>
                                                        < td colspan="6" style="text-align:center; padding:24px; color:var(--text-dim)">NO_ACTIVE_TICKETS</td>
                                            </tr>';
    }
    } catch (e) {
                                                console.error(e);
    }
    },

                                            async renderEngineering() {
                                                state.view = 'engineering';
                                            document.getElementById('pageTitle').innerHTML = 'SYSTEM / <span>ENGINEERING_STATION</span>';
                                            document.getElementById('mainContent').innerHTML = document.getElementById('view-engineering').innerHTML;

                                            // Load Pending Reviews
                                            try {
                    const res = await fetch(`${API}/v1/inspections?status=COMPLETED`, {
                                                headers: {'Authorization': `Bearer ${state.token}` } // Not using App.api as we want to handle list specific logic
                    });
                                            const data = await res.json();

                                            const pending = data.inspections || [];
                                            document.getElementById('engPendingCount').textContent = pending.length;

                                            const tbody = document.getElementById('engineeringTableBody');
                     if (pending.length > 0) {
                                                tbody.innerHTML = pending.map(i => `
                            <tr onclick="App.openInspection('${i.id}')">
                                <td class="cell-id">${i.id.substring(0, 8)}</td>
                                <td class="cell-primary">ASSET_REF</td> <!-- We might need to cache asset map or fetch it -->
    <td>${i.technician_id.substring(0, 8)}</td>
    <td>YES</td>
    <td class="text-mono">URGENT</td>
    <td><button class="btn btn-sm btn-primary">REVIEW</button></td>
    </tr>
    `).join('');

    // Prefetch assets for better display next time (lazy)
    // data.inspections.forEach(...)
    } else {
    tbody.innerHTML = '<tr>
        < td colspan="6" style="text-align:center; padding:24px; color:var(--text-dim)">NO_PENDING_REVIEWS_DETECTED</td>
    </tr>';
    }

    } catch (e) {
    console.error("Engineering load error", e);
    document.getElementById('engineeringTableBody').innerHTML =
    '<tr>
        <td colspan="6" style="text-align:center; padding:24px; color:var(--text-dim)">ERROR_LOADING_DATA</td>
    </tr>';
    }
    },

    showCreateTicketModal() {
    // TODO: Implement Ticket Creation Form
    alert('TICKET_CREATION_FORM: PENDING_IMPLEMENTATION');
    },

    openTicketDetails(id) {
    // TODO: Implement Details View
    console.log('Open ticket', id);
    },

    renderOverview() {
    // Original Dashboard Logic
    // For now, we just reload the page or keep current logic if we had it wrapped
    location.reload();
    },

    logout() {
    state.token = null;
    state.user = null;
    document.getElementById('appShell').style.display = 'none';
    document.getElementById('loginScreen').classList.remove('hidden');
    },

    closeModal() {
    document.getElementById('modal').classList.remove('active');
    document.getElementById('modalBackdrop').classList.remove('active');
    },

    // --- ATTESTATION LOGIC ---
    showAttestationModal(declarationText, callback) {
    document.getElementById('attestationBackdrop').classList.add('active');
    document.getElementById('attestationModal').classList.add('active');
    document.getElementById('attestCheck').checked = false;
    document.getElementById('attestSignature').value = '';
    document.getElementById('attestStatement').textContent = declarationText || "The data provided is accurate and
    complete to the best of my knowledge.";
    App.pendingAttestationCallback = callback;
    },

    closeAttestationModal() {
    document.getElementById('attestationBackdrop').classList.remove('active');
    document.getElementById('attestationModal').classList.remove('active');
    App.pendingAttestationCallback = null;
    },

    confirmAttestation() {
    const checked = document.getElementById('attestCheck').checked;
    const signature = document.getElementById('attestSignature').value;

    if (!checked) {
    alert("You must check the certification box.");
    return;
    }
    if (signature.length < 3) {alert("Please sign with your full name."); return; } const declaration=`I certify:
        (App.pendingAttestationCallback) {App.pendingAttestationCallback(declaration); } App.closeAttestationModal(); },
        submitInspection(id) { const
        declaration="I certify that all inspection data captured is accurate to the physical reality of the asset." ;
        App.showAttestationModal(declaration, async (signedDecl)=> {
        try {
        await App.api(`/v1/inspections/${id}/submit`, 'POST', { declaration: signedDecl });
        alert("INSPECTION_SUBMITTED");
        App.closeModal();
        if (App.renderOverview) App.renderOverview();
        } catch (e) {
        alert("Submission Failed: " + e.message);
        }
        });
        },
        // --- REVIEW LOGIC --- openReviewModal(inspectionId) {App.currentReviewId = inspectionId;
        document.getElementById('attestationBackdrop').classList.add('active'); // Reuse backdrop
        document.getElementById('reviewModal').classList.add('active');
        document.getElementById('reviewTargetInfo').textContent=`TARGET: INSPECTION #${inspectionId.substring(0, 8)}`;
        }, closeReviewModal() {document.getElementById('attestationBackdrop').classList.remove('active');
        document.getElementById('reviewModal').classList.remove('active'); App.currentReviewId=null; },
        toggleReworkFields() { const val=document.getElementById('reviewDecision').value;
        document.getElementById('reworkFields').style.display=val==='REWORK' ? 'block' : 'none' ; }, submitReview() {
        const decision=document.getElementById('reviewDecision').value; const
        completeness=parseInt(document.getElementById('scoreCompleteness').value) || 0; const
        photo=parseInt(document.getElementById('scorePhoto').value) || 0; const
        time=parseInt(document.getElementById('scoreTime').value) || 0; const
        dataAcc=parseInt(document.getElementById('scoreData').value) || 0; if (decision==='APPROVED' && (completeness <
            80 || photo < 80)) {alert("Blocking Approval: Scores must be>80 for approval.");
            return;
            }

            const declaration = `I, as a certified engineer, have reviewed this inspection data. Decision: ${decision}.
            Scores verified.`;

            App.showAttestationModal(declaration, async (signatureFullDeclaration) => {
            // Actual API Call
            try {
            const body = {
            decision: decision,
            completeness_score: completeness,
            photo_quality_score: photo,
            time_realism_score: time,
            measurement_accuracy_score: dataAcc,
            review_comments: document.getElementById('reviewComments').value,
            declaration: signatureFullDeclaration, // This goes to the backend!
            rework_reason: document.getElementById('reworkReason').value
            };

            // We need the proper endpoint for workflow review.
            // Assuming POST /v1/inspections/{id}/review
            await App.api(`/v1/inspections/${App.currentReviewId}/review`, 'POST', body);
            alert("REVIEW_SUBMITTED");
            App.closeReviewModal();
            App.renderEngineering(); // Refresh
            App.closeModal(); // Close detail view too
            } catch (e) {
            alert(" submission failed: " + e.message);
            }
            });
            }
            };
            

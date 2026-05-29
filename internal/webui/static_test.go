package webui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandler_ServesAdminDashboardWithQuickControls(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("expected html content type, got %q", ct)
	}
	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		"id=\"session-search\"",
		"id=\"sessions-search\"",
		"id=\"refresh-all\"",
		"id=\"view-sessions\"",
		"id=\"stat-pending\"",
		"id=\"session-drawer\"",
		"id=\"session-drawer-title\"",
		"id=\"session-drawer-history\"",
		"id=\"session-drawer-commands\"",
		"id=\"session-drawer-approvals\"",
		"apiPut('/api/v1/projects/'",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected dashboard to contain %q", want)
		}
	}
}

func TestHandler_ServesGlobalSearchWithSafeJumpActions(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		"let selectedSessionId = null;",
		"let selectedSessionData = null;",
		`id="stat-cron"`,
		"async function openSessionDetails(id)",
		"showView('sessions');",
		"await selectSession(id);",
		`onclick="openSessionDetails(' + jsArg(s.ID) + ')"`,
		`onclick="openSessionDetails(' + jsArg(c.SessionID || '') + ')"`,
		`onclick="openSessionDetails(' + jsArg(r.SessionID || '') + ')"`,
		`onclick="showView(&quot;chat&quot;);openChat(' + jsArg(s.ID) + ')"`,
		`onclick="showView(&quot;projects&quot;)"`,
		`onclick="showView(&quot;users&quot;)"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected dashboard to contain %q", want)
		}
	}
	for _, bad := range []string{
		`onclick="showView('chat');openChat('`,
		`onclick="showView('projects')"`,
		`onclick="showView('users')"`,
	} {
		if strings.Contains(html, bad) {
			t.Fatalf("dashboard contains unsafe or stale snippet %q", bad)
		}
	}
}

func TestHandler_ServesApprovalResolutionControls(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		"function resolveApproval(",
		"apiPost('/api/v1/approvals/resolve'",
		"decision: decision",
		"approval_id: approvalID",
		"session_id: sessionID",
		"reason: reason",
		`onclick="resolveApproval(' + jsArg(r.ID) + ', ' + jsArg(r.SessionID || '') + ', &quot;approved&quot;)"`,
		`onclick="resolveApproval(' + jsArg(r.ID) + ', ' + jsArg(r.SessionID || '') + ', &quot;rejected&quot;)"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected dashboard to contain approval resolution snippet %q", want)
		}
	}
}

func TestHandler_ServesClickableSessionIdsInTables(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		`onclick="openSessionDetails(' + jsArg(r.SessionID) + ')"`,
		`onclick="openSessionDetails(' + jsArg(c.SessionID) + ')"`,
		`class="mono clickable"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected dashboard to contain clickable session snippet %q", want)
		}
	}
}

func TestHandler_ServesCommandAuditSessionNameSearch(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		"function commandMatches(c, q, sessionsByID)",
		"const sessionsByID = new Map",
		"api('/api/v1/sessions')",
		"sess.Name",
		"sess.ProjectName",
		"sess.AgentType",
		"(commandData.commands || []).filter(c => commandMatches(c, q, sessionsByID))",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected command audit search support snippet %q", want)
		}
	}
}

func TestHandler_ServesProjectCreationControls(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		`onclick="newProject()"`,
		`id="edit-project-name-row"`,
		`id="edit-project-name"`,
		"function newProject()",
		"let projectEditorMode = 'edit';",
		"apiPost('/api/v1/projects', payload)",
		"apiPut('/api/v1/projects/' + encodeURIComponent(name), payload)",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected dashboard to contain project creation snippet %q", want)
		}
	}
}

func TestHandler_ServesProjectDeletionControls(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		"async function apiDelete(path)",
		"function deleteProject(name)",
		"apiDelete('/api/v1/projects/' + encodeURIComponent(name))",
		`onclick="deleteProject(' + jsArg(p.Name) + ')"`,
		"Delete project ",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected dashboard to contain project deletion snippet %q", want)
		}
	}
}

func TestHandler_ServesCronCreationAndDeletionControls(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		`onclick="newCronJob()"`,
		`id="cron-editor"`,
		`id="edit-cron-name"`,
		`id="edit-cron-schedule"`,
		`id="edit-cron-session"`,
		`id="edit-cron-content"`,
		`id="edit-cron-muted"`,
		`id="edit-cron-type"`,
		"function newCronJob(id, name)",
		"function saveCronJob()",
		"apiPost('/api/v1/cron', payload)",
		"name: document.getElementById('edit-cron-name').value.trim()",
		"cron: document.getElementById('edit-cron-schedule').value.trim()",
		"session_id: document.getElementById('edit-cron-session').value.trim()",
		"content: document.getElementById('edit-cron-content').value.trim()",
		"type: document.getElementById('edit-cron-type').value",
		"muted: document.getElementById('edit-cron-muted').checked",
		"function deleteCronJob(id)",
		"apiDelete('/api/v1/cron?id=' + encodeURIComponent(id))",
		`onclick="deleteCronJob(' + jsArg(j.ID) + ')"`,
		"Delete cron job ",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected dashboard to contain cron creation/deletion snippet %q", want)
		}
	}
}

func TestHandler_ServesSessionAwareCronScheduling(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		`id="edit-cron-session-select"`,
		`onchange="selectCronSession()"`,
		"function renderCronSessionOptions(sessions, selectedID)",
		"function selectCronSession()",
		"async function loadCronSessionOptions(selectedID)",
		"api('/api/v1/sessions')",
		"function scheduleCronForSession(id, name)",
		"showView('cron');",
		"newCronJob(id, name);",
		`onclick="scheduleCronForSession(' + jsArg(s.ID) + ', ' + jsArg(s.Name || '') + ')"`,
		`onclick="scheduleCronForSession(selectedSessionId, selectedSessionData && selectedSessionData.Name)"`,
		"document.getElementById('edit-cron-session-select').value = id || '';",
		"document.getElementById('edit-cron-name').value = name ? ('Schedule for ' + name) : '';",
		"renderCronSessionOptions(activeSessions, id || '')",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected dashboard to contain session-aware cron snippet %q", want)
		}
	}
}

func TestHandler_ServesSessionCreationAndStartControls(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		`id="new-session-name"`,
		`id="new-session-agent"`,
		`id="new-session-start"`,
		`onclick="createSession()"`,
		"async function loadSessionAgents()",
		"api('/api/v1/agents')",
		"function renderSessionAgentOptions(agents)",
		"async function createSession()",
		"apiPost('/api/v1/sessions', payload)",
		"name: document.getElementById('new-session-name').value.trim()",
		"agent_type: document.getElementById('new-session-agent').value",
		"created_by: 'web-admin'",
		"start: document.getElementById('new-session-start').checked",
		"function canStartSession(s)",
		"async function startSession(id)",
		"apiPost('/api/v1/sessions/' + encodeURIComponent(id) + '/start', {})",
		`canStartSession(s) ? '<button class="btn btn-primary btn-small" onclick="startSession(' + jsArg(s.ID) + ')">Start</button> ' : ''`,
		"loadSessionAgents();",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected dashboard to contain session creation/start snippet %q", want)
		}
	}
}

func TestHandler_ServesSessionLifecycleControls(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		"function protectedBadge(s)",
		"async function renameSession(id, currentName)",
		"async function cloneSession(id, currentName)",
		"async function toggleSessionProtection(id, protect)",
		"async function deleteSession(id, currentName)",
		"apiPost('/api/v1/sessions/' + encodeURIComponent(id) + '/rename'",
		"apiPost('/api/v1/sessions/' + encodeURIComponent(id) + '/clone'",
		"apiPost('/api/v1/sessions/' + encodeURIComponent(id) + (protect ? '/protect' : '/unprotect'), {})",
		"apiDelete('/api/v1/sessions/' + encodeURIComponent(id))",
		`onclick="renameSession(' + jsArg(s.ID) + ', ' + jsArg(s.Name || '') + ')"`,
		`onclick="cloneSession(' + jsArg(s.ID) + ', ' + jsArg(s.Name || '') + ')"`,
		`onclick="toggleSessionProtection(' + jsArg(s.ID) + ', ' + (s.Protected ? 'false' : 'true') + ')"`,
		`onclick="deleteSession(' + jsArg(s.ID) + ', ' + jsArg(s.Name || '') + ')"`,
		"protectedBadge(s)",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected dashboard to contain session lifecycle snippet %q", want)
		}
	}
}

func TestHandler_ServesSystemInventoryView(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rr := httptest.NewRecorder()

	Handler().ServeHTTP(rr, req)

	body, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		`data-view="system"`,
		`id="view-system"`,
		`id="system-health-content"`,
		`id="system-platforms-content"`,
		`id="system-agents-content"`,
		`onclick="loadSystem()"`,
		"system: ['System', 'Health, platforms and agent inventory']",
		"async function loadSystem()",
		"api('/healthz')",
		"api('/readyz')",
		"api('/api/v1/platforms')",
		"api('/api/v1/agents')",
		"renderSystemList('system-platforms-content'",
		"renderSystemList('system-agents-content'",
		"if (name === 'system') loadSystem();",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected dashboard to contain system inventory snippet %q", want)
		}
	}
}

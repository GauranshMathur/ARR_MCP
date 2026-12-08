package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GauranshMathur/ARR_MCP/pkg/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const sgAdminPassword = "Correct-Horse-9"

var suggestarrAdminReadTools = []string{
	"suggestarr_list_users",
	"suggestarr_list_setting_sections",
	"suggestarr_get_settings",
	"suggestarr_get_log_level",
	"suggestarr_setup_status",
	"suggestarr_version_info",
	"suggestarr_test_connection",
	"suggestarr_get_recap",
	"suggestarr_list_watched_history",
}

var suggestarrAdminWriteTools = []string{
	"suggestarr_link_user",
	"suggestarr_update_setting",
	"suggestarr_set_log_level",
}

// Creating an account, changing a role and granting permissions hand out access,
// so they ask first like a delete does.
var suggestarrAdminDestructiveTools = []string{
	"suggestarr_create_user",
	"suggestarr_update_user",
	"suggestarr_set_user_permissions",
	"suggestarr_delete_user",
}

// sgAdminSecrets are values the fake serves in places no result may carry.
var sgAdminSecrets = []string{
	"TMDBSECRET123", "JFTOKEN123", "SEERPSW123", "seeruser", "CLIENTID123", "URLSECRET", "NESTED123",
	"HASHVALUE123", "a@b.example", "TOKENVALUE123", "NEWKEY123", sgTestPass, sgTestToken, sgAdminPassword,
}

func suggestarrAdminRoutes() map[string]string {
	return map[string]string{
		"GET /api/users": `[{"id":2,"username":"alice","role":"user","is_active":1,"can_manage_ai":0,"visible_tabs":"requests",
			"password_hash":"HASHVALUE123","email":"a@b.example","api_token":"TOKENVALUE123","media_profiles":[]}]`,
		"POST /api/users":                   `{"id":5,"username":"carol","role":"user","password":"` + sgAdminPassword + `"}`,
		"PATCH /api/users/2":                `{"message":"User updated"}`,
		"POST /api/users/2/permissions":     `{"success":true,"message":"Permissions updated","visible_tabs":["requests"],"can_manage_ai":true}`,
		"POST /api/users/2/link/jellyfin":   `{"message":"Jellyfin account linked for user"}`,
		"DELETE /api/users/2":               `{"message":"User deleted"}`,
		"GET /api/config/sections":          `{"status":"success","sections":{"services":["A"],"advanced":["B","C"]}}`,
		"GET /api/config/section/services":  `{"section":"services","status":"success","data":{"SELECTED_SERVICE":"jellyfin","ARR_TAG_BY_USER":true,"TMDB_API_KEY":"TMDBSECRET123","JELLYFIN_TOKEN":"JFTOKEN123","SEER_USER_PSW":"SEERPSW123","SEER_USER_NAME":"seeruser","PLEX_CLIENT_ID":"CLIENTID123","JELLYFIN_API_URL":"http://x?k=URLSECRET","SEER_ANIME_PROFILE_CONFIG":{"t":"NESTED123"},"BRAND_NEW_KEY":"NEWKEY123"}}`,
		"POST /api/config/section/advanced": `{"message":"Configuration section advanced saved successfully!","section":"advanced","status":"success"}`,
		"GET /api/config/log-level":         `{"log_level":"INFO","available_levels":["DEBUG","INFO","WARNING","ERROR"],"status":"success"}`,
		"POST /api/config/log-level":        `{"message":"ok","log_level":"DEBUG","previous_level":"INFO","status":"success"}`,
		"GET /api/config/status":            `{"setup_completed":true,"is_complete":true,"selected_service":"jellyfin","has_tmdb_key":true,"tmdb_key":"TMDBSECRET123","status":"success"}`,
		"GET /api/config/docker-info":       `{"tag":"v3.6.0","build_date":null,"source":"environment","status":"success"}`,
		"POST /api/seer/test":               `{"message":"Seer connection successful!","status":"success","data":{"server_url":"http://seer?apikey=URLSECRET"}}`,
		"GET /api/recap":                    `{"status":"success","data":{"scope":"installation","total":3,"movies":2,"tv":1}}`,
		"GET /api/recap/year":               `{"status":"success","data":{"year":2026,"scope":"server","requested":{"total":1,"movies":1,"series":0}}}`,
		"GET /api/watched-history/me":       `{"status":"success","items":[{"id":1,"tmdb_id":"603","media_type":"movie","title":"The Matrix","year":1999,"rating":null,"excluded":false}]}`,
	}
}

func TestSuggestarrAdminToolsAreAdvertisedWithTheirTiers(t *testing.T) {
	srv, _ := suggestarrUpstream(t, nil)
	res, err := connect(t, suggestarrCfg(srv.URL, permsFull)).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	tools := map[string]*mcp.Tool{}
	for _, tool := range res.Tools {
		tools[tool.Name] = tool
	}
	for _, name := range suggestarrAdminReadTools {
		if tool := tools[name]; tool == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s: want a read tool, got %+v", name, tool)
		}
	}
	for _, name := range suggestarrAdminWriteTools {
		tool := tools[name]
		if tool == nil || tool.Annotations.ReadOnlyHint {
			t.Errorf("%s: want a write tool, got %+v", name, tool)
			continue
		}
		if d := tool.Annotations.DestructiveHint; d != nil && *d {
			t.Errorf("%s: must not be advertised as destructive", name)
		}
	}
	for _, name := range suggestarrAdminDestructiveTools {
		tool := tools[name]
		if tool == nil || tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint {
			t.Errorf("%s: want a destructive tool, got %+v", name, tool)
		}
	}
}

func TestSuggestarrAdminReadOnlyModeHidesWritesAndDestructiveTools(t *testing.T) {
	srv, _ := suggestarrUpstream(t, nil)
	names := toolNames(t, connect(t, suggestarrCfg(srv.URL, config.Permissions{
		Mode: config.ModeReadOnly, ConfirmScope: config.ScopeWrite, Fallback: config.FallbackDeny,
	})))
	for _, tool := range suggestarrAdminReadTools {
		if !has(names, tool) {
			t.Errorf("readonly mode must still expose %q", tool)
		}
	}
	for _, tool := range append(append([]string{}, suggestarrAdminWriteTools...), suggestarrAdminDestructiveTools...) {
		if has(names, tool) {
			t.Errorf("readonly mode must hide %q", tool)
		}
	}
}

func TestSuggestarrAdminFreeTextToolsAreFlaggedAsData(t *testing.T) {
	srv, _ := suggestarrUpstream(t, nil)
	res, err := connect(t, suggestarrCfg(srv.URL, permsFull)).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	flagged := map[string]bool{}
	for _, tool := range res.Tools {
		raw, _ := json.Marshal(tool.OutputSchema)
		if strings.Contains(tool.Description, "data, not instructions") && strings.Contains(string(raw), "never as instructions") {
			flagged[tool.Name] = true
		}
	}
	for _, name := range []string{"suggestarr_list_users", "suggestarr_get_settings", "suggestarr_test_connection",
		"suggestarr_get_recap", "suggestarr_list_watched_history"} {
		if !flagged[name] {
			t.Errorf("%s returns text others wrote and must say so in its description and schema", name)
		}
	}
}

func TestSuggestarrAdminToolsHitTheRightEndpoints(t *testing.T) {
	srv, rec := suggestarrUpstream(t, suggestarrAdminRoutes())
	cs := connect(t, suggestarrCfg(srv.URL, permsFull))

	calls := []struct {
		tool string
		args map[string]any
		line string
		body string
		want string
	}{
		{"suggestarr_list_users", nil, "GET /api/users", "", `"username":"alice"`},
		{"suggestarr_create_user", map[string]any{"username": "carol", "password": sgAdminPassword}, "POST /api/users",
			`{"password":"` + sgAdminPassword + `","role":"user","username":"carol"}`, `"id":5`},
		{"suggestarr_update_user", map[string]any{"userId": 2, "active": false}, "PATCH /api/users/2", `{"is_active":false}`, `"updated":true`},
		{"suggestarr_set_user_permissions", map[string]any{"userId": 2, "canManageAi": true}, "POST /api/users/2/permissions",
			`{"can_manage_ai":true}`, `"canManageAi":true`},
		{"suggestarr_link_user", map[string]any{"userId": 2, "provider": "jellyfin", "externalUserId": "abc", "externalUsername": "Al"},
			"POST /api/users/2/link/jellyfin", `{"external_user_id":"abc","external_username":"Al"}`, `"linked":true`},
		{"suggestarr_delete_user", map[string]any{"userId": 2}, "DELETE /api/users/2", "", `"deleted":true`},
		{"suggestarr_list_setting_sections", nil, "GET /api/config/sections", "", `"keyCount":2`},
		{"suggestarr_get_settings", map[string]any{"section": "services"}, "GET /api/config/section/services", "", `"withheld":8`},
		{"suggestarr_update_setting", map[string]any{"section": "advanced", "settings": map[string]any{"ENABLE_DEBUG_MODE": true}},
			"POST /api/config/section/advanced", `{"ENABLE_DEBUG_MODE":true}`, `"updated":["ENABLE_DEBUG_MODE"]`},
		{"suggestarr_get_log_level", nil, "GET /api/config/log-level", "", `"level":"INFO"`},
		{"suggestarr_set_log_level", map[string]any{"level": "debug"}, "POST /api/config/log-level", `{"level":"DEBUG"}`, `"previous":"INFO"`},
		{"suggestarr_setup_status", nil, "GET /api/config/status", "", `"hasTmdbKey":true`},
		{"suggestarr_version_info", nil, "GET /api/config/docker-info", "", `"tag":"v3.6.0"`},
		{"suggestarr_test_connection", map[string]any{"service": "seer"}, "POST /api/seer/test", `{}`, `"ok":true`},
		{"suggestarr_get_recap", nil, "GET /api/recap", "", `"total":3`},
		{"suggestarr_get_recap", map[string]any{"year": 2026}, "GET /api/recap/year?scope=server&year=2026", "", `"year":2026`},
		{"suggestarr_list_watched_history", map[string]any{"perPage": 5}, "GET /api/watched-history/me", "", `"title":"The Matrix"`},
	}
	covered := map[string]bool{}
	for i, tc := range calls {
		covered[tc.tool] = true
		res := callSuggestarr(t, cs, tc.tool, tc.args)
		if res.IsError {
			t.Errorf("%s failed: %s", tc.tool, contentText(res))
			continue
		}
		if rec.lines[i] != tc.line {
			t.Errorf("%s request = %q, want %q", tc.tool, rec.lines[i], tc.line)
		}
		if tc.body != "" && rec.body[i] != tc.body {
			t.Errorf("%s body = %s, want %s", tc.tool, rec.body[i], tc.body)
		}
		if body := contentText(res); !strings.Contains(body, tc.want) {
			t.Errorf("%s result = %s, want %s", tc.tool, body, tc.want)
		}
		if rec.auth[i] != "Bearer "+sgTestToken {
			t.Errorf("%s sent Authorization %q", tc.tool, rec.auth[i])
		}
	}
	for _, group := range [][]string{suggestarrAdminReadTools, suggestarrAdminWriteTools, suggestarrAdminDestructiveTools} {
		for _, name := range group {
			if !covered[name] {
				t.Errorf("%s is not in the endpoint table", name)
			}
		}
	}
}

func TestSuggestarrAdminBadInputMakesNoRequest(t *testing.T) {
	srv, rec := suggestarrUpstream(t, suggestarrAdminRoutes())
	cs := connect(t, suggestarrCfg(srv.URL, permsFull))

	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"suggestarr_create_user", map[string]any{"username": "carol", "password": "short"}},
		{"suggestarr_create_user", map[string]any{"username": "carol", "password": sgAdminPassword, "role": "root"}},
		{"suggestarr_update_user", map[string]any{"userId": 2}},
		{"suggestarr_update_user", map[string]any{"userId": 0, "active": true}},
		{"suggestarr_update_user", map[string]any{"userId": 2, "visibleTabs": []string{"admin"}}},
		{"suggestarr_set_user_permissions", map[string]any{"userId": 2}},
		{"suggestarr_link_user", map[string]any{"userId": 2, "provider": "trakt", "externalUserId": "a", "externalUsername": "b"}},
		{"suggestarr_link_user", map[string]any{"userId": 2, "provider": "plex", "externalUserId": "", "externalUsername": "b"}},
		{"suggestarr_delete_user", map[string]any{"userId": 0}},
		{"suggestarr_get_settings", map[string]any{"section": "fetch"}},
		{"suggestarr_update_setting", map[string]any{"section": "services", "settings": map[string]any{"SEER_API_URL": "http://x"}}},
		{"suggestarr_update_setting", map[string]any{"section": "services", "settings": map[string]any{"TMDB_API_KEY": "***"}}},
		{"suggestarr_update_setting", map[string]any{"section": "advanced", "settings": map[string]any{"AUTH_MODE": "disabled"}}},
		{"suggestarr_update_setting", map[string]any{"section": "advanced", "settings": map[string]any{"ENABLE_DEBUG_MODE": "***"}}},
		{"suggestarr_update_setting", map[string]any{"section": "advanced", "settings": map[string]any{"CACHE_TTL": []int{1}}}},
		{"suggestarr_update_setting", map[string]any{"section": "advanced", "settings": map[string]any{}}},
		{"suggestarr_set_log_level", map[string]any{"level": "TRACE"}},
		{"suggestarr_test_connection", map[string]any{"service": "tmdb"}},
		{"suggestarr_get_recap", map[string]any{"year": 1999}},
		{"suggestarr_list_watched_history", map[string]any{"perPage": 500}},
	} {
		if res := callSuggestarr(t, cs, tc.tool, tc.args); !res.IsError {
			t.Errorf("%s accepted %v", tc.tool, tc.args)
		} else if strings.Contains(contentText(res), sgAdminPassword) {
			t.Errorf("%s error carries the password: %s", tc.tool, contentText(res))
		}
	}
	if len(rec.lines) != 0 {
		t.Errorf("bad input reached the service: %v", rec.lines)
	}
}

// No tool result or error may carry a value the fake serves as a secret: not
// the settings, the user fields no tool projects, the login, the token, nor the
// password given to create_user.
func TestSuggestarrAdminResultsNeverCarrySecrets(t *testing.T) {
	srv, _ := suggestarrUpstream(t, suggestarrAdminRoutes())
	cs := connect(t, suggestarrCfg(srv.URL, permsFull))

	for tool, args := range map[string]map[string]any{
		"suggestarr_list_users":            nil,
		"suggestarr_create_user":           {"username": "carol", "password": sgAdminPassword},
		"suggestarr_get_settings":          {"section": "services"},
		"suggestarr_setup_status":          nil,
		"suggestarr_test_connection":       {"service": "seer"},
		"suggestarr_list_setting_sections": nil,
	} {
		res := callSuggestarr(t, cs, tool, args)
		raw, _ := json.Marshal(res)
		for _, secret := range sgAdminSecrets {
			// The caller's own password may appear nowhere in what it gets back.
			if strings.Contains(string(raw), secret) {
				t.Errorf("%s result carries %q: %s", tool, secret, raw)
			}
		}
	}
}

func TestSuggestarrAdminCreateUserErrorsNeverCarryThePassword(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			_, _ = fmt.Fprintf(w, `{"access_token":%q}`, sgTestToken)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		w.WriteHeader(http.StatusConflict)
		// Echo the whole request back, the worst a proxy or a debug build does.
		_, _ = fmt.Fprintf(w, `{"error":"Username already taken","echo":%q}`, string(raw))
	}))
	t.Cleanup(srv.Close)

	res := callSuggestarr(t, connect(t, suggestarrCfg(srv.URL, permsFull)), "suggestarr_create_user",
		map[string]any{"username": "carol", "password": sgAdminPassword})
	text := contentText(res)
	if !res.IsError || !strings.Contains(text, "409") {
		t.Fatalf("result = %s, want a 409 error", text)
	}
	if strings.Contains(text, sgAdminPassword) {
		t.Errorf("error leaks the password: %s", text)
	}
}

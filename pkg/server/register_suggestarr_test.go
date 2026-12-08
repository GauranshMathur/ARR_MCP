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

const (
	sgTestPass  = "sg-test-password-1234"
	sgTestToken = "sg-jwt.payload0123456789.signature"
)

var suggestarrReadTools = []string{
	"suggestarr_system_status",
	"suggestarr_installation_stats",
	"suggestarr_list_jobs",
	"suggestarr_get_job",
	"suggestarr_list_runs",
	"suggestarr_get_run",
	"suggestarr_list_suggestions",
	"suggestarr_list_requests",
	"suggestarr_request_stats",
}

var suggestarrWriteTools = []string{
	"suggestarr_preview_job",
	"suggestarr_run_job",
	"suggestarr_suggestion_action",
}

func suggestarrCfg(url string, perms config.Permissions) *config.Config {
	return cfgWith(map[string][]config.Instance{
		"suggestarr": {{Name: "main", URL: url, Username: "mcp", Password: sgTestPass, Default: true}},
	}, perms)
}

type suggestarrRecorder struct {
	lines []string
	auth  []string
	body  []string
}

// suggestarrUpstream answers the JSON login with a token and serves routes,
// keyed "METHOD /path", to callers that present it.
func suggestarrUpstream(t *testing.T, routes map[string]string) (*httptest.Server, *suggestarrRecorder) {
	t.Helper()
	rec := &suggestarrRecorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			_, _ = fmt.Fprintf(w, `{"access_token":%q}`, sgTestToken)
			return
		}
		rec.lines = append(rec.lines, r.Method+" "+r.URL.RequestURI())
		rec.auth = append(rec.auth, r.Header.Get("Authorization"))
		b, _ := io.ReadAll(r.Body)
		rec.body = append(rec.body, string(b))
		body, ok := routes[r.Method+" "+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

func callSuggestarr(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	return res
}

func TestSuggestarrToolsAreAdvertisedWithTheirTiers(t *testing.T) {
	srv, _ := suggestarrUpstream(t, nil)
	res, err := connect(t, suggestarrCfg(srv.URL, permsFull)).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	tools := map[string]*mcp.Tool{}
	for _, tool := range res.Tools {
		if strings.HasPrefix(tool.Name, "suggestarr_") {
			tools[tool.Name] = tool
		}
	}
	if want := len(suggestarrReadTools) + len(suggestarrWriteTools); len(tools) != want {
		t.Errorf("suggestarr tools = %d, want %d", len(tools), want)
	}
	for _, name := range suggestarrReadTools {
		if tool := tools[name]; tool == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s: want a read tool, got %+v", name, tool)
		}
	}
	for _, name := range suggestarrWriteTools {
		tool := tools[name]
		if tool == nil || tool.Annotations.ReadOnlyHint {
			t.Errorf("%s: want a write tool, got %+v", name, tool)
			continue
		}
		if d := tool.Annotations.DestructiveHint; d != nil && *d {
			t.Errorf("%s: must not be advertised as destructive", name)
		}
	}
}

func TestSuggestarrReadOnlyModeHidesTheWrites(t *testing.T) {
	srv, _ := suggestarrUpstream(t, nil)
	names := toolNames(t, connect(t, suggestarrCfg(srv.URL, config.Permissions{
		Mode: config.ModeReadOnly, ConfirmScope: config.ScopeWrite, Fallback: config.FallbackDeny,
	})))
	for _, tool := range suggestarrReadTools {
		if !has(names, tool) {
			t.Errorf("readonly mode must still expose %q", tool)
		}
	}
	for _, tool := range suggestarrWriteTools {
		if has(names, tool) {
			t.Errorf("readonly mode must hide %q", tool)
		}
	}
}

// Job names, titles and upstream error text are not written by the operator.
func TestSuggestarrFreeTextToolsAreFlaggedAsData(t *testing.T) {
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
	for _, name := range []string{
		"suggestarr_list_jobs", "suggestarr_get_job", "suggestarr_list_runs", "suggestarr_get_run",
		"suggestarr_list_suggestions", "suggestarr_list_requests", "suggestarr_preview_job", "suggestarr_run_job",
	} {
		if !flagged[name] {
			t.Errorf("%s returns free text and must say so in its description and schema", name)
		}
	}
}

func TestSuggestarrToolsHitTheRightEndpoints(t *testing.T) {
	page := `"meta":{"page":1,"per_page":25,"total":1,"pages":1}`
	srv, rec := suggestarrUpstream(t, map[string]string{
		"GET /api/v1/me":                   `{"data":{"id":3,"username":"mcp","role":"admin"}}`,
		"GET /api/v1/installation/stats":   `{"data":{"jobs":{"total":4},"runs":{"total":2,"by_status":{"failed":1}}}}`,
		"GET /api/v1/jobs":                 `{"data":[{"id":7,"name":"Weekly"}],` + page + `}`,
		"GET /api/v1/jobs/7":               `{"data":{"id":7,"name":"Weekly","filters":{"x":1}}}`,
		"GET /api/v1/runs":                 `{"data":[{"id":41,"job_id":7,"status":"failed"}],` + page + `}`,
		"GET /api/v1/runs/41":              `{"data":{"id":41,"job_id":7,"status":"completed","deliveries":[{"id":9,"status":"failed","retry_count":2,"last_error":"x"}]}}`,
		"GET /api/v1/suggestions":          `{"data":[{"id":123,"tmdb_id":"603","title":"The Matrix"}],` + page + `}`,
		"GET /api/v1/requests":             `{"data":[{"tmdb_id":"603","title":"The Matrix"}],` + page + `}`,
		"GET /api/v1/requests/stats":       `{"data":{"total":290,"this_week":4}}`,
		"POST /api/v1/jobs/7/preview":      `{"data":{"job_id":7,"items":[{"tmdb_id":603,"title":"The Matrix"}]}}`,
		"POST /api/v1/jobs/7/runs":         `{"data":{"id":42,"job_id":7,"status":"queued"}}`,
		"POST /api/v1/suggestions/actions": `{"data":{"action":"approve","updated":1}}`,
	})
	cs := connect(t, suggestarrCfg(srv.URL, permsFull))

	calls := []struct {
		tool string
		args map[string]any
		line string
		want string
	}{
		{"suggestarr_system_status", nil, "GET /api/v1/me", `"role":"admin"`},
		{"suggestarr_installation_stats", nil, "GET /api/v1/installation/stats", `"byStatus":{"failed":1}`},
		{"suggestarr_list_jobs", map[string]any{"enabled": false}, "GET /api/v1/jobs?enabled=false&page=1&per_page=25", `"name":"Weekly"`},
		{"suggestarr_get_job", map[string]any{"jobId": 7}, "GET /api/v1/jobs/7", `"filters"`},
		{"suggestarr_list_runs", map[string]any{"jobId": 7}, "GET /api/v1/runs?job_id=7&page=1&per_page=25", `"jobId":7`},
		{"suggestarr_get_run", map[string]any{"runId": 41}, "GET /api/v1/runs/41", `"retryCount":2`},
		{"suggestarr_list_suggestions", map[string]any{"status": "awaiting_approval", "page": 2}, "GET /api/v1/suggestions?page=2&per_page=25&status=awaiting_approval", `"tmdbId":"603"`},
		{"suggestarr_list_requests", map[string]any{"perPage": 5}, "GET /api/v1/requests?page=1&per_page=5", `"title":"The Matrix"`},
		{"suggestarr_request_stats", nil, "GET /api/v1/requests/stats", `"thisWeek":4`},
		{"suggestarr_preview_job", map[string]any{"jobId": 7}, "POST /api/v1/jobs/7/preview", `"count":1`},
		{"suggestarr_run_job", map[string]any{"jobId": 7}, "POST /api/v1/jobs/7/runs", `"status":"queued"`},
		{"suggestarr_suggestion_action", map[string]any{"action": "approve", "ids": []int{123}}, "POST /api/v1/suggestions/actions", `"updated":1`},
	}
	if len(calls) != len(suggestarrReadTools)+len(suggestarrWriteTools) {
		t.Fatalf("the table covers %d tools, want every one", len(calls))
	}
	for i, tc := range calls {
		res := callSuggestarr(t, cs, tc.tool, tc.args)
		if res.IsError {
			t.Errorf("%s failed: %s", tc.tool, contentText(res))
			continue
		}
		if rec.lines[i] != tc.line {
			t.Errorf("%s request = %q, want %q", tc.tool, rec.lines[i], tc.line)
		}
		if body := contentText(res); !strings.Contains(body, tc.want) {
			t.Errorf("%s result = %s, want %s", tc.tool, body, tc.want)
		}
		if rec.auth[i] != "Bearer "+sgTestToken {
			t.Errorf("%s sent Authorization %q", tc.tool, rec.auth[i])
		}
	}
	if got := rec.body[len(rec.body)-1]; got != `{"action":"approve","ids":[123],"remove_blacklist":false}` {
		t.Errorf("action body = %s", got)
	}
}

func TestSuggestarrBadInputMakesNoRequest(t *testing.T) {
	srv, rec := suggestarrUpstream(t, nil)
	cs := connect(t, suggestarrCfg(srv.URL, permsFull))

	for tool, args := range map[string]map[string]any{
		"suggestarr_get_job":           {"jobId": 0},
		"suggestarr_get_run":           {"runId": -1},
		"suggestarr_run_job":           {"jobId": 0},
		"suggestarr_preview_job":       {"jobId": 0},
		"suggestarr_list_suggestions":  {"status": "pending"},
		"suggestarr_suggestion_action": {"action": "delete", "ids": []int{1}},
	} {
		if res := callSuggestarr(t, cs, tool, args); !res.IsError {
			t.Errorf("%s accepted %v", tool, args)
		}
	}
	if len(rec.lines) != 0 {
		t.Errorf("bad input reached the service: %v", rec.lines)
	}
}

// The SuggestArr account is an administrator. Neither its password nor a token
// may reach a tool result, whether the login is refused or a proxy echoes the
// request back.
func TestSuggestarrErrorsNeverCarryThePasswordOrTheToken(t *testing.T) {
	t.Run("login refused", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprintf(w, `{"error":"Invalid credentials","echo":%q}`, string(raw))
		}))
		t.Cleanup(srv.Close)
		res := callSuggestarr(t, connect(t, suggestarrCfg(srv.URL, permsFull)), "suggestarr_system_status", nil)
		text := contentText(res)
		if !res.IsError || !strings.Contains(text, "suggestarr login returned 401") {
			t.Fatalf("result = %s, want a login error", text)
		}
		if strings.Contains(text, sgTestPass) {
			t.Errorf("error leaks the password: %s", text)
		}
	})

	t.Run("gateway page echoing the token", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/auth/login" {
				_, _ = fmt.Fprintf(w, `{"access_token":%q}`, sgTestToken)
				return
			}
			w.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprintf(w, "upstream failed for %s", r.Header.Get("Authorization"))
		}))
		t.Cleanup(srv.Close)
		res := callSuggestarr(t, connect(t, suggestarrCfg(srv.URL, permsFull)), "suggestarr_system_status", nil)
		text := contentText(res)
		if !res.IsError || !strings.Contains(text, "502") {
			t.Fatalf("result = %s, want a 502 error", text)
		}
		if strings.Contains(text, sgTestToken) {
			t.Errorf("error leaks the token: %s", text)
		}
	})
}

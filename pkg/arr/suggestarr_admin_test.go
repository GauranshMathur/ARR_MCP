package arr

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const adminTestPassword = "Correct-Horse-9"

// adminReply is one canned answer, with the status to send it under.
type adminReply struct {
	status int
	body   string
}

// suggestarrReplying serves each "METHOD /path" with a canned status and body
// behind the same fake login, and answers anything else 404.
func suggestarrReplying(t *testing.T, replies map[string]adminReply) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			_, _ = w.Write([]byte(`{"access_token":"jwt-1.payload0123456789.signature"}`))
			return
		}
		reply, ok := replies[r.Method+" "+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(reply.status)
		_, _ = w.Write([]byte(reply.body))
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, SuggestarrSpec, Credentials{Username: "mcp", Password: "hunter2hunter2"})
}

func lastCall(f *suggestarrFake) string { return f.paths[len(f.paths)-1] }

func TestSuggestarrListUsersProjectsNamedFieldsOnly(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/users": `[{"id":2,"username":"alice","role":"user","is_active":true,
			"created_at":"Mon, 02 Nov 2026 10:00:00 GMT","last_login":null,"can_manage_ai":1,
			"visible_tabs":"requests,jobs","seer_user_id":9,"password_hash":"HASHVALUE123","email":"a@b.example",
			"api_token":"TOKENVALUE123",
			"media_profiles":[{"provider":"jellyfin","external_user_id":"abc","external_username":"Alice","verified":true,
				"access_token":"PROFILETOKEN123"}]},
			{"id":3,"username":"bob","role":"admin","is_active":false,"can_manage_ai":0,"visible_tabs":"","media_profiles":null}]`,
	})

	got, err := SuggestarrListUsers(context.Background(), c)
	if err != nil {
		t.Fatalf("SuggestarrListUsers: %v", err)
	}
	if lastCall(f) != "GET /api/users" {
		t.Errorf("request = %s", lastCall(f))
	}
	if got.Count != 2 || len(got.Users) != 2 {
		t.Fatalf("users = %+v", got)
	}
	a := got.Users[0]
	if a.ID != 2 || a.Username != "alice" || a.Role != "user" || !a.Active || !a.CanManageAI ||
		a.CreatedAt != "2026-11-02T10:00:00Z" || a.LastLogin != "" || a.SeerUserID == nil || *a.SeerUserID != 9 {
		t.Errorf("alice = %+v", a)
	}
	if !reflect.DeepEqual(a.VisibleTabs, []string{"requests", "jobs"}) {
		t.Errorf("tabs = %v", a.VisibleTabs)
	}
	if len(a.MediaProfiles) != 1 || a.MediaProfiles[0].ExternalUsername != "Alice" || !a.MediaProfiles[0].Verified {
		t.Errorf("profiles = %+v", a.MediaProfiles)
	}
	b := got.Users[1]
	if b.VisibleTabs == nil || b.MediaProfiles == nil || b.Active || b.CanManageAI {
		t.Errorf("bob = %+v, want empty non-nil lists", b)
	}
	raw, _ := json.Marshal(got)
	for _, leak := range []string{"HASHVALUE123", "TOKENVALUE123", "PROFILETOKEN123", "a@b.example"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("result carries %q: %s", leak, raw)
		}
	}
}

func TestSuggestarrCreateUserSendsTheBodyAndNeverEchoesThePassword(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/users": `{"id":5,"username":"carol","role":"user","password":"` + adminTestPassword + `"}`,
	})

	got, err := SuggestarrCreateUser(context.Background(), c, "  carol ", adminTestPassword, "")
	if err != nil {
		t.Fatalf("SuggestarrCreateUser: %v", err)
	}
	if lastCall(f) != "POST /api/users" {
		t.Errorf("request = %s", lastCall(f))
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(f.lastBody), &body)
	if !reflect.DeepEqual(body, map[string]any{"username": "carol", "password": adminTestPassword, "role": "user"}) {
		t.Errorf("body = %s", f.lastBody)
	}
	if got.ID != 5 || got.Username != "carol" || got.Role != "user" {
		t.Errorf("result = %+v", got)
	}
	if raw, _ := json.Marshal(got); strings.Contains(string(raw), adminTestPassword) {
		t.Errorf("result carries the password: %s", raw)
	}
}

func TestSuggestarrCreateUserScrubsThePasswordFromErrors(t *testing.T) {
	for name, route := range map[string]string{
		"plain":   `{"error":"bad input ` + adminTestPassword + `"}`,
		"json":    `{"echo":{"password":"` + adminTestPassword + `"}}`,
		"encoded": `{"error":"` + strings.ReplaceAll(adminTestPassword, "-", "%2D") + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			c := suggestarrReplying(t, map[string]adminReply{"POST /api/users": {http.StatusConflict, route}})
			_, err := SuggestarrCreateUser(context.Background(), c, "carol", adminTestPassword, "admin")
			if err == nil {
				t.Fatal("expected an error")
			}
			if strings.Contains(err.Error(), adminTestPassword) || strings.Contains(err.Error(), "Correct%2DHorse") {
				t.Errorf("error leaks the password: %v", err)
			}
			var se *StatusError
			if !errors.As(err, &se) || se.Status != http.StatusConflict {
				t.Errorf("error = %v, want a 409 StatusError", err)
			}
		})
	}
}

func TestSuggestarrCreateUserRefusesBadInputBeforeAnyRequest(t *testing.T) {
	c, f := suggestarrWith(t, nil)
	long := strings.Repeat("u", 65)
	for name, args := range map[string][3]string{
		"blank name":     {"  ", adminTestPassword, ""},
		"long name":      {long, adminTestPassword, ""},
		"short password": {"carol", "short", ""},
		"bad role":       {"carol", adminTestPassword, "root"},
	} {
		if _, err := SuggestarrCreateUser(context.Background(), c, args[0], args[1], args[2]); err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), adminTestPassword) {
			t.Errorf("%s: error carries the password: %v", name, err)
		}
	}
	if len(f.paths) != 0 {
		t.Errorf("bad input reached the service: %v", f.paths)
	}
}

func TestSuggestarrUpdateUserSendsOnlyTheNamedFields(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{"PATCH /api/users/4": `{"message":"User updated"}`})
	admin, off := "admin", false
	tabs := []string{"requests", "ai-search"}

	got, err := SuggestarrUpdateUser(context.Background(), c, 4, SuggestarrUserUpdate{
		Role: &admin, Active: &off, VisibleTabs: tabs, ClearSeerUserID: true,
	})
	if err != nil {
		t.Fatalf("SuggestarrUpdateUser: %v", err)
	}
	if lastCall(f) != "PATCH /api/users/4" {
		t.Errorf("request = %s", lastCall(f))
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(f.lastBody), &body)
	want := map[string]any{"role": "admin", "is_active": false, "seer_user_id": nil, "allowed_tabs": []any{"requests", "ai_search"}}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("body = %s, want %v", f.lastBody, want)
	}
	if got.ID != 4 || !got.Updated {
		t.Errorf("result = %+v", got)
	}
}

func TestSuggestarrUpdateUserRefusesBadInputBeforeAnyRequest(t *testing.T) {
	c, f := suggestarrWith(t, nil)
	bad, seven, empty := "owner", 7, []string{}
	for name, tc := range map[string]struct {
		id int
		in SuggestarrUserUpdate
	}{
		"no id":           {0, SuggestarrUserUpdate{Role: &bad}},
		"nothing to set":  {1, SuggestarrUserUpdate{}},
		"bad role":        {1, SuggestarrUserUpdate{Role: &bad}},
		"bad tab":         {1, SuggestarrUserUpdate{VisibleTabs: []string{"admin"}}},
		"empty tabs":      {1, SuggestarrUserUpdate{VisibleTabs: empty}},
		"set and clear":   {1, SuggestarrUserUpdate{SeerUserID: &seven, ClearSeerUserID: true}},
		"negative seerid": {1, SuggestarrUserUpdate{SeerUserID: new(int)}},
	} {
		if _, err := SuggestarrUpdateUser(context.Background(), c, tc.id, tc.in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if len(f.paths) != 0 {
		t.Errorf("bad input reached the service: %v", f.paths)
	}
}

func TestSuggestarrSetUserPermissions(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/users/4/permissions": `{"success":true,"message":"Permissions updated","visible_tabs":["requests","jobs"],"can_manage_ai":true}`,
	})
	yes, seer := true, 12

	got, err := SuggestarrSetUserPermissions(context.Background(), c, 4, SuggestarrPermissionUpdate{
		CanManageAI: &yes, SeerUserID: &seer, VisibleTabs: []string{"requests", "jobs"},
	})
	if err != nil {
		t.Fatalf("SuggestarrSetUserPermissions: %v", err)
	}
	if lastCall(f) != "POST /api/users/4/permissions" {
		t.Errorf("request = %s", lastCall(f))
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(f.lastBody), &body)
	want := map[string]any{"can_manage_ai": true, "seer_user_id": float64(12), "allowed_tabs": []any{"requests", "jobs"}}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("body = %s", f.lastBody)
	}
	if !got.CanManageAI || !reflect.DeepEqual(got.VisibleTabs, []string{"requests", "jobs"}) {
		t.Errorf("result = %+v", got)
	}

	before := len(f.paths)
	if _, err := SuggestarrSetUserPermissions(context.Background(), c, 4, SuggestarrPermissionUpdate{}); err == nil {
		t.Error("an empty update was accepted")
	}
	if len(f.paths) != before {
		t.Error("an empty update made a request")
	}
}

func TestSuggestarrLinkUser(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{"POST /api/users/4/link/jellyfin": `{"message":"Jellyfin account linked for user"}`})

	got, err := SuggestarrLinkUser(context.Background(), c, 4, "jellyfin", " abc123 ", " Alice ")
	if err != nil {
		t.Fatalf("SuggestarrLinkUser: %v", err)
	}
	if lastCall(f) != "POST /api/users/4/link/jellyfin" {
		t.Errorf("request = %s", lastCall(f))
	}
	var body map[string]string
	_ = json.Unmarshal([]byte(f.lastBody), &body)
	if body["external_user_id"] != "abc123" || body["external_username"] != "Alice" || len(body) != 2 {
		t.Errorf("body = %s", f.lastBody)
	}
	if !got.Linked || got.Provider != "jellyfin" || got.UserID != 4 {
		t.Errorf("result = %+v", got)
	}

	before := len(f.paths)
	for name, args := range map[string][4]string{
		"provider": {"4", "trakt", "a", "b"}, "no id": {"4", "plex", "", "b"}, "no name": {"4", "plex", "a", " "},
	} {
		if _, err := SuggestarrLinkUser(context.Background(), c, 4, args[1], args[2], args[3]); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := SuggestarrLinkUser(context.Background(), c, 0, "plex", "a", "b"); err == nil {
		t.Error("user id 0 accepted")
	}
	if len(f.paths) != before {
		t.Error("bad input made a request")
	}
}

func TestSuggestarrDeleteUser(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{"DELETE /api/users/4": `{"message":"User deleted"}`})

	got, err := SuggestarrDeleteUser(context.Background(), c, 4)
	if err != nil {
		t.Fatalf("SuggestarrDeleteUser: %v", err)
	}
	if lastCall(f) != "DELETE /api/users/4" || !got.Deleted || got.UserID != 4 {
		t.Errorf("request = %s result = %+v", lastCall(f), got)
	}
	before := len(f.paths)
	if _, err := SuggestarrDeleteUser(context.Background(), c, 0); err == nil || len(f.paths) != before {
		t.Errorf("id 0: err = %v, requests = %v", err, f.paths)
	}
}

// settingsAnswer holds every kind of value a section can return: allowlisted
// plain keys, secrets, credential-like names, URLs, a nested object, a nested
// list, a URL hidden in an allowlisted key and a key this code has never seen.
const settingsAnswer = `{"section":"services","status":"success","data":{
	"SELECTED_SERVICE":"jellyfin","ARR_TAG_BY_USER":true,"SEER_REQUEST_DELAY":2,"JELLYFIN_LIBRARIES":["a","b"],
	"TMDB_API_KEY":"TMDBSECRET123","JELLYFIN_TOKEN":"JFTOKEN123","SEER_USER_PSW":"SEERPSW123",
	"SEER_USER_NAME":"seeruser","PLEX_CLIENT_ID":"CLIENTID123","JELLYFIN_API_URL":"http://x?api_key=URLSECRET",
	"SEER_ANIME_PROFILE_CONFIG":{"token":"NESTED123"},"REQUEST_BACKEND":"http://u:p@host/",
	"PLEX_LIBRARIES":[{"key":"NESTEDLIST123"}],"BRAND_NEW_KEY":"NEWKEY123"}}`

func TestSuggestarrGetSettingsReturnsOnlyAllowlistedScalars(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{"GET /api/config/section/services": settingsAnswer})

	got, err := SuggestarrGetSettings(context.Background(), c, "services")
	if err != nil {
		t.Fatalf("SuggestarrGetSettings: %v", err)
	}
	if lastCall(f) != "GET /api/config/section/services" {
		t.Errorf("request = %s", lastCall(f))
	}
	wantKeys := []string{"ARR_TAG_BY_USER", "JELLYFIN_LIBRARIES", "SEER_REQUEST_DELAY", "SELECTED_SERVICE"}
	var keys []string
	for k := range got.Settings {
		keys = append(keys, k)
	}
	if len(keys) != len(wantKeys) {
		t.Errorf("settings = %v, want keys %v", got.Settings, wantKeys)
	}
	for _, k := range wantKeys {
		if _, ok := got.Settings[k]; !ok {
			t.Errorf("missing %s", k)
		}
	}
	// 14 keys came back; 4 are returned, so 10 are withheld and counted. Of the
	// ten, two are allowlisted but unsafe (a URL in a value, a nested list).
	if got.Count != 4 || got.Withheld != 10 {
		t.Errorf("count = %d withheld = %d, want 4 and 10", got.Count, got.Withheld)
	}
	raw, _ := json.Marshal(got)
	for _, leak := range []string{"TMDBSECRET123", "JFTOKEN123", "SEERPSW123", "seeruser", "CLIENTID123", "URLSECRET",
		"NESTED123", "NESTEDLIST123", "NEWKEY123", "u:p@host"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("result carries %q: %s", leak, raw)
		}
	}
}

func TestSuggestarrGetSettingsRefusesAnUnknownSectionBeforeAnyRequest(t *testing.T) {
	c, f := suggestarrWith(t, nil)
	for _, name := range []string{"", "fetch", "../users", "Services", "services/x"} {
		if _, err := SuggestarrGetSettings(context.Background(), c, name); err == nil || !strings.Contains(err.Error(), "services") {
			t.Errorf("%q: err = %v, want the valid sections", name, err)
		}
	}
	if len(f.paths) != 0 {
		t.Errorf("made requests: %v", f.paths)
	}
}

func TestSuggestarrGetSettingsReadsABusinessError(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{"GET /api/config/section/advanced": `{"status":"error","message":"Error getting configuration section"}`})
	if _, err := SuggestarrGetSettings(context.Background(), c, "advanced"); err == nil || !strings.Contains(err.Error(), "Error getting configuration section") {
		t.Errorf("err = %v", err)
	}
}

func TestSuggestarrUpdateSettingSendsExactlyTheNamedKeys(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/config/section/advanced": `{"message":"Configuration section advanced saved successfully!","section":"advanced","status":"success"}`,
	})

	got, err := SuggestarrUpdateSettings(context.Background(), c, "advanced", map[string]any{
		"SEER_AUTO_DECLINE_DAYS": float64(30), "SEER_AUTO_DECLINE_DRY_RUN": false,
	})
	if err != nil {
		t.Fatalf("SuggestarrUpdateSettings: %v", err)
	}
	if lastCall(f) != "POST /api/config/section/advanced" {
		t.Errorf("request = %s", lastCall(f))
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(f.lastBody), &body)
	if !reflect.DeepEqual(body, map[string]any{"SEER_AUTO_DECLINE_DAYS": float64(30), "SEER_AUTO_DECLINE_DRY_RUN": false}) {
		t.Errorf("body = %s, want exactly the two named keys", f.lastBody)
	}
	if got.Section != "advanced" || !reflect.DeepEqual(got.Updated, []string{"SEER_AUTO_DECLINE_DAYS", "SEER_AUTO_DECLINE_DRY_RUN"}) {
		t.Errorf("result = %+v", got)
	}
}

func TestSuggestarrUpdateSettingRefusesBeforeAnyRequest(t *testing.T) {
	c, f := suggestarrWith(t, nil)
	cases := map[string]struct {
		section string
		in      map[string]any
	}{
		"no keys":                {"advanced", map[string]any{}},
		"unknown section":        {"auth", map[string]any{"ENABLE_DEBUG_MODE": true}},
		"secret key":             {"services", map[string]any{"TMDB_API_KEY": "abc"}},
		"unknown key":            {"advanced", map[string]any{"BRAND_NEW_KEY": true}},
		"url key":                {"services", map[string]any{"SEER_API_URL": "http://x"}},
		"auth mode":              {"advanced", map[string]any{"AUTH_MODE": "disabled"}},
		"registration":           {"advanced", map[string]any{"ALLOW_REGISTRATION": true}},
		"key of another section": {"advanced", map[string]any{"ARR_TAG_BY_USER": true}},
		"read-only key":          {"services", map[string]any{"SELECTED_SERVICE": "plex"}},
		"mask on a bool":         {"advanced", map[string]any{"ENABLE_DEBUG_MODE": "***"}},
		"mask smuggled":          {"advanced", map[string]any{"ENABLE_DEBUG_MODE": true, "TMDB_API_KEY": "***"}},
		"object":                 {"advanced", map[string]any{"CACHE_TTL": map[string]any{"a": 1}}},
		"list":                   {"advanced", map[string]any{"CACHE_TTL": []any{1}}},
		"null":                   {"advanced", map[string]any{"CACHE_TTL": nil}},
		"wrong type bool":        {"advanced", map[string]any{"ENABLE_DEBUG_MODE": "true"}},
		"wrong type int":         {"advanced", map[string]any{"CACHE_TTL": "24"}},
		"fraction":               {"advanced", map[string]any{"CACHE_TTL": 2.5}},
		"out of range":           {"advanced", map[string]any{"SEER_AUTO_DECLINE_DAYS": float64(366)}},
		"out of range low":       {"advanced", map[string]any{"SEASON_FOLLOWUP_WINDOW_DAYS": float64(0)}},
	}
	for name, tc := range cases {
		if _, err := SuggestarrUpdateSettings(context.Background(), c, tc.section, tc.in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if len(f.paths) != 0 {
		t.Errorf("a refused update reached the service: %v", f.paths)
	}
}

func TestSuggestarrUpdateSettingReadsABusinessError(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{"POST /api/config/section/advanced": `{"status":"error","message":"nope"}`})
	if _, err := SuggestarrUpdateSettings(context.Background(), c, "advanced", map[string]any{"ENABLE_DEBUG_MODE": true}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("err = %v", err)
	}
}

func TestSuggestarrEveryWritableKeyIsReadable(t *testing.T) {
	for section, keys := range suggestarrWritable {
		for key := range keys {
			if _, ok := suggestarrReadable[section][key]; !ok {
				t.Errorf("%s.%s is writable but not readable", section, key)
			}
			if strings.HasSuffix(key, "_URL") || strings.Contains(key, "TOKEN") || strings.Contains(key, "KEY") ||
				strings.Contains(key, "PSW") || strings.Contains(key, "PASSWORD") || strings.Contains(key, "SECRET") || strings.HasPrefix(key, "AUTH_") {
				t.Errorf("%s.%s looks like a credential or auth key", section, key)
			}
		}
	}
}

func TestSuggestarrListSettingSections(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/config/sections": `{"status":"success","sections":{"services":["A","B"],"advanced":["C"],"database":[],"content_filters":["D"]}}`,
	})
	got, err := SuggestarrListSettingSections(context.Background(), c)
	if err != nil {
		t.Fatalf("SuggestarrListSettingSections: %v", err)
	}
	if lastCall(f) != "GET /api/config/sections" {
		t.Errorf("request = %s", lastCall(f))
	}
	if got.Count != 4 || got.Sections[0].Name != "advanced" || got.Sections[len(got.Sections)-1].Name != "services" || got.Sections[3].KeyCount != 2 {
		t.Errorf("sections = %+v", got)
	}
}

func TestSuggestarrLogLevel(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/config/log-level":  `{"log_level":"INFO","available_levels":["DEBUG","INFO","WARNING","ERROR"],"status":"success"}`,
		"POST /api/config/log-level": `{"message":"Log level set to DEBUG successfully!","log_level":"DEBUG","previous_level":"INFO","status":"success"}`,
	})
	got, err := SuggestarrGetLogLevel(context.Background(), c)
	if err != nil || got.Level != "INFO" || len(got.Available) != 4 {
		t.Fatalf("get = %+v, %v", got, err)
	}
	set, err := SuggestarrSetLogLevel(context.Background(), c, "debug")
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	if lastCall(f) != "POST /api/config/log-level" || f.lastBody != `{"level":"DEBUG"}` {
		t.Errorf("request = %s body = %s", lastCall(f), f.lastBody)
	}
	if set.Level != "DEBUG" || set.Previous != "INFO" {
		t.Errorf("set = %+v", set)
	}
	before := len(f.paths)
	if _, err := SuggestarrSetLogLevel(context.Background(), c, "TRACE"); err == nil || !strings.Contains(err.Error(), "WARNING") || len(f.paths) != before {
		t.Errorf("TRACE: err = %v requests = %v", err, f.paths)
	}
}

func TestSuggestarrSetupStatusKeepsNamedFieldsOnly(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{
		"GET /api/config/status": `{"setup_completed":true,"is_complete":true,"selected_service":"jellyfin","has_tmdb_key":true,
			"trakt_app_configured":false,"simkl_app_configured":false,"status":"success","tmdb_key":"LEAK123456"}`,
	})
	got, err := SuggestarrGetSetupStatus(context.Background(), c)
	if err != nil {
		t.Fatalf("SuggestarrGetSetupStatus: %v", err)
	}
	want := SuggestarrSetupStatus{SetupCompleted: true, Complete: true, SelectedService: "jellyfin", HasTMDBKey: true}
	if got != want {
		t.Errorf("status = %+v, want %+v", got, want)
	}
}

func TestSuggestarrVersionInfo(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{"GET /api/config/docker-info": `{"tag":"v3.6.0","build_date":"2026-11-01","source":"environment","status":"success"}`})
	got, err := SuggestarrGetVersionInfo(context.Background(), c)
	if err != nil || lastCall(f) != "GET /api/config/docker-info" {
		t.Fatalf("err = %v request = %s", err, lastCall(f))
	}
	if got.Tag != "v3.6.0" || got.BuildDate != "2026-11-01" || got.Source != "environment" {
		t.Errorf("info = %+v", got)
	}
}

func TestSuggestarrTestConnection(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/arr/test":      `{"status":"success","message":"Radarr connection verified."}`,
		"POST /api/seer/test":     `{"message":"Seer connection successful!","status":"success","data":{"users_count":3,"server_url":"http://seer.local/?apikey=URLTOKEN123"}}`,
		"POST /api/jellyfin/test": `{"message":"Jellyfin connection successful!","status":"success","data":{"libraries_count":2,"server_url":"http://jf"}}`,
	})
	for _, tc := range []struct {
		service, line, body, msg string
	}{
		{"radarr", "POST /api/arr/test", `{"service":"radarr"}`, "Radarr connection verified."},
		{"sonarr", "POST /api/arr/test", `{"service":"sonarr"}`, "Radarr connection verified."},
		{"seer", "POST /api/seer/test", `{}`, "Seer connection successful!"},
		{"jellyfin", "POST /api/jellyfin/test", `{}`, "Jellyfin connection successful!"},
	} {
		got, err := SuggestarrTestConnection(context.Background(), c, tc.service)
		if err != nil {
			t.Fatalf("%s: %v", tc.service, err)
		}
		if lastCall(f) != tc.line || f.lastBody != tc.body {
			t.Errorf("%s: request = %s body = %s", tc.service, lastCall(f), f.lastBody)
		}
		if !got.OK || got.Service != tc.service || got.Message != tc.msg {
			t.Errorf("%s: result = %+v", tc.service, got)
		}
		if raw, _ := json.Marshal(got); strings.Contains(string(raw), "URLTOKEN123") || strings.Contains(string(raw), "http") {
			t.Errorf("%s: result carries a URL: %s", tc.service, raw)
		}
	}

	before := len(f.paths)
	if _, err := SuggestarrTestConnection(context.Background(), c, "tmdb"); err == nil || !strings.Contains(err.Error(), "radarr") || len(f.paths) != before {
		t.Errorf("tmdb: err = %v requests = %v", err, f.paths)
	}
}

func TestSuggestarrTestConnectionReportsAFailedTestAsAnAnswer(t *testing.T) {
	c := suggestarrReplying(t, map[string]adminReply{
		"POST /api/jellyfin/test": {http.StatusBadRequest, `{"message":"Cannot reach http://jf.local/?api_key=URLTOKEN123 now","status":"error"}`},
		"POST /api/arr/test":      {http.StatusBadRequest, `{"status":"error","message":"Could not connect to Radarr. Check the URL and API key."}`},
		"POST /api/seer/test":     {http.StatusOK, `{"status":"error","message":"odd"}`},
	})

	got, err := SuggestarrTestConnection(context.Background(), c, "jellyfin")
	if err != nil || got.OK || !strings.Contains(got.Message, "Cannot reach") || strings.Contains(got.Message, "URLTOKEN123") {
		t.Errorf("jellyfin = %+v, %v", got, err)
	}
	got, err = SuggestarrTestConnection(context.Background(), c, "radarr")
	if err != nil || got.OK || got.Message != "Could not connect to Radarr. Check the URL and API key." {
		t.Errorf("radarr = %+v, %v", got, err)
	}
	if got, err = SuggestarrTestConnection(context.Background(), c, "seer"); err != nil || got.OK {
		t.Errorf("seer 200 with status error = %+v, %v", got, err)
	}
	c = suggestarrReplying(t, map[string]adminReply{"POST /api/arr/test": {http.StatusInternalServerError, `{"message":"boom"}`}})
	if _, err := SuggestarrTestConnection(context.Background(), c, "radarr"); err == nil {
		t.Error("a 500 must be an error, not a failed test")
	}
}

func TestSuggestarrGetRecap(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/recap": `{"status":"success","data":{"scope":"installation","has_linked_profiles":false,"total":290,"movies":200,"tv":90,
			"first_requested_at":"Mon, 02 Nov 2026 10:00:00 GMT","posters":[{"poster_path":"/x.jpg"}],"secret_extra":"LEAK123456"}}`,
		"GET /api/recap/year": `{"status":"success","data":{"year":2026,"scope":"server","isYearToDate":true,"generatedAt":"2026-12-08T10:00:00Z",
			"firstRecordedAt":"2026-01-02T00:00:00Z","requested":{"total":50,"movies":30,"series":20},
			"monthly":[{"month":1,"label":"Jan","requests":4,"minutes":0}],
			"titles":[{"title":"Dune","poster_path":"/p.jpg","detail":"12 requests"}],
			"hitRate":{"watched":5,"total":10,"percent":50,"movies":3,"series":2},
			"badgesUnlocked":[{"id":"b1","kind":"count","label":"Fifty","unlockedAt":"2026-06-01"}]}}`,
	})

	all, err := SuggestarrGetRecap(context.Background(), c, 0)
	if err != nil {
		t.Fatalf("lifetime: %v", err)
	}
	if f.paths[len(f.paths)-1] != "GET /api/recap" || f.lastQuery.Encode() != "" {
		t.Errorf("request = %s ? %s", lastCall(f), f.lastQuery.Encode())
	}
	if all.Scope != "installation" || all.Total != 290 || all.Movies != 200 || all.TV != 90 || all.FirstRequestedAt != "2026-11-02T10:00:00Z" {
		t.Errorf("recap = %+v", all)
	}

	got, err := SuggestarrGetRecap(context.Background(), c, 2026)
	if err != nil {
		t.Fatalf("year: %v", err)
	}
	if lastCall(f) != "GET /api/recap/year" || f.lastQuery.Encode() != "scope=server&year=2026" {
		t.Errorf("request = %s ? %s", lastCall(f), f.lastQuery.Encode())
	}
	if got.Year != 2026 || got.Requested.Total != 50 || len(got.Monthly) != 1 || got.Monthly[0].Label != "Jan" ||
		len(got.Titles) != 1 || got.Titles[0].Title != "Dune" || got.HitRate == nil || got.HitRate.Percent != 50 || len(got.Badges) != 1 {
		t.Errorf("year recap = %+v", got)
	}
	if raw, _ := json.Marshal(got); strings.Contains(string(raw), "p.jpg") {
		t.Errorf("poster paths leaked: %s", raw)
	}

	before := len(f.paths)
	for _, y := range []int{1999, 3000, -1} {
		if _, err := SuggestarrGetRecap(context.Background(), c, y); err == nil {
			t.Errorf("year %d accepted", y)
		}
	}
	if len(f.paths) != before {
		t.Error("a bad year made a request")
	}
}

func TestSuggestarrListWatchedHistoryPagesLocally(t *testing.T) {
	var items []string
	for i := 1; i <= 30; i++ {
		items = append(items, `{"id":`+itoa(i)+`,"tmdb_id":"`+itoa(100+i)+`","media_type":"movie","title":"T`+itoa(i)+`","year":2020,"rating":null,
			"source":"manual","created_at":"x","updated_at":"y","excluded":false,"watched_at":"Mon, 02 Nov 2026 10:00:00 GMT"}`)
	}
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/watched-history/me": `{"status":"success","items":[` + strings.Join(items, ",") + `]}`,
	})

	got, err := SuggestarrListWatchedHistory(context.Background(), c, 2, 10)
	if err != nil {
		t.Fatalf("SuggestarrListWatchedHistory: %v", err)
	}
	if lastCall(f) != "GET /api/watched-history/me" || f.lastQuery.Encode() != "" {
		t.Errorf("request = %s ? %s (must not name a user)", lastCall(f), f.lastQuery.Encode())
	}
	if got.Total != 30 || got.Count != 10 || got.Page != 2 || got.Pages != 3 || got.Items[0].Title != "T11" || got.Items[0].WatchedAt != "2026-11-02T10:00:00Z" {
		t.Errorf("page = %+v", got)
	}
	got, err = SuggestarrListWatchedHistory(context.Background(), c, 9, 10)
	if err != nil || got.Count != 0 || got.Items == nil {
		t.Errorf("past the end = %+v, %v", got, err)
	}
	if _, err := SuggestarrListWatchedHistory(context.Background(), c, 1, 101); err == nil {
		t.Error("perPage 101 accepted")
	}
}

func TestSuggestarrListWatchedHistoryExplainsAnUnlinkedAccount(t *testing.T) {
	c := suggestarrReplying(t, map[string]adminReply{
		"GET /api/watched-history/me": {http.StatusNotFound, `{"status":"error","message":"Link your media server account first"}`},
	})
	_, err := SuggestarrListWatchedHistory(context.Background(), c, 1, 10)
	if err == nil || !strings.Contains(err.Error(), "suggestarr_link_user") {
		t.Errorf("err = %v, want a pointer to suggestarr_link_user", err)
	}
}

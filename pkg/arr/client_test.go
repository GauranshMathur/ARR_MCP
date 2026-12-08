package arr

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// capture records what the fake upstream received.
type capture struct {
	path   string
	method string
	header http.Header
	query  string
	body   string
	// paths accumulates every request, for calls that fan out over ids.
	paths []string
}

// fakeService returns a test server recording the last request, plus the capture.
func fakeService(t *testing.T, status int, body string) (*httptest.Server, *capture) {
	t.Helper()
	got := &capture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.path = r.URL.Path
		got.method = r.Method
		got.header = r.Header.Clone()
		got.query = r.URL.RawQuery
		got.method = r.Method
		got.paths = append(got.paths, r.Method+" "+r.URL.Path)
		sent, _ := io.ReadAll(r.Body)
		got.body = string(sent)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func TestClientSendsAPIKeyHeaderFromSpec(t *testing.T) {
	srv, got := fakeService(t, 200, `{}`)
	c := NewClient(srv.URL, SonarrSpec, Credentials{APIKey: "secret"})

	if _, err := c.Get(context.Background(), "/series"); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if v := got.header.Get("X-Api-Key"); v != "secret" {
		t.Errorf("X-Api-Key = %q, want %q", v, "secret")
	}
}

func TestClientPrefixesServiceBasePath(t *testing.T) {
	srv, got := fakeService(t, 200, `[]`)
	c := NewClient(srv.URL, SonarrSpec, Credentials{APIKey: "k"})

	if _, err := c.Get(context.Background(), "/series"); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.path != "/api/v3/series" {
		t.Errorf("path = %q, want %q", got.path, "/api/v3/series")
	}
}

// Prowlarr serves /api/v1, not /api/v3. The old shared client hardcoded v3 for
// health checks, so Prowlarr always reported unhealthy.
func TestProwlarrUsesV1BasePath(t *testing.T) {
	srv, got := fakeService(t, 200, `[]`)
	c := NewClient(srv.URL, ProwlarrSpec, Credentials{APIKey: "k"})

	if _, err := c.Get(context.Background(), "/indexer"); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.path != "/api/v1/indexer" {
		t.Errorf("path = %q, want %q", got.path, "/api/v1/indexer")
	}
}

func TestProwlarrHealthCheckHitsV1StatusPath(t *testing.T) {
	srv, got := fakeService(t, 200, `{"version":"1.0"}`)
	c := NewClient(srv.URL, ProwlarrSpec, Credentials{APIKey: "k"})

	if err := c.Ping(context.Background()); err != nil {
		t.Fatalf("Ping returned error: %v", err)
	}
	if got.path != "/api/v1/system/status" {
		t.Errorf("health path = %q, want %q", got.path, "/api/v1/system/status")
	}
}

// A service behind a reverse proxy subpath must keep that prefix. The old client
// assigned to url.Path directly, discarding it.
func TestClientPreservesBaseURLSubpath(t *testing.T) {
	srv, got := fakeService(t, 200, `[]`)
	c := NewClient(srv.URL+"/sonarr", SonarrSpec, Credentials{APIKey: "k"})

	if _, err := c.Get(context.Background(), "/series"); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.path != "/sonarr/api/v3/series" {
		t.Errorf("path = %q, want %q", got.path, "/sonarr/api/v3/series")
	}
}

func TestClientTrimsTrailingSlashOnBaseURL(t *testing.T) {
	srv, got := fakeService(t, 200, `[]`)
	c := NewClient(srv.URL+"/", SonarrSpec, Credentials{APIKey: "k"})

	if _, err := c.Get(context.Background(), "/series"); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.path != "/api/v3/series" {
		t.Errorf("path = %q, want %q", got.path, "/api/v3/series")
	}
}

func TestClientEncodesQueryParameters(t *testing.T) {
	srv, got := fakeService(t, 200, `[]`)
	c := NewClient(srv.URL, SonarrSpec, Credentials{APIKey: "k"})

	if _, err := c.Get(context.Background(), "/series/lookup", Query{"term": "Mr. Robot & Co"}); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !strings.Contains(got.query, "term=Mr.+Robot+%26+Co") {
		t.Errorf("query = %q, want URL-encoded term", got.query)
	}
}

func TestClientErrorIncludesStatusAndBody(t *testing.T) {
	srv, _ := fakeService(t, 401, `{"message":"Unauthorized"}`)
	c := NewClient(srv.URL, SonarrSpec, Credentials{APIKey: "wrong"})

	_, err := c.Get(context.Background(), "/series")
	if err == nil {
		t.Fatal("expected an error for 401 response, got nil")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("error %q does not include the status code", err)
	}
	if !strings.Contains(err.Error(), "Unauthorized") {
		t.Errorf("error %q does not include the response body", err)
	}
}

func TestClientRedactsAPIKeyFromErrors(t *testing.T) {
	srv, _ := fakeService(t, 500, `boom`)
	c := NewClient(srv.URL, SonarrSpec, Credentials{APIKey: "super-secret-key"})

	_, err := c.Get(context.Background(), "/series")
	if err == nil {
		t.Fatal("expected an error for 500 response, got nil")
	}
	if strings.Contains(err.Error(), "super-secret-key") {
		t.Errorf("error leaks the API key: %q", err)
	}
}

func TestBasicAuthCredentialsAreApplied(t *testing.T) {
	srv, got := fakeService(t, 200, `{}`)
	spec := ServiceSpec{Name: "nzbget", BasePath: "/jsonrpc", StatusPath: "/status", Auth: AuthBasic}
	c := NewClient(srv.URL, spec, Credentials{Username: "nzb", Password: "pw"})

	if _, err := c.Get(context.Background(), "/version"); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	user, pass, ok := parseBasic(got.header.Get("Authorization"))
	if !ok || user != "nzb" || pass != "pw" {
		t.Errorf("basic auth = (%q,%q,%v), want (nzb,pw,true)", user, pass, ok)
	}
}

// parseBasic decodes an Authorization header for assertions.
func parseBasic(h string) (string, string, bool) {
	r, _ := http.NewRequest(http.MethodGet, "http://x", nil)
	r.Header.Set("Authorization", h)
	return r.BasicAuth()
}

// Redaction is a substring replace, so a very short credential would rewrite
// unrelated words -- a one-character key turned "context deadline exceeded"
// into "conte***t deadline e***ceeded". Real keys are long; short ones are not
// worth corrupting error messages for.
func TestRedactIgnoresImplausiblyShortSecrets(t *testing.T) {
	c := NewClient("http://x", SonarrSpec, Credentials{APIKey: "x"})

	got := c.redact("context deadline exceeded")
	if got != "context deadline exceeded" {
		t.Errorf("redact mangled the message: %q", got)
	}
}

func TestRedactStillHidesRealLengthSecrets(t *testing.T) {
	key := "0123456789abcdef0123456789abcdef"
	c := NewClient("http://x", SonarrSpec, Credentials{APIKey: key})

	got := c.redact("request to /api?apikey=" + key + " failed")
	if strings.Contains(got, key) {
		t.Errorf("redact leaked the API key: %q", got)
	}
	if !strings.Contains(got, "***") {
		t.Errorf("redact did not mark the removal: %q", got)
	}
}

func TestRedactHidesPasswords(t *testing.T) {
	c := NewClient("http://x", ServiceSpec{Name: "nzb", BasePath: "/api", Auth: AuthBasic},
		Credentials{Username: "u", Password: "correct-horse-battery"})

	if got := c.redact("auth failed for correct-horse-battery"); strings.Contains(got, "correct-horse-battery") {
		t.Errorf("redact leaked the password: %q", got)
	}
}

// An echo can encode each character its own way, so matching a fixed list of
// whole-string spellings is not enough: one that percent-encodes the backslash
// but not the parenthesis matches neither the raw nor the fully encoded form.
func TestRedactHidesMixedAndForeignEncodings(t *testing.T) {
	const password = `p"a\ss/w0 rd(é1)`
	c := NewClient("http://x", ServiceSpec{Name: "nzb", BasePath: "/api", Auth: AuthBasic},
		Credentials{Username: "u", Password: password})

	// u spells a JSON unicode escape without writing one in this source file.
	u := func(hex string) string { return `\` + "u" + hex }

	for name, echo := range map[string]string{
		"raw":                    password,
		"backslash only encoded": `p"a%5Css/w0 rd(é1)`,
		"lowercase hex":          `p%22a%5css%2fw0%20rd%28%c3%a91%29`,
		"plus for space":         `p%22a%5Css%2Fw0+rd%28%C3%A91%29`,
		"parens left alone":      `p%22a%5Css%2Fw0%20rd(%C3%A91)`,
		"json":                   `p\"a\\ss/w0 rd(é1)`,
		"json escaped slash":     `p\"a\\ss\/w0 rd(é1)`,
		"json unicode escapes":   "p" + u("0022") + "a" + u("005c") + "ss" + u("002f") + "w0 rd(" + u("00e9") + "1)",
		"json uppercase unicode": "p" + u("0022") + "a" + u("005C") + "ss/w0 rd(" + u("00E9") + "1)",
		"html entities":          `p&quot;a\ss/w0 rd(é1)`,
	} {
		got := c.redact("upstream said: " + echo + " was rejected")
		if got != "upstream said: *** was rejected" {
			t.Errorf("%s: redact left %q", name, got)
		}
	}
}

// Matching per character must not make ordinary text look like a secret.
func TestRedactLeavesUnrelatedTextAlone(t *testing.T) {
	c := NewClient("http://x", ServiceSpec{Name: "nzb", BasePath: "/api", Auth: AuthBasic},
		Credentials{Username: "u", Password: "abc def.1(x)"})

	const msg = `dial tcp 10.0.0.1:5000: connect: connection refused; body {"a":"abcdef"} abc+def`
	if got := c.redact(msg); got != msg {
		t.Errorf("redact changed unrelated text: %q", got)
	}
}

// The wording is what MCP clients already see, so introducing the type must
// not reword anything: only the ability to read the status is new.
func TestStatusErrorMessageKeepsExistingWording(t *testing.T) {
	err := &StatusError{Service: "sonarr", Status: 401, Body: `{"message":"Unauthorized"}`}

	if got, want := err.Error(), `sonarr returned 401: {"message":"Unauthorized"}`; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

// Callers that need to act on the status -- a rejected provider test is an
// answer, a 500 is a failure -- must be able to read it without parsing prose.
func TestClientReturnsStatusErrorForErrorStatuses(t *testing.T) {
	srv, _ := fakeService(t, 400, "  [{\"errorMessage\":\"nope\"}]  ")
	c := NewClient(srv.URL, SonarrSpec, Credentials{APIKey: "k"})

	_, err := c.Get(context.Background(), "/series")
	var se *StatusError
	if !errors.As(err, &se) {
		t.Fatalf("error %v is not a *StatusError", err)
	}
	if se.Status != 400 {
		t.Errorf("Status = %d, want 400", se.Status)
	}
	if se.Service != "sonarr" {
		t.Errorf("Service = %q, want sonarr", se.Service)
	}
	if se.Body != `[{"errorMessage":"nope"}]` {
		t.Errorf("Body = %q, want the trimmed response body", se.Body)
	}
}

// The body reaches callers as a field now as well as through the message, so
// it has to be redacted before it is stored, not on the way to Error().
func TestStatusErrorBodyIsRedacted(t *testing.T) {
	srv, _ := fakeService(t, 500, "boom super-secret-key")
	c := NewClient(srv.URL, SonarrSpec, Credentials{APIKey: "super-secret-key"})

	_, err := c.Get(context.Background(), "/series")
	var se *StatusError
	if !errors.As(err, &se) {
		t.Fatalf("error %v is not a *StatusError", err)
	}
	if strings.Contains(se.Body, "super-secret-key") {
		t.Errorf("StatusError.Body leaks the API key: %q", se.Body)
	}
}

// A failed login is an error status too, and reporting it as one keeps the
// "login" wording that tells a user their credentials, not their request, are
// the problem.
func TestLoginFailureReportsStatus(t *testing.T) {
	srv, _ := fakeService(t, 403, "Fails.")
	c := NewClient(srv.URL, QBittorrentSpec, Credentials{Username: "u", Password: "pw"})

	_, err := c.Get(context.Background(), "/torrents/info")
	var se *StatusError
	if !errors.As(err, &se) {
		t.Fatalf("error %v is not a *StatusError", err)
	}
	if se.Status != 403 {
		t.Errorf("Status = %d, want 403", se.Status)
	}
	if !strings.Contains(se.Error(), "login") {
		t.Errorf("error %q does not say the login failed", se)
	}
}

// Jellyfin wants the key inside a scheme, not as a bare header value, and the
// value must be exactly this: a stray space or quote is a 401.
func TestAuthHeaderFormatWrapsTheKey(t *testing.T) {
	srv, got := fakeService(t, 200, `{}`)
	c := NewClient(srv.URL, JellyfinSpec, Credentials{APIKey: "abc123"})

	if _, err := c.Get(context.Background(), "/System/Info"); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if v := got.header.Get("Authorization"); v != `MediaBrowser Token="abc123"` {
		t.Errorf("Authorization = %q, want %q", v, `MediaBrowser Token="abc123"`)
	}
	if v := got.header.Get("X-Api-Key"); v != "" {
		t.Errorf("X-Api-Key = %q, want unset", v)
	}
}

// Every service without a format must keep sending the raw key.
func TestAuthHeaderWithoutFormatSendsRawKey(t *testing.T) {
	srv, got := fakeService(t, 200, `{}`)
	spec := ServiceSpec{Name: "x", Auth: AuthHeaderKey, AuthHeader: "Authorization"}
	c := NewClient(srv.URL, spec, Credentials{APIKey: "abc123"})

	if _, err := c.Get(context.Background(), "/y"); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if v := got.header.Get("Authorization"); v != "abc123" {
		t.Errorf("Authorization = %q, want the raw key", v)
	}
}

// A service that echoes the Authorization header back in an error must not
// carry the key into the message, even though the key now sits inside a scheme.
func TestFormattedAuthHeaderKeyIsRedactedFromErrors(t *testing.T) {
	const key = "super-secret-key"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte("bad header " + r.Header.Get("Authorization")))
	}))
	t.Cleanup(srv.Close)
	c := NewClient(srv.URL, JellyfinSpec, Credentials{APIKey: key})

	_, err := c.Get(context.Background(), "/System/Info")
	if err == nil {
		t.Fatal("expected an error for 500 response, got nil")
	}
	if strings.Contains(err.Error(), key) {
		t.Errorf("error leaks the API key: %q", err)
	}
	if !strings.Contains(err.Error(), "MediaBrowser Token=") {
		t.Errorf("error %q lost the surrounding text", err)
	}
}

// forgetSessions drops every cached login for a fake at url. The cache is keyed
// by base URL and lives for the whole test binary, and the OS can hand a new
// fake the port of a closed one, so without this a test sometimes starts with
// another test's session and skips the login it asserts on.
func forgetSessions(url string) {
	sessions.Range(func(k, _ any) bool {
		if key, ok := k.(string); ok && strings.HasPrefix(key, url+"\x00") {
			sessions.Delete(k)
		}
		return true
	})
}

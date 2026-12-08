package arr

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// suggestarrFake imitates SuggestArr's authentication: a JSON login that
// returns a short-lived access token, and every other path requiring it as a
// bearer token and answering 401 without it.
type suggestarrFake struct {
	srv       *httptest.Server
	logins    int
	loginBody map[string]string
	loginCT   string
	loginHdr  http.Header
	lastHdr   http.Header
	lastQuery url.Values
	lastBody  string
	paths     []string
	token     string
	// loginStatus and loginReply override the login answer when set.
	loginStatus int
	loginReply  string
	// responses maps "METHOD /path" to the body served for it.
	responses map[string]string
}

func fakeSuggestarr(t *testing.T) *suggestarrFake {
	t.Helper()
	f := &suggestarrFake{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.paths = append(f.paths, r.Method+" "+r.URL.Path)
		if r.URL.Path == "/api/auth/login" {
			f.logins++
			f.loginCT = r.Header.Get("Content-Type")
			f.loginHdr = r.Header.Clone()
			_ = json.NewDecoder(r.Body).Decode(&f.loginBody)
			if f.loginStatus != 0 {
				w.WriteHeader(f.loginStatus)
				_, _ = w.Write([]byte(f.loginReply))
				return
			}
			f.token = fmt.Sprintf("jwt-%d.payload0123456789.signature", f.logins)
			_, _ = fmt.Fprintf(w, `{"access_token":%q,"role":"admin","username":"mcp"}`, f.token)
			return
		}
		f.lastHdr = r.Header.Clone()
		f.lastQuery = r.URL.Query()
		raw, _ := io.ReadAll(r.Body)
		f.lastBody = string(raw)
		if r.Header.Get("Authorization") != "Bearer "+f.token {
			w.WriteHeader(http.StatusUnauthorized)
			// SuggestArr's wording; the echo of the header is not, and is here
			// to prove a rejected token is masked.
			_, _ = fmt.Fprintf(w, `{"error":"Invalid or expired token","got":%q}`, r.Header.Get("Authorization"))
			return
		}
		if body, ok := f.responses[r.Method+" "+r.URL.Path]; ok {
			_, _ = w.Write([]byte(body))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"username":"mcp","role":"admin"}}`))
	}))
	t.Cleanup(f.srv.Close)
	forgetSessions(f.srv.URL)
	return f
}

func suggestarrClient(f *suggestarrFake) *Client {
	return NewClient(f.srv.URL, SuggestarrSpec, Credentials{Username: "mcp", Password: "hunter2hunter2"})
}

func TestBearerLoginPostsJSONThenSendsTheTokenAsBearer(t *testing.T) {
	f := fakeSuggestarr(t)

	if _, err := suggestarrClient(f).Get(context.Background(), "/v1/me"); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if f.loginBody["username"] != "mcp" || f.loginBody["password"] != "hunter2hunter2" {
		t.Errorf("login body = %v, want username=mcp password=hunter2hunter2", f.loginBody)
	}
	if !strings.HasPrefix(f.loginCT, "application/json") {
		t.Errorf("login Content-Type = %q, want application/json", f.loginCT)
	}
	if got := f.loginHdr.Get("Authorization"); got != "" {
		t.Errorf("login Authorization = %q, want none", got)
	}
	if got := f.lastHdr.Get("Authorization"); got != "Bearer "+f.token {
		t.Errorf("Authorization = %q, want Bearer %s", got, f.token)
	}
	if got := f.lastHdr.Get("Cookie"); got != "" {
		t.Errorf("Cookie = %q, want none", got)
	}
	want := "POST /api/auth/login,GET /api/v1/me"
	if got := strings.Join(f.paths, ","); got != want {
		t.Errorf("requests = %s, want %s", got, want)
	}
}

func TestBearerTokenIsSharedAcrossClientsForTheSameInstance(t *testing.T) {
	f := fakeSuggestarr(t)

	for i := range 2 {
		if _, err := suggestarrClient(f).Get(context.Background(), "/v1/me"); err != nil {
			t.Fatalf("Get %d: %v", i, err)
		}
	}
	if f.logins != 1 {
		t.Errorf("logins = %d, want 1 (the token should be cached per instance)", f.logins)
	}
}

func TestBearerLogsInAgainOnceWhenTheTokenExpires(t *testing.T) {
	f := fakeSuggestarr(t)
	c := suggestarrClient(f)

	if _, err := c.Get(context.Background(), "/v1/me"); err != nil {
		t.Fatalf("first Get: %v", err)
	}
	f.token = "expired-on-the-server" // the cached token now answers 401

	if _, err := c.Get(context.Background(), "/v1/me"); err != nil {
		t.Fatalf("Get after expiry: %v", err)
	}
	want := "POST /api/auth/login,GET /api/v1/me,GET /api/v1/me,POST /api/auth/login,GET /api/v1/me"
	if got := strings.Join(f.paths, ","); got != want {
		t.Errorf("requests = %s, want %s", got, want)
	}
}

func TestBearerLoginFailureNamesTheLoginAndDoesNotLeakThePassword(t *testing.T) {
	f := fakeSuggestarr(t)
	f.loginStatus = http.StatusUnauthorized
	f.loginReply = `{"error":"Invalid credentials for hunter2hunter2"}`

	_, err := suggestarrClient(f).Get(context.Background(), "/v1/me")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "suggestarr login returned 401") {
		t.Errorf("error = %q, want it to name the login and the status", err)
	}
	if strings.Contains(err.Error(), "hunter2hunter2") {
		t.Errorf("error leaks the password: %q", err)
	}
	if got := strings.Join(f.paths, ","); got != "POST /api/auth/login" {
		t.Errorf("requests = %s, want only the login", got)
	}
}

func TestBearerLoginWithoutATokenIsAnError(t *testing.T) {
	f := fakeSuggestarr(t)
	f.loginStatus = http.StatusOK
	f.loginReply = `{"role":"admin"}`

	_, err := suggestarrClient(f).Get(context.Background(), "/v1/me")
	if err == nil || !strings.Contains(err.Error(), "suggestarr login failed") {
		t.Fatalf("error = %v, want a login failure", err)
	}
}

func TestBearerTokenIsRedactedFromErrors(t *testing.T) {
	f := fakeSuggestarr(t)
	c := suggestarrClient(f)
	if _, err := c.Get(context.Background(), "/v1/me"); err != nil {
		t.Fatalf("first Get: %v", err)
	}
	issued := f.token
	// Reject every token from now on: the retry fails too, and the fake echoes
	// the header back in the error body.
	f.loginStatus = http.StatusOK
	f.loginReply = `{"access_token":"jwt-new.payload0123456789.signature"}`
	f.token = "never-matches"

	_, err := c.Get(context.Background(), "/v1/me")
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, secret := range []string{issued, "jwt-new.payload0123456789.signature"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error leaks token %q: %q", secret, err)
		}
	}
}

func TestBearerPingLogsInThenReadsTheIdentity(t *testing.T) {
	f := fakeSuggestarr(t)

	if err := suggestarrClient(f).Ping(context.Background()); err != nil {
		t.Fatalf("Ping returned error: %v", err)
	}
	want := "POST /api/auth/login,GET /api/v1/me"
	if got := strings.Join(f.paths, ","); got != want {
		t.Errorf("requests = %s, want %s", got, want)
	}
}

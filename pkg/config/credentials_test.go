package config

import (
	"strings"
	"testing"
)

func TestUserPassServicesRequireUsernameAndPassword(t *testing.T) {
	p := writeCfg(t, `
services:
  qbittorrent:
    - name: main
      url: http://q:8080
      username: admin
`)

	_, err := Load(p)
	if err == nil || !strings.Contains(err.Error(), "qbittorrent.main: missing password") {
		t.Fatalf("Load error = %v, want missing password", err)
	}
}

func TestUserPassServicesRejectAPIKey(t *testing.T) {
	p := writeCfg(t, `
services:
  nzbget:
    - name: main
      url: http://n:6789
      apiKey: abc
`)

	_, err := Load(p)
	if err == nil || !strings.Contains(err.Error(), "nzbget.main: nzbget authenticates with username and password, not apiKey") {
		t.Fatalf("Load error = %v, want apiKey rejection", err)
	}
}

func TestAPIKeyServicesRejectUsernameAndPassword(t *testing.T) {
	p := writeCfg(t, `
services:
  sonarr:
    - name: main
      url: http://s:8989
      apiKey: abc
      username: admin
      password: pw
`)

	_, err := Load(p)
	if err == nil || !strings.Contains(err.Error(), "sonarr.main: sonarr authenticates with apiKey, not username and password") {
		t.Fatalf("Load error = %v, want username rejection", err)
	}
}

func TestPasswordsAreExpandedFromEnv(t *testing.T) {
	t.Setenv("QBIT_PW", "s3cret-from-env")
	p := writeCfg(t, `
services:
  qbittorrent:
    - name: main
      url: http://q:8080
      username: admin
      password: ${QBIT_PW}
`)

	c, err := Load(p)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	inst := c.Services["qbittorrent"][0]
	if inst.Username != "admin" || inst.Password != "s3cret-from-env" {
		t.Errorf("instance = %+v, want username=admin password=s3cret-from-env", inst)
	}
}

func TestEnvFallbackBuildsUserPassInstance(t *testing.T) {
	t.Setenv("NZBGET_URL", "http://n:6789")
	t.Setenv("NZBGET_USERNAME", "nzbget")
	t.Setenv("NZBGET_PASSWORD", "tegbzn6789")

	c, err := Load("")
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	inst, err := c.Resolve("nzbget", "")
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	if inst.Name != "default" || inst.Username != "nzbget" || inst.Password != "tegbzn6789" {
		t.Errorf("instance = %+v, want default/nzbget/tegbzn6789", inst)
	}
}

func TestEnvFallbackIgnoresUserPassServiceMissingPassword(t *testing.T) {
	t.Setenv("QBITTORRENT_URL", "http://q:8080")
	t.Setenv("QBITTORRENT_USERNAME", "admin")
	t.Setenv("SONARR_URL", "http://s:8989")
	t.Setenv("SONARR_API_KEY", "k")

	c, err := Load("")
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if len(c.Services["qbittorrent"]) != 0 {
		t.Errorf("qbittorrent configured without a password: %+v", c.Services["qbittorrent"])
	}
}

func TestCredentialKindFor(t *testing.T) {
	cases := map[string]CredentialKind{
		"sonarr": CredentialAPIKey, "radarr": CredentialAPIKey, "prowlarr": CredentialAPIKey,
		"bazarr": CredentialAPIKey, "qbittorrent": CredentialUserPass, "nzbget": CredentialUserPass,
		"maintainerr": CredentialNone,
	}
	for svc, want := range cases {
		if got := CredentialKindFor(svc); got != want {
			t.Errorf("CredentialKindFor(%q) = %v, want %v", svc, got, want)
		}
	}
}

// Maintainerr has no authentication at all, so a url alone is a complete
// instance; demanding a key would make the service impossible to configure.
func TestUnauthenticatedServicesNeedOnlyAURL(t *testing.T) {
	p := writeCfg(t, `
services:
  maintainerr:
    - name: main
      url: http://m:6246
`)

	c, err := Load(p)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if inst := c.Services["maintainerr"][0]; inst.URL != "http://m:6246" {
		t.Errorf("instance = %+v, want url http://m:6246", inst)
	}
}

// A credential on a service that takes none would be silently ignored, which
// reads as protection the deployment does not have.
func TestUnauthenticatedServicesRejectCredentials(t *testing.T) {
	for field, line := range map[string]string{
		"apiKey":   "apiKey: abc",
		"username": "username: admin",
		"password": "password: pw",
	} {
		t.Run(field, func(t *testing.T) {
			p := writeCfg(t, `
services:
  maintainerr:
    - name: main
      url: http://m:6246
      `+line+`
`)

			_, err := Load(p)
			if err == nil || !strings.Contains(err.Error(), "maintainerr.main: maintainerr takes no credentials") {
				t.Fatalf("Load error = %v, want credential rejection", err)
			}
		})
	}
}

func TestEnvFallbackBuildsUnauthenticatedInstanceFromURL(t *testing.T) {
	t.Setenv("MAINTAINERR_URL", "http://m:6246")

	c, err := Load("")
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	inst, err := c.Resolve("maintainerr", "")
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	if inst.Name != "default" || inst.URL != "http://m:6246" {
		t.Errorf("instance = %+v, want default at http://m:6246", inst)
	}
}

// Seerr authenticates with an API key like the *arr apps, so SEERR_URL alone
// is not enough and SEERR_API_KEY completes the instance.
func TestEnvFallbackBuildsSeerrInstanceFromURLAndKey(t *testing.T) {
	t.Setenv("SEERR_URL", "http://s:5055")
	t.Setenv("SEERR_API_KEY", "seerr-key")

	c, err := Load("")
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	inst, err := c.Resolve("seerr", "")
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	if inst.Name != "default" || inst.URL != "http://s:5055" || inst.APIKey != "seerr-key" {
		t.Errorf("instance = %+v, want default at http://s:5055 with the key", inst)
	}
}

func TestSeerrIsAKnownService(t *testing.T) {
	p := writeCfg(t, `
services:
  seerr:
    - name: main
      url: http://s:5055
      apiKey: k
`)
	if _, err := Load(p); err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
}

// Jellyfin authenticates with an API key, so the generic env fallback and the
// default credential kind must already give it an instance.
func TestJellyfinIsKnownAndBuildsFromEnv(t *testing.T) {
	t.Setenv("JELLYFIN_URL", "http://j:8096")
	t.Setenv("JELLYFIN_API_KEY", "jf-key-from-env")

	c, err := Load("")
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	inst, err := c.Resolve("jellyfin", "")
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	if inst.URL != "http://j:8096" || inst.APIKey != "jf-key-from-env" {
		t.Errorf("instance = %+v, want url and api key from the environment", inst)
	}
	if got := CredentialKindFor("jellyfin"); got != CredentialAPIKey {
		t.Errorf("CredentialKindFor(jellyfin) = %v, want CredentialAPIKey", got)
	}
}

func TestJellyfinInstanceNeedsAnAPIKeyInYAML(t *testing.T) {
	p := writeCfg(t, `
services:
  jellyfin:
    - name: main
      url: http://j:8096
`)
	if _, err := Load(p); err == nil {
		t.Fatal("expected an error for a jellyfin instance without an apiKey")
	}
}

func TestJellystatIsKnownAndBuildsFromEnv(t *testing.T) {
	t.Setenv("JELLYSTAT_URL", "http://js:3000")
	t.Setenv("JELLYSTAT_API_KEY", "js-key-from-env")

	c, err := Load("")
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	inst, err := c.Resolve("jellystat", "")
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	if inst.URL != "http://js:3000" || inst.APIKey != "js-key-from-env" {
		t.Errorf("instance = %+v, want url and api key from the environment", inst)
	}
	if got := CredentialKindFor("jellystat"); got != CredentialAPIKey {
		t.Errorf("CredentialKindFor(jellystat) = %v, want CredentialAPIKey", got)
	}
}

// Synology DSM logs in with a username and password and its account is a NAS
// administrator, so the password must be present and the service must never
// accept an API key.
func TestSynologyIsKnownAndBuildsFromEnv(t *testing.T) {
	t.Setenv("SYNOLOGY_URL", "http://nas:5000")
	t.Setenv("SYNOLOGY_USERNAME", "svc-admin")
	t.Setenv("SYNOLOGY_PASSWORD", `pa\ss(w0rd)`)

	c, err := Load("")
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	inst, err := c.Resolve("synology", "")
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	if inst.URL != "http://nas:5000" || inst.Username != "svc-admin" || inst.Password != `pa\ss(w0rd)` {
		t.Errorf("instance = %+v, want url, username and the password intact", inst)
	}
	if got := CredentialKindFor("synology"); got != CredentialUserPass {
		t.Errorf("CredentialKindFor(synology) = %v, want CredentialUserPass", got)
	}
}

func TestSynologyRequiresAPassword(t *testing.T) {
	p := writeCfg(t, `
services:
  synology:
    - name: main
      url: http://nas:5000
      username: svc-admin
`)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "synology.main: missing password") {
		t.Fatalf("Load error = %v, want missing password", err)
	}
}

func TestSynologyRejectsAnAPIKey(t *testing.T) {
	p := writeCfg(t, `
services:
  synology:
    - name: main
      url: http://nas:5000
      apiKey: abc
`)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "synology authenticates with username and password, not apiKey") {
		t.Fatalf("Load error = %v, want apiKey rejection", err)
	}
}

func TestEnvFallbackIgnoresSynologyMissingPassword(t *testing.T) {
	t.Setenv("SYNOLOGY_URL", "http://nas:5000")
	t.Setenv("SYNOLOGY_USERNAME", "svc-admin")
	t.Setenv("SONARR_URL", "http://s:8989")
	t.Setenv("SONARR_API_KEY", "k")

	c, err := Load("")
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if len(c.Services["synology"]) != 0 {
		t.Errorf("synology configured without a password: %+v", c.Services["synology"])
	}
}

// SuggestArr's web-UI routes take only a login, never an API key, so the
// service is configured with a username and password.
func TestSuggestarrIsKnownAndBuildsFromEnv(t *testing.T) {
	t.Setenv("SUGGESTARR_URL", "http://sg:5000")
	t.Setenv("SUGGESTARR_USERNAME", "mcp")
	t.Setenv("SUGGESTARR_PASSWORD", "from-the-environment")

	c, err := Load("")
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	inst, err := c.Resolve("suggestarr", "")
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	if inst.URL != "http://sg:5000" || inst.Username != "mcp" || inst.Password != "from-the-environment" {
		t.Errorf("instance = %+v, want url, username and password from the environment", inst)
	}
	if got := CredentialKindFor("suggestarr"); got != CredentialUserPass {
		t.Errorf("CredentialKindFor(suggestarr) = %v, want CredentialUserPass", got)
	}
}

func TestSuggestarrRejectsAnAPIKey(t *testing.T) {
	p := writeCfg(t, `
services:
  suggestarr:
    - name: main
      url: http://sg:5000
      apiKey: sarr_1_secret
`)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "username and password, not apiKey") {
		t.Fatalf("error = %v, want the apiKey refused", err)
	}
}

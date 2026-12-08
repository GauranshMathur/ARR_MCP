package config

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Mode controls whether mutating tools are exposed and whether they require
// confirmation before running.
type Mode string

// Supported permission modes.
const (
	// ModeReadOnly registers only read tools; mutating tools are invisible.
	ModeReadOnly Mode = "readonly"
	// ModeConfirm registers all tools but confirms before mutating ones run.
	ModeConfirm Mode = "confirm"
	// ModeFull registers all tools and runs them without confirmation.
	ModeFull Mode = "full"
)

// Scope selects which access tiers require confirmation under ModeConfirm.
type Scope string

// Supported confirmation scopes. ScopeDestructive is the default: reads,
// creates and updates run, and only deletes ask first.
const (
	// ScopeWrite confirms both write and destructive tools.
	ScopeWrite Scope = "write"
	// ScopeDestructive confirms only destructive tools. This is the default.
	ScopeDestructive Scope = "destructive"
)

// Fallback decides what happens when the client cannot prompt the user.
type Fallback string

// Supported fallback behaviours.
const (
	// FallbackDeny refuses the call when confirmation is impossible.
	FallbackDeny Fallback = "deny"
	// FallbackAllow runs the call when confirmation is impossible.
	FallbackAllow Fallback = "allow"
)

// KnownServices lists the services this build can expose tools for. Config
// referencing anything else is rejected rather than silently ignored.
var KnownServices = []string{"sonarr", "radarr", "prowlarr", "bazarr", "qbittorrent", "nzbget", "maintainerr", "seerr", "jellyfin", "jellystat", "synology", "suggestarr"}

// CredentialKind says which secret fields a service authenticates with.
type CredentialKind int

// Supported credential kinds.
const (
	// CredentialAPIKey services take apiKey (or <SERVICE>_API_KEY).
	CredentialAPIKey CredentialKind = iota
	// CredentialUserPass services take username and password (or
	// <SERVICE>_USERNAME and <SERVICE>_PASSWORD).
	CredentialUserPass
	// CredentialNone services take no credentials at all, only a url.
	CredentialNone
)

// serviceCredentials lists the services that do not use an API key.
var serviceCredentials = map[string]CredentialKind{
	"qbittorrent": CredentialUserPass,
	"nzbget":      CredentialUserPass,
	"synology":    CredentialUserPass,
	"suggestarr":  CredentialUserPass,
	"maintainerr": CredentialNone,
}

// CredentialKindFor returns how service authenticates. Unknown services
// default to an API key, matching the *arr contract.
func CredentialKindFor(service string) CredentialKind {
	return serviceCredentials[service]
}

// Permissions describes how mutating tools are treated.
type Permissions struct {
	Mode         Mode     `yaml:"mode"`
	ConfirmScope Scope    `yaml:"confirmScope"`
	Fallback     Fallback `yaml:"fallback"`
}

// ServerConfig holds transport and logging settings.
type ServerConfig struct {
	Transport string `yaml:"transport"`
	Addr      string `yaml:"addr"`
	LogLevel  string `yaml:"logLevel"`
}

var envRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expandEnv replaces ${VAR} references with their environment values. An unset
// variable is an error: an empty API key would otherwise surface much later as
// a confusing 401 from the upstream service.
func expandEnv(field, value string) (string, error) {
	var missing []string
	out := envRef.ReplaceAllStringFunc(value, func(m string) string {
		name := envRef.FindStringSubmatch(m)[1]
		v, ok := os.LookupEnv(name)
		if !ok || v == "" {
			missing = append(missing, name)
			return ""
		}
		return v
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("%s references unset environment variable(s): %s",
			field, strings.Join(missing, ", "))
	}
	return out, nil
}

// Load reads configuration from a YAML file. When path is empty it falls back
// to building a single default instance per service from environment variables.
func Load(path string) (*Config, error) {
	c := &Config{
		Server:      ServerConfig{Transport: "stdio", Addr: "0.0.0.0:8080", LogLevel: "info"},
		Permissions: Permissions{Mode: ModeConfirm, ConfirmScope: ScopeDestructive, Fallback: FallbackDeny},
		Services:    map[string][]Instance{},
	}

	if path == "" {
		if err := c.loadFromEnv(); err != nil {
			return nil, err
		}
	} else {
		// The path is the operator's own --config flag, not untrusted input;
		// choosing which local file to load is the purpose of the flag.
		raw, err := os.ReadFile(path) // #nosec G304
		if err != nil {
			return nil, fmt.Errorf("reading config %s: %w", path, err)
		}
		if err := yaml.Unmarshal(raw, c); err != nil {
			return nil, fmt.Errorf("parsing config %s: %w", path, err)
		}
	}

	if err := c.expand(); err != nil {
		return nil, err
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

// loadFromEnv builds one instance per service from <SERVICE>_URL plus either
// <SERVICE>_API_KEY or <SERVICE>_USERNAME/<SERVICE>_PASSWORD, or the url alone
// for a service that takes no credentials, covering the single-instance
// docker-compose quickstart with no config file.
func (c *Config) loadFromEnv() error {
	for _, svc := range KnownServices {
		prefix := strings.ToUpper(svc)
		inst := Instance{Name: "default", URL: os.Getenv(prefix + "_URL"), Default: true}
		if inst.URL == "" {
			continue
		}
		switch CredentialKindFor(svc) {
		case CredentialUserPass:
			inst.Username = os.Getenv(prefix + "_USERNAME")
			inst.Password = os.Getenv(prefix + "_PASSWORD")
			if inst.Username == "" || inst.Password == "" {
				continue
			}
		case CredentialNone:
		default:
			inst.APIKey = os.Getenv(prefix + "_API_KEY")
			if inst.APIKey == "" {
				continue
			}
		}
		c.Services[svc] = []Instance{inst}
	}
	if len(c.Services) == 0 {
		return fmt.Errorf("no configuration found: pass --config, or set <SERVICE>_URL and "+
			"<SERVICE>_API_KEY (or <SERVICE>_USERNAME and <SERVICE>_PASSWORD) for at least one of: %s",
			strings.Join(KnownServices, ", "))
	}
	return nil
}

// expand resolves ${VAR} references in every instance field that accepts them.
func (c *Config) expand() error {
	for svc, instances := range c.Services {
		for i := range instances {
			inst := &instances[i]
			var err error
			if inst.URL, err = expandEnv(fmt.Sprintf("%s.%s.url", svc, inst.Name), inst.URL); err != nil {
				return err
			}
			if inst.APIKey, err = expandEnv(fmt.Sprintf("%s.%s.apiKey", svc, inst.Name), inst.APIKey); err != nil {
				return err
			}
			if inst.Username, err = expandEnv(fmt.Sprintf("%s.%s.username", svc, inst.Name), inst.Username); err != nil {
				return err
			}
			if inst.Password, err = expandEnv(fmt.Sprintf("%s.%s.password", svc, inst.Name), inst.Password); err != nil {
				return err
			}
		}
		c.Services[svc] = instances
	}
	return nil
}

// validate rejects configuration that would fail confusingly at request time.
func (c *Config) validate() error {
	if err := validatePermissions(&c.Permissions, "permissions"); err != nil {
		return err
	}

	known := map[string]bool{}
	for _, s := range KnownServices {
		known[s] = true
	}

	services := make([]string, 0, len(c.Services))
	for svc := range c.Services {
		services = append(services, svc)
	}
	sort.Strings(services)

	for _, svc := range services {
		if !known[svc] {
			return fmt.Errorf("unknown service %q; supported services: %s",
				svc, strings.Join(KnownServices, ", "))
		}

		seen := map[string]bool{}
		defaults := 0
		for i := range c.Services[svc] {
			inst := &c.Services[svc][i]
			if inst.Name == "" {
				return fmt.Errorf("%s: every instance needs a name", svc)
			}
			if seen[inst.Name] {
				return fmt.Errorf("%s: duplicate instance name %q", svc, inst.Name)
			}
			seen[inst.Name] = true

			if inst.URL == "" {
				return fmt.Errorf("%s.%s: missing url", svc, inst.Name)
			}
			if err := validateCredentials(svc, inst); err != nil {
				return err
			}
			if err := validateAllowedPaths(svc, inst); err != nil {
				return err
			}
			if inst.Default {
				defaults++
			}
			if inst.Permissions != nil {
				if err := validatePermissions(inst.Permissions,
					fmt.Sprintf("%s.%s.permissions", svc, inst.Name)); err != nil {
					return err
				}
			}
		}
		if defaults > 1 {
			return fmt.Errorf("%s: only one instance may be marked default", svc)
		}
	}

	if len(c.Services) == 0 {
		return fmt.Errorf("no services configured; supported services: %s",
			strings.Join(KnownServices, ", "))
	}
	return nil
}

// validateCredentials checks that inst carries the secrets its service
// authenticates with, and none of the other kind. A key on a username/password
// service would otherwise be silently ignored and fail later as a 401.
func validateCredentials(svc string, inst *Instance) error {
	switch CredentialKindFor(svc) {
	case CredentialNone:
		if inst.APIKey != "" || inst.Username != "" || inst.Password != "" {
			return fmt.Errorf("%s.%s: %s takes no credentials; remove apiKey, username and password", svc, inst.Name, svc)
		}
	case CredentialUserPass:
		if inst.APIKey != "" {
			return fmt.Errorf("%s.%s: %s authenticates with username and password, not apiKey", svc, inst.Name, svc)
		}
		if inst.Username == "" {
			return fmt.Errorf("%s.%s: missing username", svc, inst.Name)
		}
		if inst.Password == "" {
			return fmt.Errorf("%s.%s: missing password", svc, inst.Name)
		}
	default:
		if inst.Username != "" || inst.Password != "" {
			return fmt.Errorf("%s.%s: %s authenticates with apiKey, not username and password", svc, inst.Name, svc)
		}
		if inst.APIKey == "" {
			return fmt.Errorf("%s.%s: missing apiKey", svc, inst.Name)
		}
	}
	return nil
}

// validatePermissions checks a permission block and fills unset fields with the
// same defaults Load applies globally.
func validatePermissions(p *Permissions, field string) error {
	switch p.Mode {
	case "":
		p.Mode = ModeConfirm
	case ModeReadOnly, ModeConfirm, ModeFull:
	default:
		return fmt.Errorf("%s.mode: unknown mode %q; want one of: %s, %s, %s",
			field, p.Mode, ModeReadOnly, ModeConfirm, ModeFull)
	}

	switch p.ConfirmScope {
	case "":
		p.ConfirmScope = ScopeDestructive
	case ScopeWrite, ScopeDestructive:
	default:
		return fmt.Errorf("%s.confirmScope: unknown scope %q; want one of: %s, %s",
			field, p.ConfirmScope, ScopeWrite, ScopeDestructive)
	}

	switch p.Fallback {
	case "":
		p.Fallback = FallbackDeny
	case FallbackDeny, FallbackAllow:
	default:
		return fmt.Errorf("%s.fallback: unknown fallback %q; want one of: %s, %s",
			field, p.Fallback, FallbackDeny, FallbackAllow)
	}
	return nil
}

// validateAllowedPaths checks the Synology write fence and rewrites each entry
// in cleaned form (no trailing or doubled slash). An entry must be absolute,
// must not contain a ".." segment or a backslash or control character, and must
// not be just "/": the fence is a share or a folder, never the whole NAS.
func validateAllowedPaths(svc string, inst *Instance) error {
	if len(inst.AllowedPaths) == 0 {
		return nil
	}
	field := fmt.Sprintf("%s.%s.allowedPaths", svc, inst.Name)
	if svc != "synology" {
		return fmt.Errorf("%s: allowedPaths is only supported for synology", field)
	}
	for i, p := range inst.AllowedPaths {
		if !strings.HasPrefix(p, "/") {
			return fmt.Errorf("%s: %q must be an absolute DSM path such as /NAS or /NAS/Scratch", field, p)
		}
		for _, r := range p {
			if r < 0x20 || r == 0x7f || r == '\\' {
				return fmt.Errorf("%s: %q contains a control character or backslash", field, p)
			}
		}
		var kept []string
		for _, seg := range strings.Split(p, "/") {
			switch seg {
			case "", ".":
			case "..":
				return fmt.Errorf("%s: %q must not contain \"..\"", field, p)
			default:
				kept = append(kept, seg)
			}
		}
		if len(kept) == 0 {
			return fmt.Errorf("%s: %q would allow the whole NAS; name a share or a folder such as /NAS", field, p)
		}
		inst.AllowedPaths[i] = "/" + strings.Join(kept, "/")
	}
	return nil
}

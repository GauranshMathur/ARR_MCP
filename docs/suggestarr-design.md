# SuggestArr — design

Status: slice 1 in progress · 2026-12-07 · verified against SuggestArr v3.6.0

## Goal

Do from an MCP client what the SuggestArr web UI does: review and decide suggestions, run
and edit jobs, manage the blacklist, and eventually users and settings.

## Approaches considered

| | What it gives | Cost |
|---|---|---|
| A. API key only | The public API: approvals, runs, reads | No edits; SuggestArr rejects a key outside `/api/v1/` |
| B. Login only | Everything, one credential | An admin password in the config; a new auth scheme first |
| C. Key first, login later | Approvals early | Two credentials, and the key becomes redundant |

**Chosen: B.** The goal is the whole UI, the login is needed for most of it, and a login
token also works on `/api/v1`, so a key would only be a detour.

## Slices, one PR and one release each

1. `AuthBearerLogin` and 12 tools on the public API (this one).
2. Job management: create, edit, delete, enable and disable, run all.
3. Blacklist, feedback, the expiry, replacement and follow-up checks and their logs, AI
   search, logs.
4. Watched history, recap, users, settings.

Each later slice gets its own plan. Its routes are undocumented, so each is read from
SuggestArr's source (`api_service/blueprints/`) and checked against the live instance.

## Verified facts

- `POST /api/auth/login` takes JSON `{username, password}` and answers
  `{access_token, role, username}`; failures are `{"error": "text"}` with 400, 401 or 403.
  It allows 10 attempts a minute per IP. The token is a JWT that lasts 15 minutes. The
  refresh token is a cookie scoped to `/api/auth/refresh`; it is ignored and the client
  logs in again instead.
- An expired or wrong token answers 401. The account is re-read on every request, so
  disabling it cuts access at once.
- `/api/v1/status` answers without credentials; `/api/v1/me` does not, so it is the
  connectivity check.
- `/api/v1/openapi.json` is served without credentials and is the source for every shape
  in slice 1.
- Under `/api/v1` answers are `{data}` plus `meta {page, per_page, total, pages}` on lists,
  and errors are `{error: {code, message}}`.
- A non-admin account sees only what it owns.
- `POST /suggestions/actions` and the web UI's `/api/automation/requests/workflow/*` routes
  call the same database functions.

## Constraints

- The account is an administrator and its login reaches users, settings and API-key
  management. Every tool makes one fixed call; no tool takes a path.
- The password and every issued token are redacted from errors.
- Settings hold other services' credentials. When slice 4 reads them it needs an allowlist
  like the Jellyfin plugin settings, not redaction by name.

## Open

- Whether a job dry run stores anything for the recommendation, Trakt and list-import job
  types. The discover type logs no execution. Until that is read, `suggestarr_preview_job`
  stays a write tool.
- Approving end to end has not been run live: Seerr was down when slice 1 was built.

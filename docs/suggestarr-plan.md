# SuggestArr — build and live-test plan

Status: proposal · 2026-12-07 · SuggestArr v3.6.0 · companion to `suggestarr-design.md`

Tool names and tiers for slices 2 to 4 are proposals from the route list in SuggestArr's
source. Request and response shapes are **not** read yet; each slice starts by reading its
handlers, and a tool whose handler turns out different is changed or dropped then.

## 1. Features

### Slice 1 — login and public API (built, not pushed)

12 tools: identity, installation stats, jobs (list, get, preview, run), runs (list, get),
suggestions (list, action), requests (list, stats).

### Slice 2 — job management (`/api/jobs`), about 13 tools

| Tool | Tier | Route |
|---|---|---|
| `suggestarr_create_job` | write | `POST /jobs` |
| `suggestarr_update_job` | write | `PUT /jobs/{id}`, read-modify-write of the raw job |
| `suggestarr_set_job_enabled` | write | `POST /jobs/{id}/toggle`, only when the state differs |
| `suggestarr_delete_job` | destructive | `DELETE /jobs/{id}` |
| `suggestarr_run_all_jobs` | write | `POST /jobs/run-all` |
| `suggestarr_job_defaults` | read | `GET /jobs/defaults` |
| `suggestarr_list_job_options` | read | genres, languages, keywords, watch regions, watch providers (a fixed `kind` list) |
| `suggestarr_queue_status` | read | `GET /jobs/queue-status` |
| `suggestarr_job_history` | read | `GET /jobs/history`, `/jobs/{id}/history` |
| `suggestarr_llm_status` | read | `GET /jobs/llm-status` |
| `suggestarr_verify_list`, `suggestarr_preview_list` | read | `POST /jobs/lists/verify`, `/lists/preview` |
| `suggestarr_import_list` | write | `POST /jobs/lists/import` |

### Slice 3 — day-to-day operations, about 20 tools

| Area | Tools | Tier | Routes |
|---|---|---|---|
| Blacklist | `list_blacklist`, `remove_blacklist_entry` | read, write | `/jobs/suggestions/blacklist[...]` |
| Feedback | `set_feedback`, `clear_feedback` (by suggestion or by title) | write | `/automation/requests/.../feedback` |
| Request expiry | `run_request_expiry`, `request_expiry_log` | **destructive** (it declines Seerr requests unless `dry_run`), read | `/automation/requests/expiry/*` |
| Replacements | `run_replacement_check`, `replacement_log` | write, read | `/automation/requests/replacements/*` |
| Season follow-up | `run_season_followup` | write | `/automation/season-followup/run` |
| Cleanup | `get_cleanup_settings`, `update_cleanup_settings`, `run_cleanup`, `cleanup_log` | read, **destructive**, **destructive**, read | `/cleanup/*` |
| AI search | `ai_search`, `ai_search_request`, `ai_search_status`, `ai_search_history` | write (LLM cost), write, read, read | `/ai-search/*` |
| Logs | `get_logs` | read | `/logs` |
| Health | `health` | read | `/health` |

### Slice 4 — administration, about 20 tools

| Area | Tools | Tier | Notes |
|---|---|---|---|
| Users | list, create, update, set permissions, link to a media user | read, write | `/users` |
| Users | delete | destructive | |
| Settings | list sections, get section | read | **allowlisted keys only**, like the Jellyfin plugin settings; secrets never leave |
| Settings | update section | write | read-modify-write of the raw section; a masked value is never written back |
| Settings | get/set log level, setup status, version info | read, write | `/config/log-level`, `/status`, `/docker-info` |
| Integration tests | test TMDb, Seerr, Sonarr/Radarr, Jellyfin connections | read | uses the stored credentials only; never takes one as input |
| Recap | get recap, yearly recap, set preferences, sync watches | read, write | `/recap` |
| Watched history | list, search, sync, edit, delete | read, write, destructive | `/watched-history/me`; value depends on whether the MCP account is linked to a media user — check first |

### Never built

API-key management, first-run setup and registration, config export / import / reset / whole
save, database connection test, Plex / Trakt / Simkl device-code logins (they need a person),
Discord interactions, webhooks, Prometheus metrics, per-user OpenAI key.

## 2. Build order, for speed

1. **Slice 1 merges first**: every later slice needs its login scheme and spec.
2. **Source reading for slices 2, 3 and 4 runs in parallel** right after: three read-only
   agents, one per slice, each reading its handlers in the pod and returning request and
   response shapes, required role, rate limits and side effects.
3. **Slices 2, 3 and 4 are built in parallel worktrees**, each in its own files so they do not
   collide: `pkg/arr/suggestarr_jobs.go`, `suggestarr_ops.go`, `suggestarr_admin.go` and the
   matching `register_suggestarr_*.go`, `tools_suggestarr_*.go` and tests.
4. **They merge one at a time** (one release each). The only rebase is the tool count in
   `README.md` and the one `registerAll` line.

## 3. What the homelab session is asked for

### Once, before any live test (needs Gauransh's go-ahead in the session's tab)

1. **Account.** A dedicated SuggestArr administrator, e.g. `arr-mcp`, long random password.
   `SUGGESTARR_URL`, `SUGGESTARR_USERNAME`, `SUGGESTARR_PASSWORD` in
   `~/.config/homelab/services.env`. Reply with variable names only. *(already requested)*
2. **Scratch config.** `~/.config/homelab/arr-mcp-suggestarr-test.yaml` holding **only** the
   `suggestarr` service, `permissions.mode: full`. The live config is `confirm` with
   `fallback: deny`, so a stdio probe cannot run any write through it. Limiting the file to
   SuggestArr keeps the unprompted access to one service.
3. **Test job.** One job named `mcp-test-discover`: discover, movies, `max_results` 2,
   **manual delivery**, no schedule. Its suggestions wait for approval, so nothing reaches
   Seerr. Slice 1 needs it to exist; from slice 2 the tools create and delete it themselves.
4. **Standing go-ahead** for the matrix below, limited to objects named `mcp-test-*`, so each
   slice does not wait for a fresh approval.
5. **Seerr back up** (the `jellyseerr` pod is stuck in `ContainerCreating`). Only the
   approve-to-Seerr check waits on it.

### Per slice: one message, one reply

I send the branch name, the build command, the ordered tool calls with the expected result of
each, and the clean-up steps. The session builds the branch, runs the calls over stdio against
the scratch config, and replies with one table: tool, pass or fail, and the error text of any
failure. I ask to be notified when it goes idle instead of polling.

## 4. Live test matrix

Rules for every slice: only `mcp-test-*` objects are created, changed or deleted; nothing
real is approved, expired or cleaned up; every created object is removed at the end.

| Slice | Run live | Not run live |
|---|---|---|
| 1 | `--check` with the right and a wrong password; every read tool; `preview_job` and `run_job` on the test job, then `get_run` until final; `reject`, `request_again`, `blacklist`, `request_again` + `removeBlacklist` on a test suggestion; one call 16 minutes after another to see the re-login | `approve` end to end, until Seerr is up, then once on a test suggestion Gauransh picks |
| 2 | create `mcp-test-job`, get, update (rename and one filter), disable, enable, run, delete; every read tool; `verify_list` and `preview_list` on a public list | `run_all_jobs` (starts every real job); `import_list` unless Gauransh names a list |
| 3 | blacklist list and remove on the test title; feedback set and clear; expiry and cleanup **with `dry_run` only**, then their logs; replacement check; AI search query once; logs; health | expiry and cleanup without `dry_run`; `ai_search_request` (it sends to Seerr) |
| 4 | create, update and delete a user `mcp-test-user`; get each allowlisted settings section and confirm no secret appears; set log level and set it back; each integration test | any settings write other than log level, until Gauransh names one setting to change and restore |

Everything in "Not run live" is covered by unit tests against shapes read from the source,
and is listed as unverified in its PR.

## 5. Decisions needed from Gauransh

1. Approve the five one-time items in section 3.
2. Slice 4 watched history and recap act on the signed-in account, which is the MCP's own.
   Keep them, or drop them if that account has no media user linked.
3. Parallel building in section 2 uses three background agents per phase. Confirm, or build
   the slices one after another.

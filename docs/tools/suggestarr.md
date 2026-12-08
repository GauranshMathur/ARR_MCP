# SuggestArr tools

[SuggestArr](https://github.com/giuseppe99barchetta/SuggestArr) watches what people play on
Jellyfin, Plex or Emby and asks Seerr for similar titles. These tools cover its documented
public API (`/api/v1`): see the jobs and what they produced, start or dry-run a job, and
decide the suggestions that wait for approval. Verified against v3.6.0.

ARR-MCP signs in with a username and password, the way the web UI does, because SuggestArr
accepts an API key only on the public API and later tools need the rest. **Use a dedicated
administrator account**: a plain user sees only the jobs and suggestions it owns, and
`suggestarr_installation_stats` refuses it. The access token lasts 15 minutes; ARR-MCP logs
in again by itself.

Job names, titles and error text are passed through verbatim and flagged as data, not
instructions. Artwork paths and plot overviews are dropped. Pages hold 25 rows by default
and at most 100.

| Tool | Access |
|---|---|
| `suggestarr_system_status` — which account this server signs in as, and its role | read |
| `suggestarr_installation_stats` — jobs, runs, suggestions and queued requests by state; admin only | read |
| `suggestarr_list_jobs` — jobs with type, schedule, enabled and delivery mode; paged | read |
| `suggestarr_get_job` — one job with its filters, request profiles and per-user limits | read |
| `suggestarr_list_runs` — job runs, newest first, by job or status; paged | read |
| `suggestarr_get_run` — one run and the requests it queued, each with state and last error | read |
| `suggestarr_list_suggestions` — suggested titles by status, type, user or search; paged | read |
| `suggestarr_list_requests` — requests SuggestArr sent to Seerr; paged | read |
| `suggestarr_request_stats` — requests in total, today, this week and this month | read |
| `suggestarr_preview_job` — dry-run a job and list what it would suggest | write |
| `suggestarr_run_job` — start a job now; returns the queued run | write |
| `suggestarr_suggestion_action` — approve, reject, blacklist, retry or request again, up to 100 at once | write |

## Things to know

- **A run is asynchronous.** `suggestarr_run_job` returns a run with status `queued`. Read
  it with `suggestarr_get_run` until the status is `completed`, `failed` or `skipped`. A job
  that is already running answers 409 and no run is created.
- **A preview requests nothing but is not free.** It runs the job's real lookups, including
  any AI provider the job uses, which is why it is a write tool.
- **`updated` can be lower than the ids you sent.** An action applies only to suggestions in
  the state it fits and skips the rest: `approve`, `reject` and `blacklist` to ones awaiting
  approval, `retry` to failed ones, `request_again` to rejected ones, blacklisted included.
- **`request_again` is a request.** It queues the title for Seerr and cancels an alternative
  SuggestArr had queued in its place.
- **A delivery in a run is the same record as a suggestion**, so a delivery's id can be given
  to `suggestarr_suggestion_action`.
- **Blacklist is reversible.** `request_again` with `removeBlacklist` takes the title off the
  blacklist and queues it again.
- **SuggestArr limits callers**: 5 run starts, 10 previews and 20 suggestion actions a
  minute. Past that it answers 429.

## Not covered yet

Creating and editing jobs, the blacklist itself, feedback, the expiry and replacement checks,
AI search, watched history, recap, users and settings are on the web UI's own routes and are
planned as later additions. Webhooks, Prometheus metrics and API-key management are left out
on purpose.

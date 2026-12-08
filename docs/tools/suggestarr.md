# SuggestArr tools

[SuggestArr](https://github.com/giuseppe99barchetta/SuggestArr) watches what people play on
Jellyfin, Plex or Emby and asks Seerr for similar titles. These tools cover its documented
public API (`/api/v1`): see the jobs and what they produced, start or dry-run a job, and
decide the suggestions that wait for approval. Job management further down uses the web UI's
own routes. Verified against v3.6.0.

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

## Job management

The public API cannot create, edit, delete or toggle a job, so these tools use the routes
SuggestArr's own web UI uses (`/api/jobs`), read from v3.6.0's source. They need the same
administrator account.

| Tool | Access |
|---|---|
| `suggestarr_create_job` — create a job; an enabled, scheduled job runs on its own | write |
| `suggestarr_update_job` — change the fields you set; `filters`, `requestProfiles` and `userIds` are replaced whole | write |
| `suggestarr_set_job_enabled` — enable or disable a job; says whether anything changed | write |
| `suggestarr_delete_job` — delete a job with its history; refuses system jobs | destructive |
| `suggestarr_run_all_jobs` — start every enabled job, of every owner, in the background | write |
| `suggestarr_job_defaults` — the filter defaults a new job starts from | read |
| `suggestarr_list_job_options` — genres, languages, keyword search, watch regions and providers from TMDb | read |
| `suggestarr_queue_status` — queued, submitting, submitted and failed requests, installation-wide | read |
| `suggestarr_job_history` — runs of one job or of all jobs, newest first | read |
| `suggestarr_llm_status` — whether an AI provider is configured; never returns a key | read |
| `suggestarr_verify_list` — check SuggestArr can read a public Trakt or MDBList list | read |
| `suggestarr_preview_list` — dry-run a list import, up to 100 titles at a time | read |
| `suggestarr_import_list` — import a whole public list in the background | write |

### Things to know

- **A new job runs by itself.** Unless `enabled` is false, a created job is scheduled at
  once. Use `deliveryMode: manual` to hold its suggestions for approval.
- **An update is partial, but three fields are replaced whole.** Omitted fields keep their
  value. `filters`, `requestProfiles` and `userIds` replace the stored value entirely, so read
  the job with `suggestarr_get_job` first. An update with no field is refused locally because
  SuggestArr answers it with a 500. A job's type can be changed without its stored filters
  being re-checked.
- **Enabling is a toggle underneath.** SuggestArr only flips the state, so the job is read
  first and toggled only when it differs.
- **System jobs cannot be deleted.** SuggestArr unschedules the job and then fails, leaving
  it stopped, so the tool refuses before sending anything. Edit or disable it instead.
- **Deleting a job leaves requests behind.** Run history, list-scan position and
  unwatched-suggestion tracking go with it; queued requests are not removed and lose their
  job link.
- **`suggestarr_run_all_jobs` starts everything.** It runs all enabled jobs of all owners
  one after another, skips any already running, and returns at once. SuggestArr allows 5 a
  minute.
- **`suggestarr_import_list` requests every title** in the list, in batches of 100, and
  cannot be stopped from here. Preview first. One import per account at a time (409 otherwise).
- **List verify, preview and import** need the Trakt client id or MDBList API key set in
  SuggestArr. The list must be public and its URL https without query parameters. Preview
  takes `offset`; continue with `nextOffset` while `hasMore`. Quality filters of a saved
  job are not applied to a preview or import made here.
- **Times in job history** are the SuggestArr server's local time, without a zone.
- **SuggestArr can answer HTTP 200 with a failure** (for example a status other than
  `success`); these tools turn that into an error carrying SuggestArr's message.

## Day-to-day operation

These tools use the web UI's routes under `/api`, not the public `/api/v1`, so they need the
administrator login. Each makes one fixed call. Verified against v3.6.0's source.

| Tool | Access |
|---|---|
| `suggestarr_list_blacklist` — titles that will not be suggested again, by TMDb id | read |
| `suggestarr_remove_blacklist_entry` — take a title off the blacklist | destructive |
| `suggestarr_set_feedback` — record a verdict on a suggestion or a requested title | write |
| `suggestarr_clear_feedback` — remove that verdict | write |
| `suggestarr_run_request_expiry` — decline Seerr requests that waited too long; dry run by default | destructive |
| `suggestarr_request_expiry_log` — what expiry runs examined and did | read |
| `suggestarr_run_replacement_check` — ask jobs for alternatives to rejected requests | write |
| `suggestarr_replacement_log` — what the replacement check found | read |
| `suggestarr_run_season_followup` — request next seasons now; no dry run | write |
| `suggestarr_get_cleanup_settings` — whether cleanup is on, simulating, its grace days and last run | read |
| `suggestarr_update_cleanup_settings` — change those settings | destructive |
| `suggestarr_run_cleanup` — delete unwatched requested media; dry run by default | destructive |
| `suggestarr_cleanup_log` — what cleanup runs decided per title | read |
| `suggestarr_approve_with_profile` — approve suggestions with a quality profile and root folder | write |
| `suggestarr_ai_search` — find titles by description, using the language model | write |
| `suggestarr_ai_search_request` — request one title found that way, with no approval step | write |
| `suggestarr_ai_search_status` — whether a language model is configured | read |
| `suggestarr_ai_search_history` — this account's last five searches | read |
| `suggestarr_health` — SuggestArr's own check of its database, TMDb, Seerr, model, Radarr and Sonarr | read |

### Things to know

- **Expiry and cleanup default to a dry run.** SuggestArr falls back to its own saved setting
  when `dry_run` is left out, so these tools always send it: `true` unless the caller passes
  `dryRun: false`. A real expiry run declines pending Seerr requests that SuggestArr submitted;
  a real cleanup run deletes media files through Seerr or Radarr and Sonarr.
- **HTTP 200 can mean nothing happened.** A run's `status` reads `disabled` when the feature is
  off, and `blocked_large_run` when cleanup's breaker stopped it; the tool returns that with a
  `note`. A run that is not configured or unsupported is an error quoting SuggestArr's message.
- **`confirmLarge` covers only the run right after a blocked one.** Any run in between, a dry
  run included, cancels it, so it is refused unless `dryRun` is false.
- **Expiry, the replacement check and the season follow-up share a lock** and answer 409 while
  any of them runs. Each allows 5 starts a minute. The check and the follow-up have no dry run:
  the check re-runs jobs (and may call a language model), and the follow-up requests next
  seasons immediately, skipping approval.
- **Only `suggestarr_approve_with_profile` can set a request profile.** Use the Seerr form
  (`serverId`, `profileId`, `rootFolder`, optionally `is4k`, `languageProfileId`) or the
  Radarr/Sonarr form (`profileId`, `rootFolder`, optionally `tags`). SuggestArr refuses a bad
  profile with only "Invalid profile request".
- **`suggestarr_ai_search` spends model calls**, up to 24 results at 10 searches a minute, and
  remembers what it showed as already recommended. `suggestarr_ai_search_request` sends the
  request straight to Seerr with no approval and no profile.
- **`suggestarr_health` returns the body of a 503**: SuggestArr answers 503 when its database or
  TMDb check fails, with the same per-dependency report.
- **Log times are UTC without a zone.** Expiry, replacement and cleanup entries are returned as
  SuggestArr stores them; the expiry log's `dryRun` is a 0/1 integer upstream and a boolean here.
- Left out on purpose: the application log (unredacted lines), clearing the AI search's seen
  list or history, AI-search feedback, and the workflow routes the public action tool covers.

## Not covered yet

Users and settings are on the web UI's own routes and are planned as a later addition.
SuggestArr's raw log, webhooks, Prometheus metrics and API-key management are left out on
purpose: the log is returned unredacted.

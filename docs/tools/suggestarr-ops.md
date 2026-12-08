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

# SuggestArr administration tools

Accounts, settings and connection tests, on SuggestArr's web-UI routes under `/api`. Verified
against v3.6.0's source. These need an **administrator** account.

SuggestArr returns the secrets of a settings section **in clear** and masks nothing on read.
So settings are read through an allowlist (below): a key not on it is withheld and only
counted, whatever its name or value. No tool takes a credential as input, with one exception:
the password of a new account, which goes in and is never returned or shown in an error.

| Tool | Access |
|---|---|
| `suggestarr_list_users` — accounts: role, active, tabs, AI permission, Seerr user, linked media accounts; no hash, token or address | read |
| `suggestarr_create_user` — new account with username, password (8+ characters) and role | write |
| `suggestarr_update_user` — role, active, AI permission, Seerr user, visible tabs; not the calling account, not the last admin | write |
| `suggestarr_set_user_permissions` — AI permission, Seerr user, visible tabs | write |
| `suggestarr_link_user` — link a media-server user (jellyfin, plex, emby); replaces the old link | write |
| `suggestarr_delete_user` — hard delete; sessions, API keys, links, feedback, search history go with it | destructive |
| `suggestarr_list_setting_sections` — the four sections and their key counts | read |
| `suggestarr_get_settings` — allowlisted keys of one section, and how many were withheld | read |
| `suggestarr_update_setting` — set writable flags and limits, by key | write |
| `suggestarr_get_log_level` / `suggestarr_set_log_level` — logging level, saved to the config file | read / write |
| `suggestarr_setup_status` — setup complete, media server, whether TMDb, Trakt, Simkl are set | read |
| `suggestarr_version_info` — image tag and build date | read |
| `suggestarr_test_connection` — SuggestArr tests its own saved radarr, sonarr, seer or jellyfin connection | read |
| `suggestarr_get_recap` — installation-wide recap, all time or one year | read |
| `suggestarr_list_watched_history` — watched titles of the media user the account is linked to; paged here | read |

## Settings the tools can read

**services**: `SELECTED_SERVICE`, `REQUEST_BACKEND`, `ARR_TAG_BY_USER`, `SEER_REQUEST_DELAY`, `TRAKT_SYNC_SEEN_FEEDBACK`, `PLEX_LIBRARIES`, `JELLYFIN_LIBRARIES`

**database**: `DB_TYPE`, `DB_MIN_CONNECTIONS`, `DB_MAX_CONNECTIONS`, `DB_MAX_IDLE_TIME`, `DB_MAX_LIFETIME`, `DB_CONNECTION_TIMEOUT`, `DB_RETRY_ATTEMPTS`, `DB_RETRY_DELAY`

**content_filters**: `FILTER_RATING_SOURCE`, `FILTER_TMDB_THRESHOLD`, `FILTER_TMDB_MIN_VOTES`, `FILTER_IMDB_THRESHOLD`, `FILTER_IMDB_MIN_VOTES`, `FILTER_GENRES_EXCLUDE`, `HONOR_JELLYSEER_DISCOVERY`, `FILTER_RELEASE_YEAR`, `FILTER_INCLUDE_NO_RATING`, `FILTER_LANGUAGE`, `FILTER_NUM_SEASONS`, `FILTER_STREAMING_SERVICES`, `FILTER_REGION_PROVIDER`, `EXCLUDE_DOWNLOADED`, `EXCLUDE_REQUESTED`, `FILTER_MIN_RUNTIME`, `FILTER_INCLUDE_TVOD`, `REQUEST_FIRST_SEASON_ONLY`

**advanced**: `SELECTED_USERS`, `LOG_LEVEL`, `ENABLE_ADVANCED_ALGORITHM`, `ENABLE_SOCIAL_FEATURES`, `ENABLE_DEBUG_MODE`, `ENABLE_PERFORMANCE_MONITORING`, `ENABLE_VISUAL_EFFECTS`, `ENABLE_STATIC_BACKGROUND`, `STATIC_BACKGROUND_COLOR`, `CACHE_TTL`, `MAX_CACHE_SIZE`, `API_TIMEOUT`, `API_RETRIES`, `ENABLE_API_CACHING`, `REQUIRE_REQUEST_APPROVAL`, `REQUEST_VISIBILITY`, `TMDB_LANGUAGE`, `PAUSE_JOBS_WITH_PENDING_APPROVALS`, `AUTO_REJECT_APPROVAL_DAYS`, `SEER_AUTO_DECLINE_DAYS`, `SEER_AUTO_DECLINE_DRY_RUN`, `REPLACE_REJECTED_REQUESTS`, `SEASON_FOLLOWUP_ENABLED`, `SEASON_FOLLOWUP_EPISODES_BEFORE_END`, `SEASON_FOLLOWUP_WINDOW_DAYS`, `SEASON_FOLLOWUP_ONLY_SUGGESTARR`, `LLM_MODEL`, `LLM_TEMPERATURE`, `LLM_REASONING_EFFORT`, `REGISTRATION_DEFAULT_TABS`, `AUTH_MODE`, `ALLOW_REGISTRATION`

Never returned: every API key, token and password; every `*_URL`; `SEER_USER_NAME`,
`PLEX_CLIENT_ID`, `TRAKT_CLIENT_ID`, `SIMKL_CLIENT_ID`, `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_NAME`;
`OPENAI_BASE_URL`, `SEARXNG_BASE_URL`, `SUBPATH`; `AUTH_TRUSTED_*` and `AUTH_BYPASS_USERNAME`;
the profile dictionaries; any key a later SuggestArr adds. A listed key is also withheld when its
value is nested or text containing `://`.

## Settings `suggestarr_update_setting` can write

Flags take `true` or `false`, counts a whole number. Anything else is refused before a request.

- **services**: `ARR_TAG_BY_USER`, `TRAKT_SYNC_SEEN_FEEDBACK` (flags); `SEER_REQUEST_DELAY` (0 or more)
- **content_filters**: `FILTER_INCLUDE_NO_RATING`, `EXCLUDE_DOWNLOADED`, `EXCLUDE_REQUESTED`, `HONOR_JELLYSEER_DISCOVERY`, `REQUEST_FIRST_SEASON_ONLY`, `FILTER_INCLUDE_TVOD` (flags)
- **advanced** flags: `ENABLE_ADVANCED_ALGORITHM`, `ENABLE_SOCIAL_FEATURES`, `ENABLE_DEBUG_MODE`, `ENABLE_PERFORMANCE_MONITORING`, `ENABLE_VISUAL_EFFECTS`, `ENABLE_STATIC_BACKGROUND`, `ENABLE_API_CACHING`, `REQUIRE_REQUEST_APPROVAL`, `PAUSE_JOBS_WITH_PENDING_APPROVALS`, `SEER_AUTO_DECLINE_DRY_RUN`, `REPLACE_REJECTED_REQUESTS`, `SEASON_FOLLOWUP_ENABLED`, `SEASON_FOLLOWUP_ONLY_SUGGESTARR`
- **advanced** counts: `CACHE_TTL`, `MAX_CACHE_SIZE`, `API_RETRIES`, `AUTO_REJECT_APPROVAL_DAYS` (0 or more); `API_TIMEOUT` (1 or more); `SEER_AUTO_DECLINE_DAYS` (0 to 365); `SEASON_FOLLOWUP_EPISODES_BEFORE_END` (0 to 100); `SEASON_FOLLOWUP_WINDOW_DAYS` (1 to 3650)

Left out on purpose: URLs and credentials (changing a URL also needs a token in the same request),
`AUTH_MODE` and `ALLOW_REGISTRATION` (setting `disabled` removes sign-in), the log level (its own
tool), and enums whose values are not all known (`SELECTED_SERVICE`, `REQUEST_BACKEND`,
`REQUEST_VISIBILITY`). The key's type is checked here because SuggestArr checks few: a string
stored for a flag would read back as true. A `***` value is refused, since SuggestArr stores it
literally for every key outside its 15 secrets.

## Things to know

- Not built: `/config/fetch`, `/save`, `/reset`, `/export`, `/import`, `/complete-setup`, the database
  and TMDb/OMDb/MDBList tests, `/auth/*`, the recap prompt and preferences, watched-history writes
  and search, and the Plex, Trakt and Simkl flows.
- `suggestarr_test_connection` sends no credential, so SuggestArr uses what it has stored. radarr and
  sonarr share a limit of 10 tests a minute. It returns SuggestArr's message with any address removed,
  not the data it echoes. A Jellyfin with no libraries reports as failed.
- `suggestarr_get_recap` reads the server scope, which needs an admin and is refused when SuggestArr's
  request visibility is `own_all`. It never asks for playback, which makes SuggestArr scan the media
  server and write its ledger.
- `suggestarr_list_watched_history` never names a user: doing so makes SuggestArr create an identity row.
  It works only once the signed-in account is linked to a media user with `suggestarr_link_user`.
- The calling account cannot be updated or deleted, and the last active admin is protected. A
  deactivated or demoted account loses access on its next request; whether its refresh token is revoked
  is not known.
- `suggestarr_delete_user` is a hard delete. Whether the user's jobs, requests and watched history go
  too was not established.
- Settings changes rewrite SuggestArr's config file. Whether the scheduler re-reads them at once, and
  whether `database` changes need a restart, was not established; the database section is read-only here.

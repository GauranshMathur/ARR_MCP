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

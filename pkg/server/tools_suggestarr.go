package server

// --- suggestarr tool inputs ---

// SuggestarrListJobsArgs narrows suggestarr_list_jobs.
type SuggestarrListJobsArgs struct {
	InstanceArg
	Enabled *bool  `json:"enabled,omitempty" jsonschema:"true for enabled jobs only, false for disabled only; omit for both"`
	JobType string `json:"jobType,omitempty" jsonschema:"discover, recommendation, trakt_recommendations or list_import; omit for all"`
	Page    int    `json:"page,omitempty" jsonschema:"page number starting at 1"`
	PerPage int    `json:"perPage,omitempty" jsonschema:"jobs per page, 1 to 100; defaults to 25"`
}

// SuggestarrJobIDArgs identifies one job.
type SuggestarrJobIDArgs struct {
	InstanceArg
	JobID int `json:"jobId" jsonschema:"job id from suggestarr_list_jobs"`
}

// SuggestarrListRunsArgs narrows suggestarr_list_runs.
type SuggestarrListRunsArgs struct {
	InstanceArg
	JobID   int    `json:"jobId,omitempty" jsonschema:"only runs of this job"`
	Status  string `json:"status,omitempty" jsonschema:"queued, running, completed, failed or skipped; omit for all"`
	Page    int    `json:"page,omitempty" jsonschema:"page number starting at 1"`
	PerPage int    `json:"perPage,omitempty" jsonschema:"runs per page, 1 to 100; defaults to 25"`
}

// SuggestarrRunIDArgs identifies one run.
type SuggestarrRunIDArgs struct {
	InstanceArg
	RunID int `json:"runId" jsonschema:"run id from suggestarr_list_runs or suggestarr_run_job"`
}

// SuggestarrListSuggestionsArgs narrows suggestarr_list_suggestions.
type SuggestarrListSuggestionsArgs struct {
	InstanceArg
	Status    string `json:"status,omitempty" jsonschema:"awaiting_approval, queued, submitting, submitted, rejected, failed, blacklisted or all; omit for all"`
	MediaType string `json:"mediaType,omitempty" jsonschema:"movie, tv or all; omit for all"`
	Search    string `json:"search,omitempty" jsonschema:"match a title or a TMDb id"`
	UserID    string `json:"userId,omitempty" jsonschema:"only suggestions for this media-server user id"`
	Page      int    `json:"page,omitempty" jsonschema:"page number starting at 1"`
	PerPage   int    `json:"perPage,omitempty" jsonschema:"suggestions per page, 1 to 100; defaults to 25"`
}

// SuggestarrActionArgs is the input for suggestarr_suggestion_action.
type SuggestarrActionArgs struct {
	InstanceArg
	Action          string `json:"action" jsonschema:"approve, reject, blacklist, retry or request_again"`
	IDs             []int  `json:"ids" jsonschema:"1 to 100 suggestion ids from suggestarr_list_suggestions, each once"`
	RemoveBlacklist bool   `json:"removeBlacklist,omitempty" jsonschema:"only with request_again: also take the title off the blacklist"`
}

// SuggestarrListRequestsArgs narrows suggestarr_list_requests.
type SuggestarrListRequestsArgs struct {
	InstanceArg
	Sort    string `json:"sort,omitempty" jsonschema:"date_desc, date_asc, title_asc, title_desc, rating_desc or rating_asc; defaults to newest first"`
	Source  string `json:"source,omitempty" jsonschema:"only requests with exactly this source, as shown in a request's source"`
	UserID  string `json:"userId,omitempty" jsonschema:"only requests for this media-server user id"`
	Page    int    `json:"page,omitempty" jsonschema:"page number starting at 1"`
	PerPage int    `json:"perPage,omitempty" jsonschema:"requests per page, 1 to 100; defaults to 25"`
}

// SuggestarrRequestStatsArgs narrows suggestarr_request_stats.
type SuggestarrRequestStatsArgs struct {
	InstanceArg
	UserID string `json:"userId,omitempty" jsonschema:"count only requests for this media-server user id"`
}

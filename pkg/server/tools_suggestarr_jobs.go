package server

import "github.com/GauranshMathur/ARR_MCP/pkg/arr"

// --- suggestarr job-management tool inputs ---

// SuggestarrCreateJobArgs is the input for suggestarr_create_job.
type SuggestarrCreateJobArgs struct {
	InstanceArg
	arr.SuggestarrJobCreate
}

// SuggestarrUpdateJobArgs is the input for suggestarr_update_job.
type SuggestarrUpdateJobArgs struct {
	InstanceArg
	JobID int `json:"jobId" jsonschema:"job id from suggestarr_list_jobs"`
	arr.SuggestarrJobUpdate
}

// SuggestarrSetJobEnabledArgs is the input for suggestarr_set_job_enabled.
type SuggestarrSetJobEnabledArgs struct {
	InstanceArg
	JobID   int  `json:"jobId" jsonschema:"job id from suggestarr_list_jobs"`
	Enabled bool `json:"enabled" jsonschema:"true to enable the job, false to disable it"`
}

// SuggestarrListJobOptionsArgs is the input for suggestarr_list_job_options.
type SuggestarrListJobOptionsArgs struct {
	InstanceArg
	Kind      string `json:"kind" jsonschema:"genres, languages, keywords, watch_regions or watch_providers"`
	MediaType string `json:"mediaType,omitempty" jsonschema:"only for genres: movie, tv or both; defaults to both"`
	Query     string `json:"query,omitempty" jsonschema:"only for keywords, required: the text to search, 2 to 100 characters"`
	Region    string `json:"region,omitempty" jsonschema:"only for watch_providers, required: a two-letter region code such as US, from watch_regions"`
}

// SuggestarrJobHistoryArgs is the input for suggestarr_job_history.
type SuggestarrJobHistoryArgs struct {
	InstanceArg
	JobID int `json:"jobId,omitempty" jsonschema:"only runs of this job; omit for the runs of every job the account can see"`
	Limit int `json:"limit,omitempty" jsonschema:"most runs to return, 1 to 500; defaults to 50, or 100 without jobId"`
}

// SuggestarrVerifyListArgs is the input for suggestarr_verify_list.
type SuggestarrVerifyListArgs struct {
	InstanceArg
	ListProvider string `json:"listProvider" jsonschema:"trakt or mdblist"`
	ListURL      string `json:"listUrl" jsonschema:"https URL of a public list, without query parameters"`
}

// SuggestarrPreviewListArgs is the input for suggestarr_preview_list.
type SuggestarrPreviewListArgs struct {
	SuggestarrImportListArgs
	Offset int `json:"offset,omitempty" jsonschema:"title to start scanning from; use nextOffset of the previous preview to continue"`
}

// SuggestarrImportListArgs is the input for suggestarr_import_list.
type SuggestarrImportListArgs struct {
	InstanceArg
	ListProvider     string                         `json:"listProvider" jsonschema:"trakt or mdblist"`
	ListURL          string                         `json:"listUrl" jsonschema:"https URL of a public list, without query parameters"`
	MediaType        string                         `json:"mediaType,omitempty" jsonschema:"movie, tv or both; defaults to both"`
	DeliveryMode     string                         `json:"deliveryMode,omitempty" jsonschema:"inherit, automatic or manual; manual holds suggestions for approval; defaults to inherit"`
	SeerIdentityMode string                         `json:"seerIdentityMode,omitempty" jsonschema:"matching_user, technical_user or admin_user; defaults to technical_user"`
	RequestProfiles  *arr.SuggestarrRequestProfiles `json:"requestProfiles,omitempty" jsonschema:"where requests go, per media type"`
}

func (a SuggestarrImportListArgs) config(offset int) arr.SuggestarrListConfig {
	return arr.SuggestarrListConfig{
		ListProvider: a.ListProvider, ListURL: a.ListURL, MediaType: a.MediaType, DeliveryMode: a.DeliveryMode,
		SeerIdentityMode: a.SeerIdentityMode, RequestProfiles: a.RequestProfiles, Offset: offset,
	}
}

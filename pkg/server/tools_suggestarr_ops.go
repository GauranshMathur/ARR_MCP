package server

import "github.com/GauranshMathur/ARR_MCP/pkg/arr"

// --- suggestarr operation tool inputs ---

// SuggestarrRemoveBlacklistArgs names a blacklisted title.
type SuggestarrRemoveBlacklistArgs struct {
	InstanceArg
	MediaType string `json:"mediaType" jsonschema:"movie or tv"`
	TMDBID    int    `json:"tmdbId" jsonschema:"TMDb id from suggestarr_list_blacklist"`
}

// SuggestarrClearFeedbackArgs names what to clear feedback on.
type SuggestarrClearFeedbackArgs struct {
	InstanceArg
	SuggestionID int    `json:"suggestionId,omitempty" jsonschema:"a suggestion id from suggestarr_list_suggestions; use this or mediaType with tmdbId"`
	MediaType    string `json:"mediaType,omitempty" jsonschema:"movie or tv, with tmdbId, for a title SuggestArr requested"`
	TMDBID       int    `json:"tmdbId,omitempty" jsonschema:"TMDb id, with mediaType"`
	MediaUserID  string `json:"mediaUserId,omitempty" jsonschema:"only with mediaType and tmdbId: the linked media-server user the verdict belongs to"`
}

// SuggestarrSetFeedbackArgs is the input for suggestarr_set_feedback.
type SuggestarrSetFeedbackArgs struct {
	InstanceArg
	SuggestionID int    `json:"suggestionId,omitempty" jsonschema:"a suggestion id from suggestarr_list_suggestions; use this or mediaType with tmdbId"`
	MediaType    string `json:"mediaType,omitempty" jsonschema:"movie or tv, with tmdbId, for a title SuggestArr requested"`
	TMDBID       int    `json:"tmdbId,omitempty" jsonschema:"TMDb id, with mediaType"`
	MediaUserID  string `json:"mediaUserId,omitempty" jsonschema:"only with mediaType and tmdbId: the linked media-server user the verdict belongs to"`
	Feedback     string `json:"feedback" jsonschema:"interested, not_interested, already_seen, seen_liked, seen_disliked, too_similar or save_for_later"`
	ReasonType   string `json:"reasonType,omitempty" jsonschema:"genre, provider, content, title or other"`
	ReasonText   string `json:"reasonText,omitempty" jsonschema:"free text, at most 500 characters"`
}

// SuggestarrDryRunArgs is the input for the runs that act on Seerr or on files.
type SuggestarrDryRunArgs struct {
	InstanceArg
	DryRun *bool `json:"dryRun,omitempty" jsonschema:"defaults to true, which only reports what would happen; pass false deliberately to act"`
}

// SuggestarrLogArgs limits a log listing.
type SuggestarrLogArgs struct {
	InstanceArg
	Limit int `json:"limit,omitempty" jsonschema:"newest entries to return, 1 to 500; defaults to 100"`
}

// SuggestarrUpdateCleanupArgs is a partial change to the cleanup settings.
type SuggestarrUpdateCleanupArgs struct {
	InstanceArg
	Enabled   *bool `json:"enabled,omitempty" jsonschema:"turn the scheduled cleanup on or off"`
	DryRun    *bool `json:"dryRun,omitempty" jsonschema:"false lets the scheduled cleanup delete files"`
	GraceDays *int  `json:"graceDays,omitempty" jsonschema:"1 to 365: days since SuggestArr requested a title, and since anyone watched it, before it can be deleted"`
}

// SuggestarrRunCleanupArgs is the input for suggestarr_run_cleanup.
type SuggestarrRunCleanupArgs struct {
	InstanceArg
	DryRun       *bool `json:"dryRun,omitempty" jsonschema:"defaults to true, which only reports what would be deleted; pass false deliberately to delete"`
	ConfirmLarge bool  `json:"confirmLarge,omitempty" jsonschema:"only with dryRun false, and only right after a run answered blocked_large_run: lets that same size of run through"`
}

// SuggestarrApproveProfileArgs is the input for suggestarr_approve_with_profile.
type SuggestarrApproveProfileArgs struct {
	InstanceArg
	IDs   []int                          `json:"ids" jsonschema:"1 to 100 suggestion ids awaiting approval, each once"`
	Movie *arr.SuggestarrApprovalProfile `json:"movie,omitempty" jsonschema:"profile for movie suggestions"`
	TV    *arr.SuggestarrApprovalProfile `json:"tv,omitempty" jsonschema:"profile for tv suggestions"`
}

// SuggestarrAISearchArgs is the input for suggestarr_ai_search.
type SuggestarrAISearchArgs struct {
	InstanceArg
	Query            string `json:"query" jsonschema:"what to look for, in words, at most 500 characters"`
	MediaType        string `json:"mediaType,omitempty" jsonschema:"movie, tv or both; defaults to movie"`
	OriginalLanguage string `json:"originalLanguage,omitempty" jsonschema:"auto (default), any, or a two-letter lowercase language code such as ja"`
	MaxResults       int    `json:"maxResults,omitempty" jsonschema:"1 to 24; defaults to 12. Each result costs a language-model call"`
}

// SuggestarrAIRequestArgs is the input for suggestarr_ai_search_request.
type SuggestarrAIRequestArgs struct {
	InstanceArg
	TMDBID      int    `json:"tmdbId" jsonschema:"TMDb id from suggestarr_ai_search"`
	MediaType   string `json:"mediaType" jsonschema:"movie or tv"`
	Rationale   string `json:"rationale,omitempty" jsonschema:"why, stored with the request"`
	SearchQuery string `json:"searchQuery,omitempty" jsonschema:"the search that found it; stored as the reason in preference to rationale"`
}

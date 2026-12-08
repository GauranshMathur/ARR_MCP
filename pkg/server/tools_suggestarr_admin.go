package server

// --- suggestarr administration tool inputs ---

// SuggestarrUserIDArgs identifies one SuggestArr account.
type SuggestarrUserIDArgs struct {
	InstanceArg
	UserID int `json:"userId" jsonschema:"account id from suggestarr_list_users"`
}

// SuggestarrCreateUserArgs is the input for suggestarr_create_user.
type SuggestarrCreateUserArgs struct {
	InstanceArg
	Username string `json:"username" jsonschema:"at most 64 characters"`
	Password string `json:"password" jsonschema:"at least 8 characters; sent to SuggestArr and never returned"`
	Role     string `json:"role,omitempty" jsonschema:"user or admin; defaults to user"`
}

// SuggestarrUpdateUserArgs is the input for suggestarr_update_user. Only the
// fields given are changed.
type SuggestarrUpdateUserArgs struct {
	InstanceArg
	UserID          int      `json:"userId" jsonschema:"account id from suggestarr_list_users"`
	Role            *string  `json:"role,omitempty" jsonschema:"user or admin"`
	Active          *bool    `json:"active,omitempty" jsonschema:"false deactivates the account"`
	CanManageAI     *bool    `json:"canManageAi,omitempty" jsonschema:"may manage AI settings"`
	SeerUserID      *int     `json:"seerUserId,omitempty" jsonschema:"the Seerr user its requests are made as"`
	ClearSeerUserID bool     `json:"clearSeerUserId,omitempty" jsonschema:"remove the Seerr user; not with seerUserId"`
	VisibleTabs     []string `json:"visibleTabs,omitempty" jsonschema:"one or more of requests, ai_search, jobs, profile; replaces the current tabs"`
}

// SuggestarrSetUserPermissionsArgs is the input for suggestarr_set_user_permissions.
type SuggestarrSetUserPermissionsArgs struct {
	InstanceArg
	UserID          int      `json:"userId" jsonschema:"account id from suggestarr_list_users"`
	CanManageAI     *bool    `json:"canManageAi,omitempty" jsonschema:"may manage AI settings"`
	SeerUserID      *int     `json:"seerUserId,omitempty" jsonschema:"the Seerr user its requests are made as"`
	ClearSeerUserID bool     `json:"clearSeerUserId,omitempty" jsonschema:"remove the Seerr user; not with seerUserId"`
	VisibleTabs     []string `json:"visibleTabs,omitempty" jsonschema:"one or more of requests, ai_search, jobs, profile; replaces the current tabs"`
}

// SuggestarrLinkUserArgs is the input for suggestarr_link_user.
type SuggestarrLinkUserArgs struct {
	InstanceArg
	UserID           int    `json:"userId" jsonschema:"account id from suggestarr_list_users"`
	Provider         string `json:"provider" jsonschema:"jellyfin, plex or emby"`
	ExternalUserID   string `json:"externalUserId" jsonschema:"the user's id on the media server"`
	ExternalUsername string `json:"externalUsername" jsonschema:"the user's name on the media server"`
}

// SuggestarrSectionArgs names a settings section.
type SuggestarrSectionArgs struct {
	InstanceArg
	Section string `json:"section" jsonschema:"services, database, content_filters or advanced"`
}

// SuggestarrUpdateSettingArgs is the input for suggestarr_update_setting.
type SuggestarrUpdateSettingArgs struct {
	InstanceArg
	Section  string         `json:"section" jsonschema:"services, database, content_filters or advanced"`
	Settings map[string]any `json:"settings" jsonschema:"setting names with their new values: true or false for flags, whole numbers for counts; only the keys named are changed"`
}

// SuggestarrSetLogLevelArgs is the input for suggestarr_set_log_level.
type SuggestarrSetLogLevelArgs struct {
	InstanceArg
	Level string `json:"level" jsonschema:"DEBUG, INFO, WARNING or ERROR"`
}

// SuggestarrTestConnectionArgs is the input for suggestarr_test_connection.
type SuggestarrTestConnectionArgs struct {
	InstanceArg
	Service string `json:"service" jsonschema:"radarr, sonarr, seer or jellyfin"`
}

// SuggestarrGetRecapArgs is the input for suggestarr_get_recap.
type SuggestarrGetRecapArgs struct {
	InstanceArg
	Year int `json:"year,omitempty" jsonschema:"a year from 2000 for that year's recap; omit for everything ever requested"`
}

// SuggestarrListWatchedHistoryArgs is the input for suggestarr_list_watched_history.
type SuggestarrListWatchedHistoryArgs struct {
	InstanceArg
	Page    int `json:"page,omitempty" jsonschema:"page number starting at 1"`
	PerPage int `json:"perPage,omitempty" jsonschema:"titles per page, 1 to 100; defaults to 25"`
}

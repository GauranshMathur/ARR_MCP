package arr

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// requests lists the non-login calls the fake saw, as "METHOD /path".
func requests(f *suggestarrFake) []string {
	var out []string
	for _, p := range f.paths {
		if !strings.HasSuffix(p, "/api/auth/login") {
			out = append(out, p)
		}
	}
	return out
}

func wantNoRequest(t *testing.T, f *suggestarrFake, err error, contains string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), contains) {
		t.Errorf("error = %v, want one containing %q", err, contains)
	}
	if got := requests(f); len(got) != 0 {
		t.Errorf("bad input reached the service: %v", got)
	}
}

func jp[T any](v T) *T { return &v }

func jsonEq(t *testing.T, got, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("body %q is not JSON: %v", got, err)
	}
	_ = json.Unmarshal([]byte(want), &w)
	gb, _ := json.Marshal(g)
	wb, _ := json.Marshal(w)
	if string(gb) != string(wb) {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestSuggestarrCreateJobSendsOnlyWhatWasGivenAndNeverIsSystem(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{"POST /api/jobs": `{"status":"success","job_id":12}`})

	got, err := SuggestarrCreateJob(context.Background(), c, SuggestarrJobCreate{
		Name: "Weekly", JobType: "discover", MediaType: "movie",
		ScheduleType: "cron", ScheduleValue: "0 3 * * 1",
		Filters:         map[string]any{"genres": []int{18}},
		Enabled:         jp(false),
		RequestProfiles: &SuggestarrRequestProfiles{Movie: &SuggestarrRequestProfile{ProfileID: jp(4), RootFolder: jp("/movies"), Tags: []int{2}}},
	})
	if err != nil {
		t.Fatalf("SuggestarrCreateJob: %v", err)
	}
	if got.JobID != 12 {
		t.Errorf("result = %+v", got)
	}
	if r := requests(f); len(r) != 1 || r[0] != "POST /api/jobs" {
		t.Errorf("requests = %v", r)
	}
	jsonEq(t, f.lastBody, `{"name":"Weekly","job_type":"discover","media_type":"movie","schedule_type":"cron",
		"schedule_value":"0 3 * * 1","filters":{"genres":[18]},"enabled":false,
		"request_profiles":{"movie":{"profileId":4,"rootFolder":"/movies","tags":[2]}}}`)
	if strings.Contains(f.lastBody, "is_system") {
		t.Errorf("is_system must never be sent: %s", f.lastBody)
	}
}

func TestSuggestarrCreateJobDefaultsTypeAndSendsEmptyFilters(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{"POST /api/jobs": `{"status":"success","job_id":1}`})
	_, err := SuggestarrCreateJob(context.Background(), c, SuggestarrJobCreate{
		Name: "x", MediaType: "tv", ScheduleType: "preset", ScheduleValue: "Daily",
	})
	if err != nil {
		t.Fatalf("SuggestarrCreateJob: %v", err)
	}
	jsonEq(t, f.lastBody, `{"name":"x","job_type":"discover","media_type":"tv","schedule_type":"preset","schedule_value":"Daily","filters":{}}`)
}

func TestSuggestarrCreateJobRefusesBadInputBeforeAnyRequest(t *testing.T) {
	ok := SuggestarrJobCreate{Name: "n", JobType: "discover", MediaType: "movie", ScheduleType: "preset", ScheduleValue: "daily"}
	cases := []struct {
		name   string
		mut    func(j *SuggestarrJobCreate)
		expect string
	}{
		{"blank name", func(j *SuggestarrJobCreate) { j.Name = " " }, "name"},
		{"job type", func(j *SuggestarrJobCreate) { j.JobType = "x" }, "jobType"},
		{"discover both", func(j *SuggestarrJobCreate) { j.MediaType = "both" }, "mediaType"},
		{"schedule type", func(j *SuggestarrJobCreate) { j.ScheduleType = "x" }, "scheduleType"},
		{"preset", func(j *SuggestarrJobCreate) { j.ScheduleValue = "monthly" }, "every_hour"},
		{"cron fields", func(j *SuggestarrJobCreate) { j.ScheduleType, j.ScheduleValue = "cron", "* * *" }, "5 fields"},
		{"delivery", func(j *SuggestarrJobCreate) { j.DeliveryMode = "x" }, "deliveryMode"},
		{"approval", func(j *SuggestarrJobCreate) { j.ApprovalPauseMode = "x" }, "approvalPauseMode"},
		{"identity", func(j *SuggestarrJobCreate) { j.SeerIdentityMode = "x" }, "seerIdentityMode"},
		{"days", func(j *SuggestarrJobCreate) { j.UnwatchedSuggestionDays = jp(0) }, "unwatchedSuggestionDays"},
		{"per user", func(j *SuggestarrJobCreate) { j.MaxRequestsPerUser = jp(1001) }, "maxRequestsPerUser"},
		{"window", func(j *SuggestarrJobCreate) { j.RequestWindowHours = jp(0) }, "requestWindowHours"},
		{"trakt users", func(j *SuggestarrJobCreate) { j.JobType = "trakt_recommendations" }, "exactly one"},
		{"list filters", func(j *SuggestarrJobCreate) { j.JobType = "list_import" }, "list_provider"},
		{"list max", func(j *SuggestarrJobCreate) {
			j.JobType, j.Filters, j.MaxResults = "list_import", map[string]any{"list_provider": "trakt", "list_url": "https://trakt.tv/users/a/lists/b"}, jp(1001)
		}, "maxResults"},
		{"profile key", func(j *SuggestarrJobCreate) {
			j.RequestProfiles = &SuggestarrRequestProfiles{Movie: &SuggestarrRequestProfile{ServerID: jp(1)}}
		}, "together"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, f := suggestarrWith(t, nil)
			j := ok
			tc.mut(&j)
			_, err := SuggestarrCreateJob(context.Background(), c, j)
			wantNoRequest(t, f, err, tc.expect)
		})
	}
}

func TestSuggestarrCreateJobSurfacesABusinessError(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{"POST /api/jobs": `{"status":"error","message":"Invalid schedule"}`})
	_, err := SuggestarrCreateJob(context.Background(), c, SuggestarrJobCreate{
		Name: "n", MediaType: "movie", ScheduleType: "preset", ScheduleValue: "daily",
	})
	if err == nil || !strings.Contains(err.Error(), "Invalid schedule") {
		t.Errorf("error = %v, want SuggestArr's message", err)
	}
}

func TestSuggestarrUpdateJobSendsOnlySetFieldsAndReportsThem(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{"PUT /api/jobs/7": `{"status":"success","message":"Job updated"}`})

	got, err := SuggestarrUpdateJob(context.Background(), c, 7, SuggestarrJobUpdate{
		Name: jp("New"), MaxResults: jp(0), Enabled: jp(false),
		Filters: map[string]any{}, UserIDs: []string{},
		RequestProfiles: &SuggestarrRequestProfiles{},
	})
	if err != nil {
		t.Fatalf("SuggestarrUpdateJob: %v", err)
	}
	if r := requests(f); len(r) != 1 || r[0] != "PUT /api/jobs/7" {
		t.Errorf("requests = %v", r)
	}
	jsonEq(t, f.lastBody, `{"name":"New","max_results":0,"enabled":false,"filters":{},"user_ids":[],"request_profiles":{}}`)
	if got.JobID != 7 || got.Count != 6 || strings.Join(got.Updated, ",") != "enabled,filters,maxResults,name,requestProfiles,userIds" {
		t.Errorf("result = %+v", got)
	}
}

func TestSuggestarrUpdateJobRefusesNoFieldAndBadInput(t *testing.T) {
	cases := []struct {
		name   string
		id     int
		in     SuggestarrJobUpdate
		expect string
	}{
		{"nothing", 7, SuggestarrJobUpdate{}, "at least one"},
		{"bad id", 0, SuggestarrJobUpdate{Name: jp("x")}, "jobId"},
		{"blank name", 7, SuggestarrJobUpdate{Name: jp("")}, "name"},
		{"media", 7, SuggestarrJobUpdate{MediaType: jp("x")}, "mediaType"},
		{"job type", 7, SuggestarrJobUpdate{JobType: jp("x")}, "jobType"},
		{"schedule pair", 7, SuggestarrJobUpdate{ScheduleType: jp("cron"), ScheduleValue: jp("bad")}, "5 fields"},
		{"delivery", 7, SuggestarrJobUpdate{DeliveryMode: jp("x")}, "deliveryMode"},
		{"max results", 7, SuggestarrJobUpdate{MaxResults: jp(-1)}, "maxResults"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, f := suggestarrWith(t, nil)
			_, err := SuggestarrUpdateJob(context.Background(), c, tc.id, tc.in)
			wantNoRequest(t, f, err, tc.expect)
		})
	}
}

func TestSuggestarrSetJobEnabledTogglesOnlyWhenTheStateDiffers(t *testing.T) {
	routes := map[string]string{
		"GET /api/jobs/7":         `{"status":"success","job":{"id":7,"name":"W","enabled":true}}`,
		"POST /api/jobs/7/toggle": `{"status":"success","enabled":false,"message":"Job disabled"}`,
	}
	c, f := suggestarrWith(t, routes)

	got, err := SuggestarrSetJobEnabled(context.Background(), c, 7, false)
	if err != nil {
		t.Fatalf("SuggestarrSetJobEnabled: %v", err)
	}
	if !got.Changed || got.Enabled || got.JobID != 7 {
		t.Errorf("result = %+v", got)
	}
	if r := strings.Join(requests(f), ","); r != "GET /api/jobs/7,POST /api/jobs/7/toggle" {
		t.Errorf("requests = %s", r)
	}

	c, f = suggestarrWith(t, routes)
	got, err = SuggestarrSetJobEnabled(context.Background(), c, 7, true)
	if err != nil {
		t.Fatalf("SuggestarrSetJobEnabled: %v", err)
	}
	if got.Changed || !got.Enabled {
		t.Errorf("result = %+v, want unchanged and enabled", got)
	}
	if r := strings.Join(requests(f), ","); r != "GET /api/jobs/7" {
		t.Errorf("requests = %s, want only the read", r)
	}
}

func TestSuggestarrSetJobEnabledFailsWhenTheToggleLandsElsewhere(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{
		"GET /api/jobs/7":         `{"status":"success","job":{"id":7,"enabled":true}}`,
		"POST /api/jobs/7/toggle": `{"status":"success","enabled":true}`,
	})
	if _, err := SuggestarrSetJobEnabled(context.Background(), c, 7, false); err == nil {
		t.Error("want an error when the state after the toggle is not the one asked for")
	}
}

func TestSuggestarrSetJobEnabledRejectsABadID(t *testing.T) {
	c, f := suggestarrWith(t, nil)
	_, err := SuggestarrSetJobEnabled(context.Background(), c, 0, true)
	wantNoRequest(t, f, err, "jobId")
}

func TestSuggestarrDeleteJobReadsFirstAndRefusesSystemJobs(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/jobs/7":    `{"status":"success","job":{"id":7,"name":"Weekly","is_system":false}}`,
		"DELETE /api/jobs/7": `{"status":"success","message":"Job deleted"}`,
		"GET /api/jobs/1":    `{"status":"success","job":{"id":1,"name":"Sys","is_system":true}}`,
	})
	got, err := SuggestarrDeleteJob(context.Background(), c, 7)
	if err != nil {
		t.Fatalf("SuggestarrDeleteJob: %v", err)
	}
	if got.JobID != 7 || got.Name != "Weekly" || !got.Deleted {
		t.Errorf("result = %+v", got)
	}
	if r := strings.Join(requests(f), ","); r != "GET /api/jobs/7,DELETE /api/jobs/7" {
		t.Errorf("requests = %s", r)
	}

	c, f = suggestarrWith(t, map[string]string{"GET /api/jobs/1": `{"status":"success","job":{"id":1,"is_system":true}}`})
	_, err = SuggestarrDeleteJob(context.Background(), c, 1)
	if err == nil || !strings.Contains(err.Error(), "system job") {
		t.Errorf("error = %v, want a refusal", err)
	}
	if r := strings.Join(requests(f), ","); r != "GET /api/jobs/1" {
		t.Errorf("requests = %s, a system job must never be sent a DELETE", r)
	}
}

func TestSuggestarrRunAllJobsReadsTheAcceptedAnswer(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/jobs/run-all": `{"status":"success","message":"Running 2 job(s) in the background.","jobs_count":3,"busy_jobs":[5]}`,
	})
	got, err := SuggestarrRunAllJobs(context.Background(), c)
	if err != nil {
		t.Fatalf("SuggestarrRunAllJobs: %v", err)
	}
	if got.JobsCount != 3 || got.Started != 2 || len(got.BusyJobIDs) != 1 || got.BusyJobIDs[0] != 5 {
		t.Errorf("result = %+v", got)
	}
	if r := requests(f); len(r) != 1 || r[0] != "POST /api/jobs/run-all" {
		t.Errorf("requests = %v", r)
	}
}

func TestSuggestarrJobDefaults(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{
		"GET /api/jobs/defaults": `{"status":"success","defaults":{"vote_average_gte":6.5,"vote_count_gte":null,"request_first_season_only":true}}`,
	})
	got, err := SuggestarrGetJobDefaults(context.Background(), c)
	if err != nil {
		t.Fatalf("SuggestarrGetJobDefaults: %v", err)
	}
	if got.VoteAverageGTE != 6.5 || got.VoteCountGTE != nil || !got.RequestFirstSeasonOnly {
		t.Errorf("defaults = %+v", got)
	}
}

func TestSuggestarrListJobOptionsMapsKindsToFixedPaths(t *testing.T) {
	cases := []struct {
		in    SuggestarrJobOptionsQuery
		route string
		body  string
		query string
		first SuggestarrOption
	}{
		{SuggestarrJobOptionsQuery{Kind: "genres", MediaType: "tv"}, "GET /api/jobs/genres/tv", `{"status":"success","genres":[{"id":18,"name":"Drama"}]}`, "", SuggestarrOption{ID: "18", Name: "Drama"}},
		{SuggestarrJobOptionsQuery{Kind: "genres"}, "GET /api/jobs/genres/both", `{"status":"success","genres":[{"id":18,"name":"Drama"}]}`, "", SuggestarrOption{ID: "18", Name: "Drama"}},
		{SuggestarrJobOptionsQuery{Kind: "languages"}, "GET /api/jobs/languages", `{"status":"success","languages":[{"iso_639_1":"fr","english_name":"French","name":"Français"}]}`, "", SuggestarrOption{ID: "fr", Name: "French"}},
		{SuggestarrJobOptionsQuery{Kind: "keywords", Query: " space "}, "GET /api/jobs/keywords", `{"status":"success","keywords":[{"id":9882,"name":"space"}]}`, "query=space", SuggestarrOption{ID: "9882", Name: "space"}},
		{SuggestarrJobOptionsQuery{Kind: "watch_regions"}, "GET /api/jobs/watch-regions", `{"status":"success","regions":[{"iso_3166_1":"DE","english_name":"Germany"}]}`, "", SuggestarrOption{ID: "DE", Name: "Germany"}},
		{SuggestarrJobOptionsQuery{Kind: "watch_providers", Region: "de"}, "GET /api/jobs/watch-providers", `{"status":"success","providers":[{"provider_id":8,"provider_name":"Netflix"}]}`, "region=DE", SuggestarrOption{ID: "8", Name: "Netflix"}},
	}
	for _, tc := range cases {
		t.Run(tc.in.Kind+tc.in.MediaType, func(t *testing.T) {
			c, f := suggestarrWith(t, map[string]string{tc.route: tc.body})
			got, err := SuggestarrListJobOptions(context.Background(), c, tc.in)
			if err != nil {
				t.Fatalf("SuggestarrListJobOptions: %v", err)
			}
			if r := requests(f); len(r) != 1 || r[0] != tc.route {
				t.Errorf("requests = %v, want %s", r, tc.route)
			}
			if f.lastQuery.Encode() != tc.query {
				t.Errorf("query = %q, want %q", f.lastQuery.Encode(), tc.query)
			}
			if got.Count != 1 || got.Options[0] != tc.first || got.Kind != tc.in.Kind {
				t.Errorf("result = %+v", got)
			}
		})
	}
}

func TestSuggestarrListJobOptionsRefusesBadInputBeforeAnyRequest(t *testing.T) {
	for name, in := range map[string]SuggestarrJobOptionsQuery{
		"kind":          {Kind: "../users"},
		"empty kind":    {},
		"media type":    {Kind: "genres", MediaType: "../x"},
		"short keyword": {Kind: "keywords", Query: "a"},
		"no keyword":    {Kind: "keywords"},
		"long keyword":  {Kind: "keywords", Query: strings.Repeat("a", 101)},
		"no region":     {Kind: "watch_providers"},
		"bad region":    {Kind: "watch_providers", Region: "US&x=1"},
	} {
		t.Run(name, func(t *testing.T) {
			c, f := suggestarrWith(t, nil)
			_, err := SuggestarrListJobOptions(context.Background(), c, in)
			wantNoRequest(t, f, err, "")
		})
	}
}

func TestSuggestarrQueueStatus(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{
		"GET /api/jobs/queue-status": `{"status":"success","queued":3,"submitting":1,"submitted":8,"failed":2,"total_pending":4,"unavailable_since":"Tue, 01 Dec 2026 10:00:00 GMT"}`,
	})
	got, err := SuggestarrGetQueueStatus(context.Background(), c)
	if err != nil {
		t.Fatalf("SuggestarrGetQueueStatus: %v", err)
	}
	want := SuggestarrQueueStatus{Queued: 3, Submitting: 1, Submitted: 8, Failed: 2, TotalPending: 4, UnavailableSince: "2026-12-01T10:00:00Z"}
	if got != want {
		t.Errorf("status = %+v, want %+v", got, want)
	}
}

func TestSuggestarrJobHistoryPicksTheRouteAndClampsNothing(t *testing.T) {
	row := `{"id":5,"job_id":7,"started_at":"2026-12-01T03:00:00","finished_at":null,"status":"failed","results_count":4,"requested_count":0,"error_message":"boom","job_name":"W","trigger_source":"schedule"}`
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/jobs/history":   `{"status":"success","history":[` + row + `]}`,
		"GET /api/jobs/7/history": `{"status":"success","job_name":"W","history":[` + row + `]}`,
	})
	all, err := SuggestarrGetJobHistory(context.Background(), c, 0, 10)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if r := requests(f); r[0] != "GET /api/jobs/history" || f.lastQuery.Encode() != "limit=10" {
		t.Errorf("requests = %v query %q", r, f.lastQuery.Encode())
	}
	if all.Count != 1 || all.Runs[0].Status != "failed" || all.Runs[0].ErrorMessage != "boom" || all.Runs[0].StartedAt != "2026-12-01T03:00:00" {
		t.Errorf("history = %+v", all)
	}

	one, err := SuggestarrGetJobHistory(context.Background(), c, 7, 0)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if r := requests(f); r[len(r)-1] != "GET /api/jobs/7/history" || f.lastQuery.Encode() != "" {
		t.Errorf("requests = %v query %q", r, f.lastQuery.Encode())
	}
	if one.JobName != "W" {
		t.Errorf("job name = %q", one.JobName)
	}
}

func TestSuggestarrJobHistoryRefusesBadLimitsAndIDs(t *testing.T) {
	for name, tc := range map[string][2]int{"limit": {0, 501}, "negative limit": {0, -1}, "id": {-1, 0}} {
		t.Run(name, func(t *testing.T) {
			c, f := suggestarrWith(t, nil)
			_, err := SuggestarrGetJobHistory(context.Background(), c, tc[0], tc[1])
			wantNoRequest(t, f, err, "")
		})
	}
}

func TestSuggestarrLLMStatusReturnsOnlyTwoFlags(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{
		"GET /api/jobs/llm-status": `{"status":"success","configured":true,"advanced_algorithm_enabled":false,"api_key":"sk-secret","token":"t"}`,
	})
	got, err := SuggestarrGetLLMStatus(context.Background(), c)
	if err != nil {
		t.Fatalf("SuggestarrGetLLMStatus: %v", err)
	}
	if !got.Configured || got.AdvancedAlgorithmEnabled {
		t.Errorf("status = %+v", got)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "sk-secret") {
		t.Errorf("leaked a key: %s", raw)
	}
}

func TestSuggestarrVerifyListPutsTheProviderAtTheTopLevel(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/jobs/lists/verify": `{"status":"success","data":{"name":"Best","provider":"trakt"}}`,
	})
	got, err := SuggestarrVerifyList(context.Background(), c, "trakt", "https://trakt.tv/users/a/lists/b")
	if err != nil {
		t.Fatalf("SuggestarrVerifyList: %v", err)
	}
	jsonEq(t, f.lastBody, `{"list_provider":"trakt","list_url":"https://trakt.tv/users/a/lists/b"}`)
	if got.Name != "Best" || got.Provider != "trakt" {
		t.Errorf("result = %+v", got)
	}
}

func TestSuggestarrListConfigRefusesBadInputBeforeAnyRequest(t *testing.T) {
	ok := SuggestarrListConfig{ListProvider: "trakt", ListURL: "https://trakt.tv/users/a/lists/b"}
	cases := map[string]func(*SuggestarrListConfig){
		"provider":   func(l *SuggestarrListConfig) { l.ListProvider = "imdb" },
		"http":       func(l *SuggestarrListConfig) { l.ListURL = "http://trakt.tv/users/a/lists/b" },
		"empty url":  func(l *SuggestarrListConfig) { l.ListURL = "" },
		"media":      func(l *SuggestarrListConfig) { l.MediaType = "x" },
		"delivery":   func(l *SuggestarrListConfig) { l.DeliveryMode = "x" },
		"identity":   func(l *SuggestarrListConfig) { l.SeerIdentityMode = "x" },
		"offset":     func(l *SuggestarrListConfig) { l.Offset = 10000001 },
		"neg offset": func(l *SuggestarrListConfig) { l.Offset = -1 },
	}
	for name, mut := range cases {
		t.Run(name, func(t *testing.T) {
			c, f := suggestarrWith(t, nil)
			l := ok
			mut(&l)
			if _, err := SuggestarrPreviewList(context.Background(), c, l); err == nil {
				t.Error("preview accepted it")
			}
			if l.Offset == 0 {
				if _, err := SuggestarrImportList(context.Background(), c, l); err == nil {
					t.Error("import accepted it")
				}
			}
			if r := requests(f); len(r) != 0 {
				t.Errorf("bad input reached the service: %v", r)
			}
		})
	}
	c, f := suggestarrWith(t, nil)
	_, err := SuggestarrVerifyList(context.Background(), c, "imdb", "https://trakt.tv/x")
	wantNoRequest(t, f, err, "listProvider")
}

func TestSuggestarrPreviewListSendsFiltersAndReadsPaging(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/jobs/lists/preview": `{"status":"success","items":[{"tmdb_id":603,"media_type":"movie","title":"The Matrix","release_date":"1999-03-31","vote_average":8.2}],
			"scanned_count":100,"next_offset":100,"has_more":true}`,
	})
	got, err := SuggestarrPreviewList(context.Background(), c, SuggestarrListConfig{
		ListProvider: "mdblist", ListURL: "https://mdblist.com/lists/a/b", MediaType: "movie", Offset: 0,
	})
	if err != nil {
		t.Fatalf("SuggestarrPreviewList: %v", err)
	}
	jsonEq(t, f.lastBody, `{"filters":{"list_provider":"mdblist","list_url":"https://mdblist.com/lists/a/b"},"media_type":"movie","offset":0}`)
	if got.Count != 1 || got.ScannedCount != 100 || got.NextOffset != 100 || !got.HasMore || got.Items[0].TMDBID != "603" || got.Items[0].Title != "The Matrix" {
		t.Errorf("preview = %+v", got)
	}
}

func TestSuggestarrImportListStartsTheBackgroundImport(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/jobs/lists/import": `{"status":"success","data":{"id":"r-1","status":"queued","scanned_count":0,"requested_count":0,"last_error":null,"list_url":"https://trakt.tv/users/a/lists/b","list_provider":"trakt"}}`,
	})
	got, err := SuggestarrImportList(context.Background(), c, SuggestarrListConfig{
		ListProvider: "trakt", ListURL: "https://trakt.tv/users/a/lists/b", DeliveryMode: "manual",
		RequestProfiles: &SuggestarrRequestProfiles{TV: &SuggestarrRequestProfile{ProfileID: jp(1), RootFolder: jp("/tv")}},
	})
	if err != nil {
		t.Fatalf("SuggestarrImportList: %v", err)
	}
	jsonEq(t, f.lastBody, `{"filters":{"list_provider":"trakt","list_url":"https://trakt.tv/users/a/lists/b"},
		"delivery_mode":"manual","request_profiles":{"tv":{"profileId":1,"rootFolder":"/tv"}}}`)
	if got.ID != "r-1" || got.Status != "queued" || got.ListProvider != "trakt" {
		t.Errorf("import = %+v", got)
	}
}

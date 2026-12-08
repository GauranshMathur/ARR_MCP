package arr

import (
	"context"
	"strings"
	"testing"
)

// suggestarrWith serves the given "METHOD /path" bodies behind the fake login.
func suggestarrWith(t *testing.T, routes map[string]string) (*Client, *suggestarrFake) {
	t.Helper()
	f := fakeSuggestarr(t)
	f.responses = routes
	return suggestarrClient(f), f
}

func TestSuggestarrIdentityReadsTheSignedInAccount(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{
		"GET /api/v1/me": `{"data":{"id":3,"username":"mcp","role":"admin","permissions":{"can_manage_ai":true},
			"authentication":{"method":"jwt","api_key_id":null,"api_key_name":null}}}`,
	})

	got, err := SuggestarrGetIdentity(context.Background(), c)
	if err != nil {
		t.Fatalf("SuggestarrGetIdentity: %v", err)
	}
	want := SuggestarrIdentity{ID: "3", Username: "mcp", Role: "admin", CanManageAI: true, Method: "jwt"}
	if got != want {
		t.Errorf("identity = %+v, want %+v", got, want)
	}
}

func TestSuggestarrListJobsPagesFiltersAndDropsFilters(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/v1/jobs": `{"data":[{"id":7,"name":"Weekly movies","job_type":"discover","media_type":"movie",
			"enabled":true,"is_system":false,"schedule_type":"cron","schedule_value":"0 3 * * 1","max_results":20,
			"delivery_mode":"manual","approval_pause_mode":"inherit","seer_identity_mode":"admin_user",
			"user_ids":["abc",4],"owner_id":null,"filters":{"with_genres":[18]},"updated_at":"2026-12-01T00:00:00Z"}],
			"meta":{"page":2,"per_page":10,"total":11,"pages":2}}`,
	})
	enabled := true

	got, err := SuggestarrListJobs(context.Background(), c, SuggestarrJobQuery{Page: 2, PerPage: 10, Enabled: &enabled, JobType: "discover"})
	if err != nil {
		t.Fatalf("SuggestarrListJobs: %v", err)
	}
	if q := f.lastQuery.Encode(); q != "enabled=true&job_type=discover&page=2&per_page=10" {
		t.Errorf("query = %q", q)
	}
	if got.Count != 1 || got.Total != 11 || got.Page != 2 || got.Pages != 2 {
		t.Errorf("paging = %+v", got)
	}
	j := got.Jobs[0]
	if j.ID != 7 || j.Name != "Weekly movies" || j.ScheduleValue != "0 3 * * 1" || j.DeliveryMode != "manual" {
		t.Errorf("job = %+v", j)
	}
	if strings.Join(j.UserIDs, ",") != "abc,4" {
		t.Errorf("user ids = %v, want abc and 4 as strings", j.UserIDs)
	}
	if j.Filters != nil {
		t.Errorf("a listing must not carry filters, got %v", j.Filters)
	}
}

func TestSuggestarrListJobsDefaultsPagingAndRejectsABadType(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{"GET /api/v1/jobs": `{"data":[],"meta":{"page":1,"per_page":25,"total":0,"pages":1}}`})

	if _, err := SuggestarrListJobs(context.Background(), c, SuggestarrJobQuery{}); err != nil {
		t.Fatalf("SuggestarrListJobs: %v", err)
	}
	if q := f.lastQuery.Encode(); q != "page=1&per_page=25" {
		t.Errorf("default query = %q, want page=1&per_page=25", q)
	}
	before := len(f.paths)
	if _, err := SuggestarrListJobs(context.Background(), c, SuggestarrJobQuery{JobType: "nope"}); err == nil || !strings.Contains(err.Error(), "discover") {
		t.Errorf("error = %v, want the valid job types", err)
	}
	if _, err := SuggestarrListJobs(context.Background(), c, SuggestarrJobQuery{PerPage: 101}); err == nil || !strings.Contains(err.Error(), "100") {
		t.Errorf("error = %v, want the per_page limit", err)
	}
	if len(f.paths) != before {
		t.Errorf("bad input reached the service: %v", f.paths[before:])
	}
}

func TestSuggestarrGetJobKeepsFilters(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{
		"GET /api/v1/jobs/7": `{"data":{"id":7,"name":"Weekly movies","filters":{"with_genres":[18]},"max_requests_per_user":3}}`,
	})

	got, err := SuggestarrGetJob(context.Background(), c, 7)
	if err != nil {
		t.Fatalf("SuggestarrGetJob: %v", err)
	}
	if got.Filters["with_genres"] == nil || got.MaxRequestsPerUser != 3 {
		t.Errorf("job = %+v, want filters and limits", got)
	}
}

func TestSuggestarrPreviewJobTrimsItems(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/v1/jobs/7/preview": `{"data":{"job_id":7,"items_count":1,"items":[{"tmdb_id":603,"media_type":"movie",
			"title":"The Matrix","release_date":"1999-03-30","poster_path":"/p.jpg","vote_average":8.2,"vote_count":9,
			"overview":"A very long paragraph."}]}}`,
	})

	got, err := SuggestarrPreviewJob(context.Background(), c, 7)
	if err != nil {
		t.Fatalf("SuggestarrPreviewJob: %v", err)
	}
	want := SuggestarrPreviewItem{TMDBID: "603", MediaType: "movie", Title: "The Matrix", ReleaseDate: "1999-03-30", Rating: 8.2}
	if got.JobID != 7 || got.Count != 1 || len(got.Items) != 1 || got.Items[0] != want {
		t.Errorf("preview = %+v, want %+v", got, want)
	}
	if f.lastBody != "" {
		t.Errorf("preview sent a body: %q", f.lastBody)
	}
}

func TestSuggestarrRunJobReturnsTheQueuedRun(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{
		"POST /api/v1/jobs/7/runs": `{"data":{"id":41,"job_id":7,"job_name":"Weekly movies","status":"queued",
			"trigger_source":"api","results_count":0,"requested_count":0,"error_message":null,"started_at":null,"finished_at":null}}`,
	})

	got, err := SuggestarrRunJob(context.Background(), c, 7)
	if err != nil {
		t.Fatalf("SuggestarrRunJob: %v", err)
	}
	if got.ID != 41 || got.Status != "queued" || got.JobName != "Weekly movies" || got.ErrorMessage != "" {
		t.Errorf("run = %+v", got)
	}
}

func TestSuggestarrRunsListAndGet(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/v1/runs": `{"data":[{"id":41,"job_id":7,"status":"failed","error_message":"TMDb timed out"}],
			"meta":{"page":1,"per_page":25,"total":1,"pages":1}}`,
		"GET /api/v1/runs/41": `{"data":{"id":41,"job_id":7,"status":"completed","requested_count":2,"deliveries":[
			{"id":9,"execution_id":41,"job_id":7,"status":"submitted","retry_count":1,"last_error":null,"next_attempt_at":null}]}}`,
	})

	list, err := SuggestarrListRuns(context.Background(), c, SuggestarrRunQuery{JobID: 7, Status: "failed"})
	if err != nil {
		t.Fatalf("SuggestarrListRuns: %v", err)
	}
	if q := f.lastQuery.Encode(); q != "job_id=7&page=1&per_page=25&status=failed" {
		t.Errorf("query = %q", q)
	}
	if list.Count != 1 || list.Runs[0].ErrorMessage != "TMDb timed out" {
		t.Errorf("runs = %+v", list)
	}
	if _, err := SuggestarrListRuns(context.Background(), c, SuggestarrRunQuery{Status: "done"}); err == nil {
		t.Error("expected an error for an unknown status")
	}

	run, err := SuggestarrGetRun(context.Background(), c, 41)
	if err != nil {
		t.Fatalf("SuggestarrGetRun: %v", err)
	}
	if len(run.Deliveries) != 1 || run.Deliveries[0].Status != "submitted" || run.Deliveries[0].RetryCount != 1 {
		t.Errorf("run = %+v, want one submitted delivery", run)
	}
}

func TestSuggestarrListSuggestionsFiltersAndDropsArtwork(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/v1/suggestions": `{"data":[{"id":123,"tmdb_id":"603","media_type":"movie","title":"The Matrix",
			"status":"awaiting_approval","job_id":7,"name":"Weekly movies","execution_id":41,"user_name":"gm",
			"rating":8.2,"release_date":"1999-03-30","retry_count":0,"last_error":null,"created_at":"2026-12-01T00:00:00Z",
			"poster_path":"/p.jpg","overview":"A very long paragraph."}],"meta":{"page":1,"per_page":25,"total":1,"pages":1}}`,
	})

	got, err := SuggestarrListSuggestions(context.Background(), c, SuggestarrSuggestionQuery{
		Status: "awaiting_approval", MediaType: "movie", Search: "matrix", UserID: "u1",
	})
	if err != nil {
		t.Fatalf("SuggestarrListSuggestions: %v", err)
	}
	if q := f.lastQuery.Encode(); q != "media_type=movie&page=1&per_page=25&search=matrix&status=awaiting_approval&user_id=u1" {
		t.Errorf("query = %q", q)
	}
	want := SuggestarrSuggestion{
		ID: 123, TMDBID: "603", MediaType: "movie", Title: "The Matrix", Status: "awaiting_approval", JobID: 7,
		JobName: "Weekly movies", RunID: 41, UserName: "gm", Rating: 8.2, ReleaseDate: "1999-03-30",
		CreatedAt: "2026-12-01T00:00:00Z",
	}
	if got.Count != 1 || got.Suggestions[0] != want {
		t.Errorf("suggestion = %+v, want %+v", got.Suggestions, want)
	}
	if _, err := SuggestarrListSuggestions(context.Background(), c, SuggestarrSuggestionQuery{Status: "pending"}); err == nil ||
		!strings.Contains(err.Error(), "awaiting_approval") {
		t.Errorf("error = %v, want the valid statuses", err)
	}
}

func TestSuggestarrSuggestionActionPostsTheActionAndIDs(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/v1/suggestions/actions": `{"data":{"action":"request_again","updated":2}}`,
	})

	got, err := SuggestarrSuggestionAction(context.Background(), c, "request_again", []int{5, 6}, true)
	if err != nil {
		t.Fatalf("SuggestarrSuggestionAction: %v", err)
	}
	if got.Action != "request_again" || got.Updated != 2 {
		t.Errorf("result = %+v", got)
	}
	if f.lastBody != `{"action":"request_again","ids":[5,6],"remove_blacklist":true}` {
		t.Errorf("body = %s", f.lastBody)
	}
}

// What SuggestArr refuses with a bare validation_error is refused here first,
// with a message that says what to change.
func TestSuggestarrValidateAction(t *testing.T) {
	many := make([]int, 101)
	for i := range many {
		many[i] = i + 1
	}
	bad := []struct {
		name            string
		action          string
		ids             []int
		removeBlacklist bool
		want            string
	}{
		{"unknown action", "delete", []int{1}, false, "approve"},
		{"no ids", "approve", nil, false, "ids"},
		{"too many ids", "approve", many, false, "100"},
		{"duplicate ids", "reject", []int{4, 4}, false, "4"},
		{"remove_blacklist with approve", "approve", []int{1}, true, "request_again"},
	}
	for _, tc := range bad {
		err := suggestarrValidateAction(tc.action, tc.ids, tc.removeBlacklist)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want it to mention %q", tc.name, err, tc.want)
		}
	}
	if err := suggestarrValidateAction("request_again", []int{1, 2}, true); err != nil {
		t.Errorf("valid action refused: %v", err)
	}
}

func TestSuggestarrSuggestionActionMakesNoRequestWhenInvalid(t *testing.T) {
	c, f := suggestarrWith(t, nil)

	if _, err := SuggestarrSuggestionAction(context.Background(), c, "delete", []int{1}, false); err == nil {
		t.Fatal("expected an error")
	}
	if len(f.paths) != 0 {
		t.Errorf("invalid action reached the service: %v", f.paths)
	}
}

func TestSuggestarrRequestsListAndStats(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/v1/requests": `{"data":[{"id":"603","tmdb_id":"603","media_type":"movie","title":"The Matrix",
			"requested_at":"2026-12-01T00:00:00Z","requested_by":"SuggestArr","media_user":{"id":"u1"},
			"source_origin":"discover","source_media_id":null,"metadata":{"poster_path":"/p.jpg","rating":8.2}}],
			"meta":{"page":1,"per_page":25,"total":1,"pages":1}}`,
		"GET /api/v1/requests/stats": `{"data":{"total":290,"today":1,"this_week":4,"this_month":12}}`,
	})

	got, err := SuggestarrListRequests(context.Background(), c, SuggestarrRequestQuery{Sort: "rating_desc", Source: "discover"})
	if err != nil {
		t.Fatalf("SuggestarrListRequests: %v", err)
	}
	if q := f.lastQuery.Encode(); q != "page=1&per_page=25&sort=rating_desc&source=discover" {
		t.Errorf("query = %q", q)
	}
	want := SuggestarrRequest{
		TMDBID: "603", MediaType: "movie", Title: "The Matrix", RequestedAt: "2026-12-01T00:00:00Z",
		RequestedBy: "SuggestArr", MediaUserID: "u1", Source: "discover", Rating: 8.2,
	}
	if got.Count != 1 || got.Requests[0] != want {
		t.Errorf("request = %+v, want %+v", got.Requests, want)
	}
	if _, err := SuggestarrListRequests(context.Background(), c, SuggestarrRequestQuery{Sort: "newest"}); err == nil {
		t.Error("expected an error for an unknown sort")
	}

	stats, err := SuggestarrGetRequestStats(context.Background(), c, "u1")
	if err != nil {
		t.Fatalf("SuggestarrGetRequestStats: %v", err)
	}
	if stats != (SuggestarrRequestStats{Total: 290, Today: 1, ThisWeek: 4, ThisMonth: 12}) || f.lastQuery.Get("user_id") != "u1" {
		t.Errorf("stats = %+v, query = %v", stats, f.lastQuery)
	}
}

func TestSuggestarrInstallationStats(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{
		"GET /api/v1/installation/stats": `{"data":{
			"jobs":{"total":4,"enabled":3,"disabled":1,"system":1,"by_type":{"discover":2,"recommendation":2}},
			"queue":{"total":5,"queued":1,"submitting":0,"submitted":3,"failed":1,"total_pending":1},
			"requests":{"total":290,"today":1,"this_week":4,"this_month":12},
			"runs":{"total":60,"by_status":{"completed":55,"failed":5}},
			"suggestions":{"total":80,"by_status":{"awaiting_approval":6}}}}`,
	})

	got, err := SuggestarrGetInstallationStats(context.Background(), c)
	if err != nil {
		t.Fatalf("SuggestarrGetInstallationStats: %v", err)
	}
	if got.Jobs.Enabled != 3 || got.Jobs.ByType["discover"] != 2 || got.Queue.Failed != 1 || got.Requests.Total != 290 ||
		got.Runs.ByStatus["failed"] != 5 || got.Suggestions.ByStatus["awaiting_approval"] != 6 {
		t.Errorf("stats = %+v", got)
	}
}

// The tool's output schema promises objects for the breakdowns, so a sparse
// answer must not leave them null.
func TestSuggestarrInstallationStatsNeverLeavesABreakdownNull(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{"GET /api/v1/installation/stats": `{"data":{"jobs":{"total":4}}}`})

	got, err := SuggestarrGetInstallationStats(context.Background(), c)
	if err != nil {
		t.Fatalf("SuggestarrGetInstallationStats: %v", err)
	}
	if got.Jobs.ByType == nil || got.Runs.ByStatus == nil || got.Suggestions.ByStatus == nil {
		t.Errorf("breakdowns = %+v, want empty maps, not nil", got)
	}
}

// Live v3.6.0 sends RFC 1123 times on jobs, suggestions and requests, and
// zoneless ISO times in the server's own zone on runs. The first kind is
// unambiguous and is normalised; the second cannot be without knowing the
// server's zone, so it is passed through.
func TestSuggestarrTimesAreNormalisedWhereTheZoneIsKnown(t *testing.T) {
	for in, want := range map[string]string{
		"Sat, 05 Dec 2026 18:21:51 GMT": "2026-12-05T18:21:51Z",
		"2026-12-07T00:02:06.684347":    "2026-12-07T00:02:06.684347",
		"1999-03-30":                    "1999-03-30",
		"":                              "",
	} {
		if got := suggestarrTime(in); got != want {
			t.Errorf("suggestarrTime(%q) = %q, want %q", in, got, want)
		}
	}

	c, _ := suggestarrWith(t, map[string]string{
		"GET /api/v1/jobs/7": `{"data":{"id":7,"updated_at":"Sat, 05 Dec 2026 18:21:51 GMT"}}`,
		"GET /api/v1/suggestions": `{"data":[{"id":1,"tmdb_id":"603","created_at":"Sat, 05 Dec 2026 18:21:51 GMT"}],
			"meta":{"page":1,"per_page":25,"total":1,"pages":1}}`,
		"GET /api/v1/requests": `{"data":[{"tmdb_id":"603","requested_at":"Sat, 05 Dec 2026 18:21:51 GMT","metadata":{}}],
			"meta":{"page":1,"per_page":25,"total":1,"pages":1}}`,
	})
	job, err := SuggestarrGetJob(context.Background(), c, 7)
	if err != nil || job.UpdatedAt != "2026-12-05T18:21:51Z" {
		t.Errorf("job updatedAt = %q (%v)", job.UpdatedAt, err)
	}
	sg, err := SuggestarrListSuggestions(context.Background(), c, SuggestarrSuggestionQuery{})
	if err != nil || sg.Suggestions[0].CreatedAt != "2026-12-05T18:21:51Z" {
		t.Errorf("suggestion createdAt = %+v (%v)", sg.Suggestions, err)
	}
	rq, err := SuggestarrListRequests(context.Background(), c, SuggestarrRequestQuery{})
	if err != nil || rq.Requests[0].RequestedAt != "2026-12-05T18:21:51Z" {
		t.Errorf("request requestedAt = %+v (%v)", rq.Requests, err)
	}
}

// Live v3.6.0: without a status SuggestArr lists only suggestions awaiting
// approval, so a rejected one vanishes from an unfiltered listing. The tool
// promises "omit for all", so the client asks for all explicitly.
func TestSuggestarrListSuggestionsAsksForAllWhenNoStatusIsGiven(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/v1/suggestions": `{"data":[],"meta":{"page":1,"per_page":25,"total":0,"pages":1}}`,
	})

	if _, err := SuggestarrListSuggestions(context.Background(), c, SuggestarrSuggestionQuery{}); err != nil {
		t.Fatalf("SuggestarrListSuggestions: %v", err)
	}
	if got := f.lastQuery.Get("status"); got != "all" {
		t.Errorf("status = %q, want all", got)
	}
	before := len(f.paths)
	if _, err := SuggestarrListSuggestions(context.Background(), c, SuggestarrSuggestionQuery{Search: strings.Repeat("x", 101)}); err == nil ||
		!strings.Contains(err.Error(), "100") {
		t.Errorf("error = %v, want the search length limit", err)
	}
	if len(f.paths) != before {
		t.Errorf("an over-long search reached the service")
	}
}

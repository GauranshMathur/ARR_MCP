package arr

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// lastRequest is the final non-login request the fake saw.
func lastRequest(f *suggestarrFake) string { return f.paths[len(f.paths)-1] }

func TestSuggestarrBlacklistListsAndRestores(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/jobs/suggestions/blacklist": `{"status":"success","items":[
			{"tmdb_id":"603","media_type":"movie","created_by":3,"created_at":"Mon, 01 Dec 2026 10:00:00 GMT"}]}`,
		"DELETE /api/jobs/suggestions/blacklist/tv/1399": `{"status":"success","removed":true}`,
	})
	got, err := SuggestarrListBlacklist(context.Background(), c)
	if err != nil {
		t.Fatalf("SuggestarrListBlacklist: %v", err)
	}
	if got.Count != 1 || got.Items[0].TMDBID != "603" || got.Items[0].CreatedBy != "3" ||
		got.Items[0].CreatedAt != "2026-12-01T10:00:00Z" {
		t.Errorf("blacklist = %+v", got)
	}
	rm, err := SuggestarrRemoveBlacklistEntry(context.Background(), c, "tv", 1399)
	if err != nil || !rm.Removed || rm.TMDBID != "1399" || rm.MediaType != "tv" {
		t.Errorf("remove = %+v, %v", rm, err)
	}
	if lastRequest(f) != "DELETE /api/jobs/suggestions/blacklist/tv/1399" {
		t.Errorf("request = %s", lastRequest(f))
	}
}

func TestSuggestarrBlacklistEmptyListIsNotNil(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{"GET /api/jobs/suggestions/blacklist": `{"status":"success","items":null}`})
	got, err := SuggestarrListBlacklist(context.Background(), c)
	if err != nil || got.Items == nil || got.Count != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestSuggestarrRemoveBlacklistRefusesBadInput(t *testing.T) {
	c, f := suggestarrWith(t, nil)
	for _, tc := range []struct {
		mt string
		id int
	}{{"anime", 5}, {"movie", 0}, {"tv", -2}} {
		if _, err := SuggestarrRemoveBlacklistEntry(context.Background(), c, tc.mt, tc.id); err == nil {
			t.Errorf("%v accepted", tc)
		}
	}
	if len(f.paths) != 0 {
		t.Errorf("bad input reached the service: %v", f.paths)
	}
}

func TestSuggestarrFeedbackRoutesAndBodies(t *testing.T) {
	fb := `{"status":"success","feedback":{"feedback":"seen_liked","reason_type":"genre","reason_text":null,"media_user_id":"u1","tmdb_id":"603","media_type":"movie"}}`
	c, f := suggestarrWith(t, map[string]string{
		"PUT /api/automation/requests/workflow/9/feedback":         fb,
		"PUT /api/automation/requests/media/movie/603/feedback":    fb,
		"DELETE /api/automation/requests/workflow/9/feedback":      `{"status":"success","removed":true}`,
		"DELETE /api/automation/requests/media/movie/603/feedback": `{"status":"success","removed":false}`,
	})
	ctx := context.Background()

	got, err := SuggestarrSetFeedback(ctx, c, SuggestarrFeedbackTarget{SuggestionID: 9}, "seen_liked", "genre", "")
	if err != nil {
		t.Fatalf("set by id: %v", err)
	}
	if lastRequest(f) != "PUT /api/automation/requests/workflow/9/feedback" || f.lastBody != `{"feedback":"seen_liked","reason_type":"genre"}` {
		t.Errorf("request = %s body %s", lastRequest(f), f.lastBody)
	}
	if got.Feedback != "seen_liked" || got.ReasonType != "genre" || got.MediaUserID != "u1" || got.TMDBID != "603" || got.MediaType != "movie" {
		t.Errorf("feedback = %+v", got)
	}

	if _, err := SuggestarrSetFeedback(ctx, c, SuggestarrFeedbackTarget{MediaType: "movie", TMDBID: 603, MediaUserID: "u1"}, "interested", "", "nice"); err != nil {
		t.Fatalf("set by media: %v", err)
	}
	if lastRequest(f) != "PUT /api/automation/requests/media/movie/603/feedback" ||
		f.lastBody != `{"feedback":"interested","reason_text":"nice","media_user_id":"u1"}` {
		t.Errorf("request = %s body %s", lastRequest(f), f.lastBody)
	}

	cl, err := SuggestarrClearFeedback(ctx, c, SuggestarrFeedbackTarget{SuggestionID: 9})
	if err != nil || !cl.Removed || lastRequest(f) != "DELETE /api/automation/requests/workflow/9/feedback" || f.lastBody != "" {
		t.Errorf("clear by id = %+v %v %s body %q", cl, err, lastRequest(f), f.lastBody)
	}
	cl, err = SuggestarrClearFeedback(ctx, c, SuggestarrFeedbackTarget{MediaType: "movie", TMDBID: 603, MediaUserID: "u1"})
	if err != nil || cl.Removed || f.lastBody != `{"media_user_id":"u1"}` {
		t.Errorf("clear by media = %+v %v body %q", cl, err, f.lastBody)
	}
	if _, err := SuggestarrClearFeedback(ctx, c, SuggestarrFeedbackTarget{MediaType: "movie", TMDBID: 603}); err != nil || f.lastBody != "" {
		t.Errorf("clear without user = %v body %q", err, f.lastBody)
	}
}

func TestSuggestarrFeedbackRefusesBadInput(t *testing.T) {
	c, f := suggestarrWith(t, nil)
	ctx := context.Background()
	for name, tc := range map[string]struct {
		target SuggestarrFeedbackTarget
		fb     string
		reason string
		text   string
	}{
		"no target":          {SuggestarrFeedbackTarget{}, "interested", "", ""},
		"both targets":       {SuggestarrFeedbackTarget{SuggestionID: 1, MediaType: "movie", TMDBID: 2}, "interested", "", ""},
		"user with id":       {SuggestarrFeedbackTarget{SuggestionID: 1, MediaUserID: "u"}, "interested", "", ""},
		"half a media pair":  {SuggestarrFeedbackTarget{MediaType: "movie"}, "interested", "", ""},
		"bad media type":     {SuggestarrFeedbackTarget{MediaType: "show", TMDBID: 2}, "interested", "", ""},
		"negative id":        {SuggestarrFeedbackTarget{SuggestionID: -1}, "interested", "", ""},
		"bad feedback":       {SuggestarrFeedbackTarget{SuggestionID: 1}, "love_it", "", ""},
		"bad reason":         {SuggestarrFeedbackTarget{SuggestionID: 1}, "interested", "mood", ""},
		"reason text length": {SuggestarrFeedbackTarget{SuggestionID: 1}, "interested", "", strings.Repeat("x", 501)},
	} {
		if _, err := SuggestarrSetFeedback(ctx, c, tc.target, tc.fb, tc.reason, tc.text); err == nil {
			t.Errorf("set %s: accepted", name)
		}
	}
	if _, err := SuggestarrClearFeedback(ctx, c, SuggestarrFeedbackTarget{}); err == nil {
		t.Error("clear with no target accepted")
	}
	if len(f.paths) != 0 {
		t.Errorf("bad input reached the service: %v", f.paths)
	}
}

func TestSuggestarrRequestExpiryAlwaysSendsDryRun(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/automation/requests/expiry/run": `{"status":"success","result":{"status":"ok","dry_run":true,"candidates":3,"simulated":3,"declined":0,"skipped":0,"errors":0}}`,
	})
	ctx := context.Background()

	got, err := SuggestarrRunRequestExpiry(ctx, c, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if f.lastBody != `{"dry_run":true}` {
		t.Errorf("a caller who said nothing sent %s, want dry_run true", f.lastBody)
	}
	if got.Status != "ok" || !got.DryRun || got.Candidates != 3 || got.Simulated != 3 {
		t.Errorf("result = %+v", got)
	}

	yes, no := true, false
	if _, err := SuggestarrRunRequestExpiry(ctx, c, &yes); err != nil || f.lastBody != `{"dry_run":true}` {
		t.Errorf("explicit true: %v body %s", err, f.lastBody)
	}
	if _, err := SuggestarrRunRequestExpiry(ctx, c, &no); err != nil || f.lastBody != `{"dry_run":false}` {
		t.Errorf("explicit false: %v body %s", err, f.lastBody)
	}
}

func TestSuggestarrRunsReportBusinessStatuses(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{
		"POST /api/automation/requests/expiry/run":       `{"status":"success","result":{"status":"disabled","dry_run":true,"candidates":0,"simulated":0,"declined":0,"skipped":0,"errors":0}}`,
		"POST /api/automation/requests/replacements/run": `{"status":"success","result":{"status":"not_configured","errors":1}}`,
		"POST /api/automation/season-followup/run":       `{"status":"success","result":{"status":"ok","shows":4,"requested":1,"skipped":3,"errors":0,"truncated":true}}`,
	})
	ctx := context.Background()

	exp, err := SuggestarrRunRequestExpiry(ctx, c, nil)
	if err != nil || exp.Status != "disabled" || !strings.Contains(exp.Note, "off") {
		t.Errorf("disabled expiry = %+v, %v; want the status and a note", exp, err)
	}
	if _, err := SuggestarrRunReplacementCheck(ctx, c); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Errorf("not_configured replacement = %v, want an error", err)
	}
	fu, err := SuggestarrRunSeasonFollowup(ctx, c)
	if err != nil || fu.Shows != 4 || fu.Requested != 1 || !fu.Truncated {
		t.Errorf("follow-up = %+v, %v", fu, err)
	}
}

func TestSuggestarrExpiryAndReplacementLogs(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/automation/requests/expiry/log": `{"status":"success","log":[{"id":5,"delivery_id":8,"seer_request_id":77,
			"tmdb_id":"603","media_type":"movie","action":"simulated","reason":"Would decline: pending for more than 30 days","dry_run":1,"created_at":"2026-12-01 10:00:00"}]}`,
		"GET /api/automation/requests/replacements/log": `{"status":"success","log":[{"delivery_id":8,"seer_request_id":77,"tmdb_id":"603",
			"media_type":"movie","remote_status":3,"status":"queued","reason":"x","replacement_delivery_id":null,"checked_at":"2026-12-01 10:00:00"}]}`,
	})
	ctx := context.Background()

	ex, err := SuggestarrRequestExpiryLog(ctx, c, 0)
	if err != nil {
		t.Fatalf("expiry log: %v", err)
	}
	if lastRequest(f) != "GET /api/automation/requests/expiry/log" || f.lastQuery.Encode() != "" {
		t.Errorf("request = %s query %s", lastRequest(f), f.lastQuery.Encode())
	}
	e := ex.Entries[0]
	if ex.Count != 1 || e.ID != 5 || e.SeerrRequestID != 77 || !e.DryRun || e.TMDBID != "603" || e.Action != "simulated" {
		t.Errorf("expiry = %+v", ex)
	}

	rp, err := SuggestarrReplacementLog(ctx, c, 25)
	if err != nil || f.lastQuery.Get("limit") != "25" {
		t.Fatalf("replacement log: %v query %s", err, f.lastQuery.Encode())
	}
	r := rp.Entries[0]
	if rp.Count != 1 || r.Status != "queued" || r.RemoteStatus != 3 || r.ReplacementDeliveryID != nil || r.CheckedAt != "2026-12-01 10:00:00" {
		t.Errorf("replacement = %+v", rp)
	}

	for _, n := range []int{-1, 501} {
		before := len(f.paths)
		if _, err := SuggestarrRequestExpiryLog(ctx, c, n); err == nil {
			t.Errorf("limit %d accepted", n)
		}
		if len(f.paths) != before {
			t.Errorf("limit %d reached the service", n)
		}
	}
}

func TestSuggestarrCleanupSettings(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/cleanup/settings":  `{"status":"success","settings":{"enabled":false,"dry_run":true,"grace_days":7,"last_run_at":null,"last_run_status":"blocked_large_run","last_run_summary":"Blocked: ..."}}`,
		"POST /api/cleanup/settings": `{"status":"success","settings":{"enabled":true,"dry_run":true,"grace_days":30,"last_run_at":"2026-12-01T10:00:00","last_run_status":null,"last_run_summary":null}}`,
	})
	ctx := context.Background()

	got, err := SuggestarrGetCleanupSettings(ctx, c)
	if err != nil || got.Enabled || !got.DryRun || got.GraceDays != 7 || got.LastRunStatus != "blocked_large_run" || got.LastRunAt != "" {
		t.Errorf("settings = %+v, %v", got, err)
	}

	on, days := true, 30
	got, err = SuggestarrUpdateCleanupSettings(ctx, c, SuggestarrCleanupUpdate{Enabled: &on, GraceDays: &days})
	if err != nil || !got.Enabled || got.GraceDays != 30 {
		t.Errorf("updated = %+v, %v", got, err)
	}
	if f.lastBody != `{"enabled":true,"grace_days":30}` {
		t.Errorf("body = %s, want only the fields given", f.lastBody)
	}

	off := false
	if _, err := SuggestarrUpdateCleanupSettings(ctx, c, SuggestarrCleanupUpdate{DryRun: &off}); err != nil || f.lastBody != `{"dry_run":false}` {
		t.Errorf("dry_run false: %v body %s", err, f.lastBody)
	}
}

func TestSuggestarrCleanupUpdateRefusesBadInput(t *testing.T) {
	c, f := suggestarrWith(t, nil)
	zero, big := 0, 366
	for name, in := range map[string]SuggestarrCleanupUpdate{
		"empty":     {},
		"zero days": {GraceDays: &zero},
		"big days":  {GraceDays: &big},
	} {
		if _, err := SuggestarrUpdateCleanupSettings(context.Background(), c, in); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if len(f.paths) != 0 {
		t.Errorf("bad input reached the service: %v", f.paths)
	}
}

func TestSuggestarrRunCleanupAlwaysSendsDryRun(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/cleanup/run": `{"status":"success","result":{"status":"ok","summary":"1 would be deleted","dry_run":true,"deleted":1,"kept":2,"missing":0,"errors":0}}`,
	})
	ctx := context.Background()

	got, err := SuggestarrRunCleanup(ctx, c, nil, false)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if f.lastBody != `{"confirm_large":false,"dry_run":true}` {
		t.Errorf("a caller who said nothing sent %s, want dry_run true", f.lastBody)
	}
	if got.Status != "ok" || !got.DryRun || got.Deleted != 1 || got.Kept != 2 || got.Summary == "" {
		t.Errorf("result = %+v", got)
	}

	no := false
	if _, err := SuggestarrRunCleanup(ctx, c, &no, true); err != nil || f.lastBody != `{"confirm_large":true,"dry_run":false}` {
		t.Errorf("real run: %v body %s", err, f.lastBody)
	}
	if _, err := SuggestarrRunCleanup(ctx, c, &no, false); err != nil || f.lastBody != `{"confirm_large":false,"dry_run":false}` {
		t.Errorf("real run: %v body %s", err, f.lastBody)
	}
}

func TestSuggestarrRunCleanupBusinessStatuses(t *testing.T) {
	f := fakeSuggestarr(t)
	c := suggestarrClient(f)
	ctx := context.Background()
	no := false

	f.responses = map[string]string{"POST /api/cleanup/run": `{"status":"success","result":{"status":"blocked_large_run","message":"Blocked","would_delete":25,"candidates":40}}`}
	got, err := SuggestarrRunCleanup(ctx, c, &no, false)
	if err != nil || got.Status != "blocked_large_run" || got.WouldDelete != 25 || got.Candidates != 40 || !strings.Contains(got.Note, "confirmLarge") {
		t.Errorf("blocked = %+v, %v", got, err)
	}
	if got.DryRun {
		t.Error("a blocked real run reported as a dry run")
	}

	f.responses = map[string]string{"POST /api/cleanup/run": `{"status":"success","result":{"status":"unsupported","message":"Cleanup needs Plex, Jellyfin or Emby"}}`}
	if _, err := SuggestarrRunCleanup(ctx, c, &no, false); err == nil || !strings.Contains(err.Error(), "Cleanup needs Plex") {
		t.Errorf("unsupported = %v, want SuggestArr's message", err)
	}
}

func TestSuggestarrRunCleanupRefusesConfirmLargeOnADryRun(t *testing.T) {
	c, f := suggestarrWith(t, nil)
	yes := true
	for _, dry := range []*bool{nil, &yes} {
		if _, err := SuggestarrRunCleanup(context.Background(), c, dry, true); err == nil || !strings.Contains(err.Error(), "dryRun") {
			t.Errorf("dry %v: error = %v", dry, err)
		}
	}
	if len(f.paths) != 0 {
		t.Errorf("bad input reached the service: %v", f.paths)
	}
}

func TestSuggestarrCleanupLog(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"GET /api/cleanup/log": `{"status":"success","log":[{"id":1,"ran_at":"2026-12-01 10:00:00","tmdb_id":"603","media_type":"movie",
			"title":"The Matrix","action":"would_delete","was_dry_run":true,"user_rating":null,"reason":null}]}`,
	})
	got, err := SuggestarrCleanupLog(context.Background(), c, 10)
	if err != nil || f.lastQuery.Get("limit") != "10" {
		t.Fatalf("log: %v query %s", err, f.lastQuery.Encode())
	}
	e := got.Entries[0]
	if got.Count != 1 || e.Title != "The Matrix" || e.Action != "would_delete" || !e.WasDryRun || e.TMDBID != "603" {
		t.Errorf("log = %+v", got)
	}
	if _, err := SuggestarrCleanupLog(context.Background(), c, 501); err == nil {
		t.Error("limit 501 accepted")
	}
}

func TestSuggestarrApproveWithProfileBody(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/automation/requests/workflow/approve": `{"status":"success","updated":2,"ignored_overrides":1}`,
	})
	zero, four, one := 0, 4, 1
	got, err := SuggestarrApproveWithProfile(context.Background(), c, []int{5, 6}, SuggestarrProfiles{
		Movie: &SuggestarrApprovalProfile{ServerID: &zero, ProfileID: &four, RootFolder: "/movies"},
		TV:    &SuggestarrApprovalProfile{ProfileID: &one, RootFolder: "/tv", Tags: []int{2}},
	})
	if err != nil || got.Updated != 2 || got.IgnoredOverrides != 1 {
		t.Fatalf("approve = %+v, %v", got, err)
	}
	want := `{"ids":[5,6],"profile":{"movie":{"serverId":0,"profileId":4,"rootFolder":"/movies"},"tv":{"profileId":1,"rootFolder":"/tv","tags":[2]}}}`
	if f.lastBody != want {
		t.Errorf("body = %s\nwant   %s", f.lastBody, want)
	}
}

func TestSuggestarrApproveWithProfileRefusesBadInput(t *testing.T) {
	c, f := suggestarrWith(t, nil)
	zero, four := 0, 4
	yes := true
	seer := &SuggestarrApprovalProfile{ServerID: &zero, ProfileID: &four, RootFolder: "/m"}
	for name, tc := range map[string]struct {
		ids []int
		p   SuggestarrProfiles
	}{
		"no ids":              {nil, SuggestarrProfiles{Movie: seer}},
		"too many":            {make([]int, 101), SuggestarrProfiles{Movie: seer}},
		"duplicate":           {[]int{1, 1}, SuggestarrProfiles{Movie: seer}},
		"non positive":        {[]int{0}, SuggestarrProfiles{Movie: seer}},
		"no profile":          {[]int{1}, SuggestarrProfiles{}},
		"seer missing folder": {[]int{1}, SuggestarrProfiles{Movie: &SuggestarrApprovalProfile{ServerID: &zero, ProfileID: &four}}},
		"seer with tags":      {[]int{1}, SuggestarrProfiles{Movie: &SuggestarrApprovalProfile{ServerID: &zero, ProfileID: &four, RootFolder: "/m", Tags: []int{1}}}},
		"arr missing profile": {[]int{1}, SuggestarrProfiles{TV: &SuggestarrApprovalProfile{RootFolder: "/t"}}},
		"arr with is4k":       {[]int{1}, SuggestarrProfiles{TV: &SuggestarrApprovalProfile{ProfileID: &four, RootFolder: "/t", Is4K: &yes}}},
		"empty profile":       {[]int{1}, SuggestarrProfiles{TV: &SuggestarrApprovalProfile{}}},
	} {
		if _, err := SuggestarrApproveWithProfile(context.Background(), c, tc.ids, tc.p); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if len(f.paths) != 0 {
		t.Errorf("bad input reached the service: %v", f.paths)
	}
}

func TestSuggestarrAISearchQuery(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/ai-search/query": `{"status":"success","total":2,"results":[
			{"id":603,"title":"The Matrix","overview":"long","release_date":"1999-03-30","vote_average":8.2,"rationale":"similar","source":"ai_suggestion","media_type":"movie","poster_path":"/x.jpg"},
			{"id":1399,"name":"Game","first_air_date":"2011-04-17","vote_average":8.4,"rationale":"r","source":"tmdb_similar","media_type":"tv"}],
			"ai_reasoning":{"movie":{"explanation":"movies"},"tv":{"explanation":"shows"}}}`,
	})
	got, err := SuggestarrAISearch(context.Background(), c, SuggestarrAISearchInput{Query: "  dark sci-fi  ", MediaType: "both", MaxResults: 5})
	if err != nil {
		t.Fatalf("ai search: %v", err)
	}
	if f.lastBody != `{"max_results":5,"media_type":"both","original_language":"auto","query":"dark sci-fi"}` {
		t.Errorf("body = %s", f.lastBody)
	}
	if got.Count != 2 || got.Results[0].TMDBID != "603" || got.Results[0].Year != "1999" || got.Results[0].Rationale != "similar" ||
		got.Results[1].Title != "Game" || got.Results[1].Year != "2011" || got.Results[1].MediaType != "tv" {
		t.Errorf("results = %+v", got.Results)
	}
	if !strings.Contains(got.Explanation, "movies") || !strings.Contains(got.Explanation, "shows") {
		t.Errorf("explanation = %q", got.Explanation)
	}

	if _, err := SuggestarrAISearch(context.Background(), c, SuggestarrAISearchInput{Query: "x"}); err != nil {
		t.Fatalf("defaults: %v", err)
	}
	if f.lastBody != `{"media_type":"movie","original_language":"auto","query":"x"}` {
		t.Errorf("default body = %s", f.lastBody)
	}
}

func TestSuggestarrAISearchRefusesBadInput(t *testing.T) {
	c, f := suggestarrWith(t, nil)
	for name, in := range map[string]SuggestarrAISearchInput{
		"empty":      {Query: "  "},
		"long":       {Query: strings.Repeat("x", 501)},
		"media type": {Query: "x", MediaType: "anime"},
		"language":   {Query: "x", OriginalLanguage: "English"},
		"max":        {Query: "x", MaxResults: 25},
		"negative":   {Query: "x", MaxResults: -1},
	} {
		if _, err := SuggestarrAISearch(context.Background(), c, in); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if len(f.paths) != 0 {
		t.Errorf("bad input reached the service: %v", f.paths)
	}
}

func TestSuggestarrAISearchRequest(t *testing.T) {
	c, f := suggestarrWith(t, map[string]string{
		"POST /api/ai-search/request": `{"status":"success","message":"Request submitted successfully."}`,
	})
	got, err := SuggestarrAISearchRequest(context.Background(), c, 603, "movie", "because", "dark sci-fi")
	if err != nil || got.Message != "Request submitted successfully." || got.TMDBID != "603" {
		t.Errorf("got %+v, %v", got, err)
	}
	if f.lastBody != `{"media_type":"movie","rationale":"because","search_query":"dark sci-fi","tmdb_id":603}` {
		t.Errorf("body = %s", f.lastBody)
	}
	before := len(f.paths)
	if _, err := SuggestarrAISearchRequest(context.Background(), c, 0, "movie", "", ""); err == nil {
		t.Error("tmdb id 0 accepted")
	}
	if _, err := SuggestarrAISearchRequest(context.Background(), c, 5, "both", "", ""); err == nil {
		t.Error("media type both accepted")
	}
	if len(f.paths) != before {
		t.Error("bad input reached the service")
	}
}

func TestSuggestarrAISearchStatusAndHistory(t *testing.T) {
	c, _ := suggestarrWith(t, map[string]string{
		"GET /api/ai-search/status":  `{"available":false,"message":"LLM is not configured."}`,
		"GET /api/ai-search/history": `{"status":"success","history":["a","b"]}`,
	})
	st, err := SuggestarrAISearchStatus(context.Background(), c)
	if err != nil || st.Available || st.Message != "LLM is not configured." {
		t.Errorf("status = %+v, %v", st, err)
	}
	h, err := SuggestarrAISearchHistory(context.Background(), c)
	if err != nil || h.Count != 2 || h.Queries[0] != "a" {
		t.Errorf("history = %+v, %v", h, err)
	}
}

func TestSuggestarrHealthReadsA503Body(t *testing.T) {
	f := fakeSuggestarr(t)
	c := suggestarrClient(f)
	f.responses = map[string]string{"GET /api/health": `{"status":"ok","db":"ok","tmdb":"ok","seer":"error","llm":"not_configured","arr":{"radarr":"ok","sonarr":"error"}}`}
	got, err := SuggestarrHealth(context.Background(), c)
	if err != nil || got.Status != "ok" || got.Seer != "error" || got.Arr["sonarr"] != "error" {
		t.Errorf("health = %+v, %v", got, err)
	}
	if lastRequest(f) != "GET /api/health" {
		t.Errorf("request = %s", lastRequest(f))
	}

	f.responses = map[string]string{"GET /api/health": `{"status":"ok","db":"ok","tmdb":"ok","seer":"ok","llm":"ok"}`}
	if got, _ := SuggestarrHealth(context.Background(), c); got.Arr == nil {
		t.Error("arr must be an empty map, not nil")
	}
}

// SuggestArr answers 503 when its database or TMDb check fails, with the same
// per-dependency body, which is the answer a health tool exists to give.
func TestSuggestarrHealthReturnsTheBodyOf503(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			_, _ = fmt.Fprint(w, `{"access_token":"jwt-1.payload0123456789.signature"}`)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = fmt.Fprint(w, `{"status":"error","db":"ok","tmdb":"error","seer":"ok","llm":"ok"}`)
	}))
	t.Cleanup(srv.Close)
	c := NewClient(srv.URL, SuggestarrSpec, Credentials{Username: "mcp", Password: "hunter2hunter2"})

	got, err := SuggestarrHealth(context.Background(), c)
	if err != nil || got.Status != "error" || got.TMDB != "error" || got.DB != "ok" {
		t.Errorf("health = %+v, %v; want the 503 body, not an error", got, err)
	}
}

package web

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

type testReadModel struct {
	epics             []Epic
	backlogs          []Backlog
	detail            BacklogDetail
	events            []Event
	epicQueries       []EpicQuery
	filterEpics       bool
	backlogQuery      BacklogQuery
	backlogQueries    []BacklogQuery
	eventQuery        EventQuery
	eventQueries      []EventQuery
	backlogNextCursor string
	eventNextCursor   string
	listBacklogsCalls int
}

func (model *testReadModel) ListEpics(_ context.Context, query EpicQuery) (EpicPage, error) {
	model.epicQueries = append(model.epicQueries, query)
	items := append([]Epic(nil), model.epics...)
	if !model.filterEpics || query.Search == "" {
		return EpicPage{Items: items}, nil
	}

	filtered := make([]Epic, 0, len(items))
	needle := strings.ToLower(query.Search)
	for _, epic := range items {
		canonicalID := "EP-" + strconv.FormatInt(epic.ID, 10)
		if strings.EqualFold(canonicalID, query.Search) || strings.Contains(strings.ToLower(epic.Title), needle) || strings.Contains(strings.ToLower(epic.Description), needle) {
			filtered = append(filtered, epic)
		}
	}
	return EpicPage{Items: filtered}, nil
}

func (model *testReadModel) ListBacklogs(_ context.Context, query BacklogQuery) (BacklogPage, error) {
	model.backlogQuery = query
	model.backlogQueries = append(model.backlogQueries, query)
	model.listBacklogsCalls++
	return BacklogPage{Items: append([]Backlog(nil), model.backlogs...), NextCursor: model.backlogNextCursor}, nil
}

func (model *testReadModel) GetBacklog(context.Context, int64) (BacklogDetail, error) {
	return model.detail, nil
}

func (model *testReadModel) ListEvents(_ context.Context, query EventQuery) (EventPage, error) {
	model.eventQuery = query
	model.eventQueries = append(model.eventQueries, query)
	return EventPage{Items: append([]Event(nil), model.events...), NextCursor: model.eventNextCursor}, nil
}

func testProvider() *testReadModel {
	assignee := "worker<&"
	closedAt := "2026-08-23T00:04:00Z"
	backlog := Backlog{
		ID:                      1,
		EpicID:                  2,
		EpicTitle:               "Epic <script>alert(1)</script>",
		Title:                   "Title <script>alert(1)</script>",
		Description:             "Description & <b>unsafe</b>",
		Status:                  "open",
		Availability:            "blocked",
		Assignee:                &assignee,
		DependencyCount:         2,
		UnsatisfiedDependencies: 1,
		Version:                 4,
		CreatedAt:               "2026-08-23T00:00:00Z",
		UpdatedAt:               "2026-08-23T00:03:00Z",
		ClosedAt:                &closedAt,
	}
	event := Event{
		ID:             10,
		BacklogID:      1,
		EpicID:         2,
		BacklogTitle:   backlog.Title,
		Actor:          "actor <img src=x>",
		EventType:      "commented",
		PayloadVersion: 1,
		Payload:        `{"body":"</code><script>alert(2)</script>"}`,
		Comment:        "Comment <script>alert(3)</script>\nsecond line",
		OccurredAt:     "2026-08-23T00:02:00Z",
		Sequence:       3,
	}
	return &testReadModel{
		epics:    []Epic{{ID: 2, Title: "Epic <script>alert(1)</script>"}},
		backlogs: []Backlog{backlog},
		detail: BacklogDetail{
			Backlog:             backlog,
			Dependencies:        []Dependency{{ID: 3, Title: "Dependency", Status: "done", Satisfied: true}},
			ReverseDependencies: []Dependency{{ID: 4, Title: "Reverse", Status: "open", Satisfied: false}},
			Events:              []Event{event},
		},
		events: []Event{event},
	}
}

func testHandler(t *testing.T, model ReadModel) http.Handler {
	t.Helper()
	server, err := NewServer(model, WithAddress("127.0.0.1:0"))
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	return server.Handler()
}

func TestValidateLoopbackAddress(t *testing.T) {
	tests := []struct {
		name    string
		address string
		wantErr bool
	}{
		{name: "ipv4 loopback", address: "127.0.0.1:4783"},
		{name: "ipv6 loopback", address: "[::1]:4783"},
		{name: "localhost", address: "localhost:4783"},
		{name: "ephemeral loopback", address: "127.0.0.1:0"},
		{name: "wildcard ipv4", address: "0.0.0.0:4783", wantErr: true},
		{name: "wildcard ipv6", address: "[::]:4783", wantErr: true},
		{name: "private address", address: "192.168.1.4:4783", wantErr: true},
		{name: "empty host", address: ":4783", wantErr: true},
		{name: "bad port", address: "127.0.0.1:70000", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateLoopbackAddress(test.address)
			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateLoopbackAddress(%q) error = %v, wantErr %v", test.address, err, test.wantErr)
			}
		})
	}
}

func TestServerRoutesAndSecurityHeaders(t *testing.T) {
	model := testProvider()
	handler := testHandler(t, model)
	tests := []struct {
		name string
		path string
	}{
		{name: "index", path: "/"},
		{name: "backlog detail", path: "/backlogs/1"},
		{name: "epics", path: "/epics"},
		{name: "health", path: "/healthz"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d; body=%s", test.path, recorder.Code, http.StatusOK, recorder.Body.String())
			}
			if got := recorder.Header().Get("Content-Security-Policy"); got != contentSecurityPolicy {
				t.Errorf("CSP = %q, want %q", got, contentSecurityPolicy)
			}
			if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
			}
			if got := recorder.Header().Get("Referrer-Policy"); got != "no-referrer" {
				t.Errorf("Referrer-Policy = %q, want no-referrer", got)
			}
		})
	}
}

func TestServerDoesNotExposeAPIRoutes(t *testing.T) {
	handler := testHandler(t, testProvider())
	paths := []string{
		"/api/v1/epics",
		"/api/v1/backlogs",
		"/api/v1/backlogs/1",
		"/api/v1/backlogs/1/dependencies",
		"/api/v1/events",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
			if recorder.Code != http.StatusNotFound {
				t.Fatalf("GET %s status = %d, want %d", path, recorder.Code, http.StatusNotFound)
			}
			if strings.HasPrefix(recorder.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("GET %s still has a JSON response", path)
			}
		})
	}
}

func TestNewServerPanicsOnNilProvider(t *testing.T) {
	assertPanics(t, func() {
		_, _ = NewServer(nil, WithAddress("127.0.0.1:0"))
	})
}

func TestNewServerPanicsOnTypedNilProvider(t *testing.T) {
	var model *testReadModel
	assertPanics(t, func() {
		_, _ = NewServer(model, WithAddress("127.0.0.1:0"))
	})
}

func TestNewServerPanicsOnNilOption(t *testing.T) {
	assertPanics(t, func() {
		_, _ = NewServer(testProvider(), nil)
	})
}

func TestRenderTemplatePanicsOnMissingTemplate(t *testing.T) {
	server, err := NewServer(testProvider(), WithAddress("127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	assertPanics(t, func() {
		server.renderTemplate(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil), http.StatusOK, "missing.html", struct{}{})
	})
}

func TestHandleStaticPanicsOnMissingAsset(t *testing.T) {
	server, err := NewServer(testProvider(), WithAddress("127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	assertPanics(t, func() {
		server.handleStatic(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil), "missing.asset", "application/octet-stream")
	})
}

func TestServerDoesNotPanicOnResponseWriterError(t *testing.T) {
	server, err := NewServer(testProvider(), WithAddress("127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	writer := &errorResponseWriter{header: make(http.Header)}
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("ServeHTTP panicked on writer error: %v", recovered)
		}
	}()
	server.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/healthz", nil))
}

func TestReloadUsesGETLinksWithoutAPIRefresh(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "dashboard", path: "/?view=list&q=needle", want: `href="/?event_view=rich&amp;order=desc&amp;q=needle&amp;view=list"`},
		{name: "epics", path: "/epics?q=needle", want: `href="/epics?q=needle"`},
		{name: "detail", path: "/backlogs/1?event_view=json", want: `href="/backlogs/1?event_view=json"`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			testHandler(t, testProvider()).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, test.path, nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d; body=%s", test.path, recorder.Code, recorder.Body.String())
			}
			body := recorder.Body.String()
			for _, marker := range []string{"data-api-refresh", "data-reload", "data-client-status", "/api/v1/"} {
				if strings.Contains(body, marker) {
					t.Errorf("response still contains %q", marker)
				}
			}
			if !strings.Contains(body, test.want) {
				t.Errorf("response does not contain reload link %q", test.want)
			}
		})
	}
}

func TestServerEscapesUntrustedHTML(t *testing.T) {
	model := testProvider()
	handler := testHandler(t, model)
	for _, requestPath := range []string{"/", "/backlogs/1", "/backlogs/1?event_view=json"} {
		t.Run(requestPath, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, requestPath, nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d", requestPath, recorder.Code)
			}
			body := recorder.Body.String()
			if strings.Contains(body, "<script>alert") || strings.Contains(body, "<img src=x>") {
				t.Fatalf("unescaped HTML found in response: %s", body)
			}
			escapedValues := []string{"&lt;script&gt;"}
			if requestPath != "/" {
				escapedValues = append(escapedValues, "&lt;img src=x&gt;")
			}
			if strings.Contains(requestPath, "event_view=json") {
				escapedValues = append(escapedValues, "&lt;/code&gt;")
			}
			for _, escaped := range escapedValues {
				if !strings.Contains(body, escaped) {
					t.Errorf("response does not contain escaped %q", escaped)
				}
			}
		})
	}
}

func TestLegacyRawQueryDoesNotSelectJSON(t *testing.T) {
	handler := testHandler(t, testProvider())
	for _, query := range []string{"raw=1", "raw=true"} {
		t.Run(query, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/backlogs/1?"+query, nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("GET /backlogs/1?%s status = %d", query, recorder.Code)
			}
			if strings.Contains(recorder.Body.String(), `data-json-code`) {
				t.Fatalf("legacy %s query selected JSON view", query)
			}
		})
	}
}

func TestServerRejectsMutationMethods(t *testing.T) {
	handler := testHandler(t, testProvider())
	paths := []string{"/", "/epics", "/backlogs/1", "/healthz"}
	methods := []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	for _, method := range methods {
		for _, requestPath := range paths {
			t.Run(method+" "+requestPath, func(t *testing.T) {
				recorder := httptest.NewRecorder()
				handler.ServeHTTP(recorder, httptest.NewRequest(method, requestPath, nil))
				if recorder.Code != http.StatusMethodNotAllowed {
					t.Fatalf("%s %s status = %d, want %d", method, requestPath, recorder.Code, http.StatusMethodNotAllowed)
				}
			})
		}
	}
}

func TestServerPassesFiltersToReadModel(t *testing.T) {
	model := testProvider()
	handler := testHandler(t, model)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/?epic=2&status=open&assignee=worker%3C%26&q=needle&view=timeline&backlog=1&actor=worker&event_type=commented&from=2026-08-01&to=2026-08-23&order=asc", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET / status = %d; body=%s", recorder.Code, recorder.Body.String())
	}
	if len(model.backlogQueries) != 0 {
		t.Fatalf("timeline unexpectedly loaded backlog pages: %#v", model.backlogQueries)
	}
	if model.eventQuery.EpicID == nil || *model.eventQuery.EpicID != 2 || model.eventQuery.BacklogID == nil || *model.eventQuery.BacklogID != 1 || model.eventQuery.Order != "asc" || model.eventQuery.Limit != 100 {
		t.Fatalf("event query = %#v", model.eventQuery)
	}
	if !strings.Contains(recorder.Body.String(), `aria-current="page">Timeline`) {
		t.Errorf("timeline view was not selected")
	}
}

func TestIndexFilterFormPreservesViewAndDisclosesTimelineFilters(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		wantView string
		wantOpen bool
	}{
		{name: "kanban collapses timeline filters", path: "/?view=kanban", wantView: "kanban"},
		{name: "timeline opens timeline filters", path: "/?view=timeline", wantView: "timeline", wantOpen: true},
		{name: "active timeline filter opens disclosure", path: "/?view=list&actor=worker", wantView: "list", wantOpen: true},
		{name: "non-default event order opens disclosure", path: "/?view=kanban&order=asc", wantView: "kanban", wantOpen: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := testHandler(t, testProvider())
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, test.path, nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d; body=%s", test.path, recorder.Code, recorder.Body.String())
			}
			body := recorder.Body.String()
			if hiddenView := `<input type="hidden" name="view" value="` + test.wantView + `">`; !strings.Contains(body, hiddenView) {
				t.Errorf("response does not preserve active view with %q", hiddenView)
			}
			if strings.Contains(body, `id="view-filter"`) {
				t.Error("response still contains the duplicated visible view filter")
			}

			detailsStart := strings.Index(body, `<details class="timeline-filters"`)
			if detailsStart < 0 {
				t.Fatal("response does not contain timeline filter disclosure")
			}
			detailsEnd := strings.Index(body[detailsStart:], ">")
			if detailsEnd < 0 {
				t.Fatal("timeline filter disclosure has no opening tag terminator")
			}
			detailsTag := body[detailsStart : detailsStart+detailsEnd+1]
			gotOpen := strings.Contains(detailsTag, " open")
			if gotOpen != test.wantOpen {
				t.Errorf("timeline filter disclosure open = %t, want %t; tag=%q", gotOpen, test.wantOpen, detailsTag)
			}
		})
	}
}

func TestServerStaticAssetsAreEmbeddedAndLocal(t *testing.T) {
	handler := testHandler(t, testProvider())
	for _, asset := range []string{"/static/app.css", "/static/app.js"} {
		t.Run(asset, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, asset, nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d", asset, recorder.Code)
			}
			if strings.Contains(recorder.Body.String(), "https://") || strings.Contains(recorder.Body.String(), "http://") {
				t.Fatalf("external URL found in embedded asset %s", asset)
			}
		})
	}
}

func TestServerReadModelFailureDoesNotLeakError(t *testing.T) {
	model := testProvider()
	model.events = nil
	// Use a provider that fails only the event read to exercise the HTML error state.
	server, err := NewServer(failingReadModel{ReadModel: model}, WithAddress("127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/?view=timeline", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET / status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
	if strings.Contains(recorder.Body.String(), "database secret") {
		t.Fatal("internal provider error leaked into HTML")
	}
}

type failingReadModel struct {
	ReadModel
}

func (failingReadModel) ListEvents(context.Context, EventQuery) (EventPage, error) {
	return EventPage{}, errors.New("database secret: connection failed")
}

func TestServerHeadDoesNotWriteBody(t *testing.T) {
	handler := testHandler(t, testProvider())
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodHead, "/healthz", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("HEAD /healthz status = %d", recorder.Code)
	}
	if body, err := io.ReadAll(recorder.Result().Body); err != nil {
		t.Fatal(err)
	} else if len(body) != 0 {
		t.Fatalf("HEAD response body length = %d, want 0", len(body))
	}
}

func TestEventPresentationClassifiesSchemasAndPrettyPrintsJSON(t *testing.T) {
	events := []Event{
		{
			ID: 1, EventType: "status_changed", PayloadVersion: 1,
			Payload: `{"from":"open","to":"in_progress","reason":"start"}`,
		},
		{ID: 2, EventType: "future_event", PayloadVersion: 99, Payload: `{"future":true}`},
		{ID: 3, EventType: "status_changed", PayloadVersion: 1, Payload: `{"from":"open","to":"done"}`},
		{ID: 4, EventType: "commented", PayloadVersion: 1, Payload: "not-json"},
		{ID: 5, EventType: "status_changed", PayloadVersion: 2, Payload: `{"from":"open","to":"in_progress","start_head":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`},
		{ID: 6, EventType: "completion_evidence_recorded", PayloadVersion: 1, Payload: `{"kind":"commit","commit":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","supersedes_sequences":[4]}`},
	}
	views := makeEventViews(events)
	if got := views[0].PresentationState; got != "known" {
		t.Fatalf("known event state = %q", got)
	}
	if got := views[0].Summary; got != "Open → In Progress" {
		t.Fatalf("status summary = %q", got)
	}
	if strings.Contains(views[0].Summary, "from") || !strings.Contains(views[0].RawJSON, "\n  \"from\": \"open\"") {
		t.Fatalf("status presentation/raw JSON = %#v", views[0])
	}
	if len(views[0].Fields) != 2 || views[0].Fields[1].Label != "Reason" || !views[0].Fields[1].Multiline {
		t.Fatalf("status fields = %#v", views[0].Fields)
	}
	if views[1].PresentationState != "unknown" || views[1].Summary == views[1].RawJSON || len(views[1].Fields) != 0 {
		t.Fatalf("unknown presentation = %#v", views[1])
	}
	if views[2].PresentationState != "invalid" || views[2].Summary == views[2].RawJSON || len(views[2].Fields) != 0 {
		t.Fatalf("invalid presentation = %#v", views[2])
	}
	if views[3].RawJSON != "not-json" || views[3].PresentationState != "invalid" {
		t.Fatalf("invalid JSON presentation = %#v", views[3])
	}
	if views[4].PresentationState != "known" || views[4].Summary != "Open → In Progress" || len(views[4].Fields) != 2 || views[4].Fields[1].Label != "Start HEAD" {
		t.Fatalf("status v2 presentation = %#v", views[4])
	}
	if views[5].PresentationState != "known" || views[5].Summary != "Completion commit recorded" || len(views[5].Fields) != 2 || views[5].Fields[0].Label != "Commit" || views[5].Fields[1].Label != "Supersedes" {
		t.Fatalf("completion evidence presentation = %#v", views[5])
	}
}

func TestDashboardLoadsOnlySelectedViewAndPreservesCursors(t *testing.T) {
	model := testProvider()
	model.backlogNextCursor = "next-backlog"
	model.eventNextCursor = "next-event"
	server, err := NewServer(model, WithAddress("127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	filters := parseIndexFilters(url.Values{
		"view":                      {"kanban"},
		"epic":                      {"2"},
		"assignee":                  {"worker"},
		"q":                         {"needle"},
		"kanban_open_cursor":        {"open-cursor"},
		"kanban_in_progress_cursor": {"progress-cursor"},
	})
	view, err := server.loadIndex(t.Context(), filters)
	if err != nil {
		t.Fatal(err)
	}
	if len(model.backlogQueries) != 4 || len(model.eventQueries) != 0 || len(view.Columns) != 4 {
		t.Fatalf("kanban loads = backlog %#v events %#v view %#v", model.backlogQueries, model.eventQueries, view)
	}
	if model.backlogQueries[0].Limit != kanbanPageLimit || model.backlogQueries[0].Cursor != "open-cursor" || model.backlogQueries[0].Status != "open" {
		t.Fatalf("first kanban query = %#v", model.backlogQueries[0])
	}
	if !view.Columns[0].Page.HasCursor || !view.Columns[0].Page.HasNext || !strings.Contains(view.Columns[0].Page.NextURL, "kanban_in_progress_cursor=progress-cursor") || !strings.Contains(view.Columns[0].Page.NextURL, "epic=2") {
		t.Fatalf("kanban page URL = %#v", view.Columns[0].Page)
	}

	model = testProvider()
	model.backlogNextCursor = "list-next"
	server.provider = model
	filters = parseIndexFilters(url.Values{"view": {"list"}, "list_cursor": {"list-cursor"}})
	view, err = server.loadIndex(t.Context(), filters)
	if err != nil {
		t.Fatal(err)
	}
	if len(model.backlogQueries) != 1 || len(model.eventQueries) != 0 || model.backlogQueries[0].Limit != listPageLimit || model.backlogQueries[0].Cursor != "list-cursor" || len(view.Columns) != 0 {
		t.Fatalf("list loads = backlog %#v events %#v view %#v", model.backlogQueries, model.eventQueries, view)
	}
	if !view.ListPage.HasCursor || !view.ListPage.HasNext || !strings.Contains(view.ListPage.NextURL, "list_cursor=list-next") {
		t.Fatalf("list page = %#v", view.ListPage)
	}

	model = testProvider()
	model.eventNextCursor = "timeline-next"
	server.provider = model
	filters = parseIndexFilters(url.Values{"view": {"timeline"}, "timeline_cursor": {"timeline-cursor"}})
	view, err = server.loadIndex(t.Context(), filters)
	if err != nil {
		t.Fatal(err)
	}
	if len(model.backlogQueries) != 0 || len(model.eventQueries) != 1 || model.eventQueries[0].Limit != timelinePageLimit || model.eventQueries[0].Cursor != "timeline-cursor" || len(view.Backlogs) != 0 {
		t.Fatalf("timeline loads = backlog %#v events %#v view %#v", model.backlogQueries, model.eventQueries, view)
	}
	if !view.TimelinePage.HasCursor || !view.TimelinePage.HasNext || !strings.Contains(view.TimelinePage.NextURL, "timeline_cursor=timeline-next") {
		t.Fatalf("timeline page = %#v", view.TimelinePage)
	}
}

func TestEpicsPageRouteBuildsCardsAndSupportsHead(t *testing.T) {
	model := testProvider()
	model.epics = []Epic{{ID: 2, Title: "Epic", Description: "Short description", UpdatedAt: "2026-08-23T00:03:04+02:00"}}
	model.backlogs = make([]Backlog, 13)
	for index := range model.backlogs {
		status := "done"
		if index == 0 {
			status = "open"
		}
		model.backlogs[index] = Backlog{ID: int64(index + 1), EpicID: 2, Title: "Backlog", Status: status}
	}
	server, err := NewServer(model, WithAddress("127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := server.templates.New("epics.html").Parse(`{{.PageTitle}}|{{range .Cards}}{{.Anchor}}|{{len .Backlogs}}|{{.HasMoreBacklogs}}|{{.AllBacklogsURL}}|{{.UpdatedAt.FallbackUTC}}{{end}}`); err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/epics?q=needle", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /epics status = %d; body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "epic-2|12|true|/?view=list&amp;epic=2|2026-08-22 22:03:04 UTC") {
		t.Fatalf("epics body = %s", body)
	}
	if len(model.backlogQueries) != 1 || model.backlogQueries[0].Limit != epicChildFetchLimit || model.backlogQueries[0].EpicID == nil || *model.backlogQueries[0].EpicID != 2 {
		t.Fatalf("epic child query = %#v", model.backlogQueries)
	}

	recorder = httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodHead, "/epics", nil))
	if recorder.Code != http.StatusOK || recorder.Body.Len() != 0 {
		t.Fatalf("HEAD /epics status=%d body=%q", recorder.Code, recorder.Body.String())
	}
}

func TestEpicsPageSearchMatchesCanonicalIDWithoutBroadening(t *testing.T) {
	model := testProvider()
	model.filterEpics = true
	model.epics = []Epic{
		{ID: 9, Title: "Target epic", Description: "Target short description"},
		{ID: 90, Title: "Unrelated epic", Description: "Different short description"},
	}
	server, err := NewServer(model, WithAddress("127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := server.templates.New("epics.html").Parse(`{{range .Cards}}{{.DisplayID}}|{{.Title}}{{end}}`); err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/epics?q=EP-9", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /epics?q=EP-9 status = %d; body=%s", recorder.Code, recorder.Body.String())
	}
	if got, want := recorder.Body.String(), "EP-9|Target epic"; got != want {
		t.Fatalf("GET /epics?q=EP-9 body = %q, want %q", got, want)
	}
	if len(model.epicQueries) != 1 || model.epicQueries[0].Search != "EP-9" {
		t.Fatalf("epic queries = %#v", model.epicQueries)
	}
	if len(model.backlogQueries) != 1 || model.backlogQueries[0].EpicID == nil || *model.backlogQueries[0].EpicID != 9 {
		t.Fatalf("child backlog queries = %#v", model.backlogQueries)
	}
}

func TestPureViewProjectionsPreserveOrderingAndPagination(t *testing.T) {
	query := EpicQuery{PageQuery: PageQuery{Limit: 1}, Search: ""}
	page := EpicPage{Items: []Epic{{ID: 2, Title: "Second"}, {ID: 1, Title: "First"}}, NextCursor: "epic-next"}
	children := map[int64]BacklogPage{
		2: {Items: []Backlog{
			{ID: 4, Status: "done", Title: "Done"},
			{ID: 3, Status: "open", Title: "Open"},
		}, NextCursor: "child-next"},
	}
	view := makeEpicsView(query, page, children)
	if len(view.Cards) != 2 || view.Cards[0].ID != 2 || view.Cards[1].ID != 1 {
		t.Fatalf("epic projection = %#v", view.Cards)
	}
	if got := view.Cards[0].Backlogs[0].DisplayID; got != "BL-3" {
		t.Fatalf("child ordering = %q, want BL-3", got)
	}
	if !view.Cards[0].HasMoreBacklogs || view.Cards[0].AllBacklogsURL != "/?view=list&epic=2" {
		t.Fatalf("child pagination = %#v", view.Cards[0])
	}
	if !view.Page.HasNext || view.Page.NextURL != "/epics?cursor=epic-next" {
		t.Fatalf("epic pagination = %#v", view.Page)
	}
}

func TestMakeIndexViewUsesOnlySuppliedProjectionData(t *testing.T) {
	filters := parseIndexFilters(url.Values{"view": {"timeline"}, "event_view": {"json"}, "order": {"asc"}})
	data := indexData{
		Epics: EpicPage{Items: []Epic{{ID: 2, Title: "Epic"}}},
		Timeline: EventPage{Items: []Event{{
			ID: 1, BacklogID: 3, BacklogTitle: "Backlog", EventType: "future", PayloadVersion: 7,
			Payload: `{}`, OccurredAt: "2026-08-23T00:00:00Z",
		}}},
	}
	view := makeIndexView(filters, data)
	if len(view.Epics) != 1 || view.Epics[0].Value != "2" {
		t.Fatalf("epic options = %#v", view.Epics)
	}
	if len(view.Events) != 1 || view.EventView != "json" || view.EventGroups[0].Events[0].PresentationState != "unknown" {
		t.Fatalf("timeline projection = %#v", view)
	}
}

func assertPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("function did not panic")
		}
	}()
	fn()
}

type errorResponseWriter struct {
	header http.Header
}

func (writer *errorResponseWriter) Header() http.Header {
	return writer.header
}

func (writer *errorResponseWriter) WriteHeader(int) {}

func (*errorResponseWriter) Write([]byte) (int, error) {
	return 0, errors.New("response writer failed")
}

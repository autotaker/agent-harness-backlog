package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testReadModel struct {
	epics             []Epic
	backlogs          []Backlog
	detail            BacklogDetail
	dependencies      DependencyPage
	events            []Event
	backlogQuery      BacklogQuery
	eventQuery        EventQuery
	listBacklogsCalls int
}

func (model *testReadModel) ListEpics(context.Context, EpicQuery) (EpicPage, error) {
	return EpicPage{Items: append([]Epic(nil), model.epics...)}, nil
}

func (model *testReadModel) ListBacklogs(_ context.Context, query BacklogQuery) (BacklogPage, error) {
	model.backlogQuery = query
	model.listBacklogsCalls++
	return BacklogPage{Items: append([]Backlog(nil), model.backlogs...)}, nil
}

func (model *testReadModel) GetBacklog(context.Context, int64) (BacklogDetail, error) {
	return model.detail, nil
}

func (model *testReadModel) ListDependencies(context.Context, int64, PageQuery) (DependencyPage, error) {
	return model.dependencies, nil
}

func (model *testReadModel) ListEvents(_ context.Context, query EventQuery) (EventPage, error) {
	model.eventQuery = query
	return EventPage{Items: append([]Event(nil), model.events...)}, nil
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
		ID:           10,
		BacklogID:    1,
		EpicID:       2,
		BacklogTitle: backlog.Title,
		Actor:        "actor <img src=x>",
		EventType:    "commented",
		Payload:      `{"body":"</code><script>alert(2)</script>"}`,
		Comment:      "Comment <script>alert(3)</script>\nsecond line",
		OccurredAt:   "2026-08-23T00:02:00Z",
		Sequence:     3,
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
		dependencies: DependencyPage{
			Dependencies:        []Dependency{{ID: 3, Title: "Dependency", Status: "done", Satisfied: true}},
			ReverseDependencies: []Dependency{{ID: 4, Title: "Reverse", Status: "open", Satisfied: false}},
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
		{name: "epics", path: "/api/v1/epics"},
		{name: "backlogs", path: "/api/v1/backlogs"},
		{name: "backlog detail api", path: "/api/v1/backlogs/1"},
		{name: "dependencies", path: "/api/v1/backlogs/1/dependencies"},
		{name: "events", path: "/api/v1/events"},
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

func TestServerEscapesUntrustedHTML(t *testing.T) {
	model := testProvider()
	handler := testHandler(t, model)
	for _, requestPath := range []string{"/", "/backlogs/1", "/backlogs/1?raw=1"} {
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
			escapedValues := []string{"&lt;script&gt;", "&lt;img src=x&gt;"}
			if strings.Contains(requestPath, "raw=1") {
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

func TestServerRejectsMutationMethods(t *testing.T) {
	handler := testHandler(t, testProvider())
	paths := []string{"/", "/api/v1/backlogs", "/api/v1/backlogs/1", "/api/v1/backlogs/1/dependencies", "/healthz"}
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
	if model.backlogQuery.EpicID == nil || *model.backlogQuery.EpicID != 2 || model.backlogQuery.Status != "open" || model.backlogQuery.Assignee != "worker<&" || model.backlogQuery.Search != "needle" {
		t.Fatalf("backlog query = %#v", model.backlogQuery)
	}
	if model.eventQuery.EpicID == nil || *model.eventQuery.EpicID != 2 || model.eventQuery.BacklogID == nil || *model.eventQuery.BacklogID != 1 || model.eventQuery.Order != "asc" {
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

func TestServerAPISchemaAndInvalidQuery(t *testing.T) {
	handler := testHandler(t, testProvider())
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/backlogs?limit=0", nil))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("invalid limit status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/backlogs", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("backlogs status = %d", recorder.Code)
	}
	var page BacklogPage
	if err := json.NewDecoder(recorder.Body).Decode(&page); err != nil {
		t.Fatalf("decode backlog page: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != 1 {
		t.Fatalf("backlog page = %#v", page)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("JSON Content-Type = %q", got)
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
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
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

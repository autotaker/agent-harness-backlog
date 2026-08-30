package cli

import (
	"context"
	"testing"
	"time"

	"github.com/autotaker/agent-harness-backlog/internal/app"
	"github.com/autotaker/agent-harness-backlog/internal/domain"
	"github.com/autotaker/agent-harness-backlog/internal/store/sqlite"
	"github.com/autotaker/agent-harness-backlog/internal/web"
)

func TestContainsAnySearchesPrimaryDisplayValue(t *testing.T) {
	if !containsAny("Title contains the needle", "needle", "description") {
		t.Fatal("containsAny did not match the title value")
	}
	if !containsAny("title", "needle", "Description contains the needle") {
		t.Fatal("containsAny did not match a secondary value")
	}
	if containsAny("title", "needle", "description") {
		t.Fatal("containsAny matched a value without the search text")
	}
}

func TestReverseDependenciesPropagatesMissingStore(t *testing.T) {
	provider := &webProvider{}
	if _, err := provider.reverseDependencies(context.Background(), 1); err == nil {
		t.Fatal("reverseDependencies succeeded without a store")
	}
}

func TestNewWebProviderPanicsOnNilDependencies(t *testing.T) {
	tests := []struct {
		name    string
		service *app.Service
		store   *sqlite.Store
	}{
		{name: "service", store: &sqlite.Store{}},
		{name: "store", service: &app.Service{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertPanics(t, func() { newWebProvider(test.service, test.store) })
		})
	}
}

func TestPageProjectionsSortAndPaginate(t *testing.T) {
	epics := makeEpicPage([]domain.Epic{{ID: 2, Title: "Second"}, {ID: 1, Title: "First"}}, web.EpicQuery{PageQuery: web.PageQuery{Limit: 1}})
	if len(epics.Items) != 1 || epics.Items[0].ID != 1 || epics.NextCursor != "1" {
		t.Fatalf("epic page = %#v", epics)
	}

	backlogs := makeBacklogPage([]domain.Backlog{
		{ID: 4, EpicID: 2, Status: domain.StatusDone, Title: "Done"},
		{ID: 3, EpicID: 1, Status: domain.StatusOpen, Title: "Open"},
	}, web.BacklogQuery{PageQuery: web.PageQuery{Limit: 1}}, map[int64]int{3: 2, 4: 1})
	if len(backlogs.Items) != 1 || backlogs.Items[0].ID != 3 || backlogs.Items[0].DependencyCount != 2 || backlogs.NextCursor != "1" {
		t.Fatalf("backlog page = %#v", backlogs)
	}

	events := makeEventPage([]domain.Event{
		{ID: 1, OccurredAt: time.Date(2026, 8, 23, 0, 0, 1, 0, time.UTC)},
		{ID: 2, OccurredAt: time.Date(2026, 8, 23, 0, 0, 2, 0, time.UTC)},
	}, web.EventQuery{PageQuery: web.PageQuery{Limit: 1}, Order: "desc"})
	if len(events.Items) != 1 || events.Items[0].ID != 2 || events.NextCursor != "1" {
		t.Fatalf("event page = %#v", events)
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

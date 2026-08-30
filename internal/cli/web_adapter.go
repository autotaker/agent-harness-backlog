package cli

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/autotaker/agent-harness-backlog/internal/app"
	"github.com/autotaker/agent-harness-backlog/internal/domain"
	"github.com/autotaker/agent-harness-backlog/internal/store/sqlite"
	"github.com/autotaker/agent-harness-backlog/internal/web"
)

type webProvider struct {
	service *app.Service
	store   *sqlite.Store
}

func newWebProvider(service *app.Service, store *sqlite.Store) web.ReadModel {
	if service == nil {
		panic("web provider service is nil")
	}
	if store == nil {
		panic("web provider store is nil")
	}
	return &webProvider{service: service, store: store}
}

func (p *webProvider) ListEpics(ctx context.Context, query web.EpicQuery) (web.EpicPage, error) {
	epics, err := p.service.ListEpics(ctx)
	if err != nil {
		return web.EpicPage{}, err
	}
	return makeEpicPage(epics, query), nil
}

func makeEpicPage(epics []domain.Epic, query web.EpicQuery) web.EpicPage {
	searchID, hasSearchID := normalizeEpicSearchID(query.Search)
	items := make([]web.Epic, 0, len(epics))
	for _, epic := range epics {
		if query.Search != "" {
			matchesID := hasSearchID && epic.ID == searchID
			matchesText := containsAny(epic.Title, query.Search, stringValue(epic.ShortDescription))
			if !matchesID && !matchesText {
				continue
			}
		}
		items = append(items, web.Epic{ID: epic.ID, Title: epic.Title, Description: stringValue(epic.ShortDescription), CreatedAt: timeString(epic.CreatedAt), UpdatedAt: timeString(epic.UpdatedAt)})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	page, cursor := paginate(items, query.Cursor, query.Limit)
	return web.EpicPage{Items: page, NextCursor: cursor}
}

func normalizeEpicSearchID(value string) (int64, bool) {
	value = strings.TrimSpace(value)
	const prefix = "EP-"
	if len(value) <= len(prefix) || !strings.EqualFold(value[:len(prefix)], prefix) {
		return 0, false
	}

	value = value[len(prefix):]
	if strings.HasPrefix(value, "+") || strings.HasPrefix(value, "-") {
		return 0, false
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}

func (p *webProvider) ListBacklogs(ctx context.Context, query web.BacklogQuery) (web.BacklogPage, error) {
	filter := sqlite.BacklogFilter{EpicID: query.EpicID}
	if query.Assignee != "" {
		filter.Assignee = &query.Assignee
	}
	if query.Status != "" {
		filter.Statuses = []domain.Status{domain.Status(query.Status)}
	}
	backlogs, err := p.service.ListBacklogs(ctx, filter)
	if err != nil {
		return web.BacklogPage{}, err
	}
	dependencyCounts := make(map[int64]int, len(backlogs))
	for _, backlog := range backlogs {
		if !matchesBacklogSearch(backlog, query.Search) {
			continue
		}
		dependencies, err := p.service.ListDependencies(ctx, backlog.ID)
		if err != nil {
			return web.BacklogPage{}, err
		}
		dependencyCounts[backlog.ID] = len(dependencies)
	}
	return makeBacklogPage(backlogs, query, dependencyCounts), nil
}

func makeBacklogPage(backlogs []domain.Backlog, query web.BacklogQuery, dependencyCounts map[int64]int) web.BacklogPage {
	items := make([]web.Backlog, 0, len(backlogs))
	for _, backlog := range backlogs {
		if !matchesBacklogSearch(backlog, query.Search) {
			continue
		}
		converted := toWebBacklog(backlog)
		if count, ok := dependencyCounts[backlog.ID]; ok {
			converted.DependencyCount = count
		}
		items = append(items, converted)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].EpicID != items[j].EpicID {
			return items[i].EpicID < items[j].EpicID
		}
		rankI := webStatusRank(items[i].Status)
		rankJ := webStatusRank(items[j].Status)
		if rankI != rankJ {
			return rankI < rankJ
		}
		return items[i].ID < items[j].ID
	})
	page, cursor := paginate(items, query.Cursor, query.Limit)
	return web.BacklogPage{Items: page, NextCursor: cursor}
}

func matchesBacklogSearch(backlog domain.Backlog, search string) bool {
	return search == "" || containsAny(backlog.Title, search, backlog.Description, strconv.FormatInt(backlog.ID, 10))
}

func webStatusRank(status string) int {
	switch status {
	case "open":
		return 0
	case "in_progress":
		return 1
	case "done":
		return 2
	case "cancelled":
		return 3
	default:
		return 4
	}
}

func (p *webProvider) GetBacklog(ctx context.Context, id int64) (web.BacklogDetail, error) {
	backlog, err := p.service.GetBacklog(ctx, id)
	if err != nil {
		if errors.Is(err, sqlite.ErrNotFound) {
			return web.BacklogDetail{}, web.ErrNotFound
		}
		return web.BacklogDetail{}, err
	}
	dependencies, err := p.service.ListDependencies(ctx, id)
	if err != nil {
		return web.BacklogDetail{}, err
	}
	events, err := p.service.Events(ctx, sqlite.EventFilter{BacklogID: &id})
	if err != nil {
		return web.BacklogDetail{}, err
	}
	convertedBacklog := toWebBacklog(backlog)
	convertedBacklog.DependencyCount = len(dependencies)
	reverseDependencies, err := p.reverseDependencies(ctx, id)
	if err != nil {
		return web.BacklogDetail{}, err
	}
	result := web.BacklogDetail{Backlog: convertedBacklog, Dependencies: make([]web.Dependency, 0, len(dependencies)), ReverseDependencies: reverseDependencies, Events: make([]web.Event, 0, len(events))}
	for _, dependency := range dependencies {
		result.Dependencies = append(result.Dependencies, web.Dependency{ID: dependency.DependsOnID, Title: dependency.DependsOnTitle, Status: string(dependency.DependsOnStatus), Satisfied: dependency.Satisfied})
	}
	for _, event := range events {
		result.Events = append(result.Events, toWebEvent(event))
	}
	return result, nil
}

func (p *webProvider) reverseDependencies(ctx context.Context, backlogID int64) ([]web.Dependency, error) {
	if p.store == nil || p.store.DB() == nil {
		return nil, errors.New("web provider store is nil")
	}
	rows, err := p.store.DB().QueryContext(ctx, `SELECT d.backlog_id, b.title, b.status FROM backlog_dependencies d JOIN backlogs b ON b.id = d.backlog_id WHERE d.depends_on_id = ? ORDER BY d.backlog_id`, backlogID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]web.Dependency, 0)
	for rows.Next() {
		var id int64
		var title, status string
		if err := rows.Scan(&id, &title, &status); err != nil {
			return nil, err
		}
		result = append(result, web.Dependency{ID: id, Title: title, Status: status, Satisfied: status == string(domain.StatusDone)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (p *webProvider) ListEvents(ctx context.Context, query web.EventQuery) (web.EventPage, error) {
	filter := sqlite.EventFilter{EpicID: query.EpicID, BacklogID: query.BacklogID}
	if query.Actor != "" {
		filter.Actor = &query.Actor
	}
	if query.EventType != "" {
		typ := domain.EventType(query.EventType)
		filter.EventType = &typ
	}
	if query.From != "" {
		filter.Since = &query.From
	}
	if query.To != "" {
		filter.Until = &query.To
	}
	events, err := p.service.Events(ctx, filter)
	if err != nil {
		return web.EventPage{}, err
	}
	return makeEventPage(events, query), nil
}

func makeEventPage(events []domain.Event, query web.EventQuery) web.EventPage {
	items := make([]web.Event, 0, len(events))
	for _, event := range events {
		converted := toWebEvent(event)
		if query.Search != "" && !containsAny(converted.BacklogTitle, query.Search, converted.Actor, converted.EventType, converted.PayloadSummary, converted.Comment) {
			continue
		}
		items = append(items, converted)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].OccurredAt != items[j].OccurredAt {
			if query.Order == "asc" {
				return items[i].OccurredAt < items[j].OccurredAt
			}
			return items[i].OccurredAt > items[j].OccurredAt
		}
		if query.Order == "asc" {
			return items[i].ID < items[j].ID
		}
		return items[i].ID > items[j].ID
	})
	page, cursor := paginate(items, query.Cursor, query.Limit)
	return web.EventPage{Items: page, NextCursor: cursor}
}

func toWebBacklog(backlog domain.Backlog) web.Backlog {
	var availability string
	if backlog.Availability != nil {
		availability = string(*backlog.Availability)
	}
	var closedAt *string
	if backlog.ClosedAt != nil {
		value := timeString(*backlog.ClosedAt)
		closedAt = &value
	}
	return web.Backlog{ID: backlog.ID, EpicID: backlog.EpicID, EpicTitle: backlog.EpicTitle, Title: backlog.Title, Description: backlog.Description, Status: string(backlog.Status), Availability: availability, Assignee: backlog.Assignee, DependencyCount: int(backlog.UnsatisfiedDependencyCount), UnsatisfiedDependencies: int(backlog.UnsatisfiedDependencyCount), Version: backlog.Version, CreatedAt: timeString(backlog.CreatedAt), UpdatedAt: timeString(backlog.UpdatedAt), ClosedAt: closedAt}
}

func toWebEvent(event domain.Event) web.Event {
	converted := web.Event{
		ID:             event.ID,
		BacklogID:      event.BacklogID,
		EpicID:         event.EpicID,
		BacklogTitle:   event.BacklogTitle,
		Actor:          event.Actor,
		EventType:      string(event.EventType),
		PayloadVersion: event.PayloadVersion,
		Payload:        string(event.Payload),
		OccurredAt:     timeString(event.OccurredAt),
		Sequence:       event.Sequence,
	}
	converted.Presentation = web.PresentEvent(converted)
	converted.PayloadSummary = converted.Presentation.Summary
	for _, field := range converted.Presentation.Fields {
		if field.Label == "Comment" {
			converted.Comment = field.Value
			break
		}
	}
	return converted
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func containsAny(values ...string) bool {
	if len(values) < 2 {
		return true
	}
	needle := strings.ToLower(values[1])
	for index, value := range values {
		if index == 1 {
			continue
		}
		if strings.Contains(strings.ToLower(value), needle) {
			return true
		}
	}
	return false
}

func paginate[T any](items []T, cursor string, limit int) ([]T, string) {
	if limit <= 0 {
		limit = 100
	}
	start := 0
	if cursor != "" {
		if value, err := strconv.Atoi(cursor); err == nil && value >= 0 {
			start = value
		}
	}
	if start >= len(items) {
		return []T{}, ""
	}
	end := start + limit
	if end >= len(items) {
		return items[start:], ""
	}
	return items[start:end], strconv.Itoa(end)
}

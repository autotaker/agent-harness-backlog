package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type indexFilters struct {
	EpicID    *int64
	Epic      string
	Assignee  string
	Status    string
	Search    string
	View      string
	BacklogID *int64
	Backlog   string
	Actor     string
	EventType string
	From      string
	To        string
	Order     string
}

type filterView struct {
	Epic      string
	Assignee  string
	Status    string
	Search    string
	Backlog   string
	Actor     string
	EventType string
	From      string
	To        string
	Order     string
}

type optionView struct {
	Value string
	Label string
}

type viewURLs struct {
	Kanban   string
	Timeline string
	List     string
}

type indexView struct {
	ActiveView  string
	Filters     filterView
	ViewURLs    viewURLs
	ReloadURL   string
	HasFilters  bool
	Epics       []optionView
	Assignees   []string
	EventTypes  []string
	Columns     []columnView
	Backlogs    []backlogView
	EventGroups []eventGroupView
	LastUpdated timeView
	Error       string
}

type columnView struct {
	Status string
	Label  string
	Items  []backlogView
}

type backlogView struct {
	ID                int64
	DisplayID         string
	EpicLabel         string
	EpicTitle         string
	Title             string
	Description       string
	Status            string
	StatusLabel       string
	StatusClass       string
	Availability      string
	AvailabilityLabel string
	AvailabilityClass string
	Assignee          string
	Dependencies      string
	Version           int64
	CreatedAt         timeView
	UpdatedAt         timeView
	ClosedAt          timeView
	DetailURL         string
}

type eventGroupView struct {
	Date   string
	Events []eventView
}

type eventView struct {
	ID           int64
	BacklogID    int64
	BacklogLabel string
	BacklogTitle string
	BacklogURL   string
	Actor        string
	EventType    string
	Summary      string
	Comment      string
	RawPayload   string
	OccurredAt   timeView
	Sequence     int64
}

type dependencyView struct {
	ID          int64
	DisplayID   string
	Title       string
	Status      string
	StatusLabel string
	StatusClass string
	Satisfied   bool
	DetailURL   string
}

type detailView struct {
	PageTitle           string
	BackURL             string
	Backlog             backlogView
	Dependencies        []dependencyView
	ReverseDependencies []dependencyView
	Events              []eventView
	Comments            []eventView
	ShowRawPayload      bool
	RawPayloadURL       string
	HideRawPayloadURL   string
	CLICommand          string
}

type timeView struct {
	Display string
	RFC3339 string
	Date    string
}

func (s *Server) handleIndex(writer http.ResponseWriter, request *http.Request) {
	filters := parseIndexFilters(request.URL.Query())
	view, err := s.loadIndex(request.Context(), filters)
	if err != nil {
		view = emptyIndexView(filters)
		view.Error = "The read model is temporarily unavailable. Please try again."
		s.renderTemplate(writer, request, http.StatusServiceUnavailable, "index.html", view)
		return
	}
	s.renderTemplate(writer, request, http.StatusOK, "index.html", view)
}

func (s *Server) loadIndex(ctx context.Context, filters indexFilters) (indexView, error) {
	epicPage, err := s.provider.ListEpics(ctx, EpicQuery{PageQuery: PageQuery{Limit: maxLimit}})
	if err != nil {
		return indexView{}, err
	}
	backlogPage, err := s.provider.ListBacklogs(ctx, BacklogQuery{
		PageQuery: PageQuery{Limit: maxLimit},
		EpicID:    filters.EpicID,
		Assignee:  filters.Assignee,
		Status:    filters.Status,
		Search:    filters.Search,
	})
	if err != nil {
		return indexView{}, err
	}
	eventPage, err := s.provider.ListEvents(ctx, EventQuery{
		PageQuery: PageQuery{Limit: maxLimit},
		EpicID:    filters.EpicID,
		BacklogID: filters.BacklogID,
		Actor:     filters.Actor,
		EventType: filters.EventType,
		From:      filters.From,
		To:        filters.To,
		Search:    filters.Search,
		Order:     filters.Order,
	})
	if err != nil {
		return indexView{}, err
	}

	backlogs := make([]backlogView, 0, len(backlogPage.Items))
	for _, backlog := range backlogPage.Items {
		backlogs = append(backlogs, makeBacklogView(backlog))
	}
	sortBacklogsForList(backlogs)

	columns := makeColumns(backlogs)
	events := makeEventViews(eventPage.Items)
	groups := makeEventGroups(events, filters.Order)

	epicOptions := make([]optionView, 0, len(epicPage.Items))
	for _, epic := range epicPage.Items {
		epicOptions = append(epicOptions, optionView{
			Value: strconv.FormatInt(epic.ID, 10),
			Label: fmt.Sprintf("EP-%d — %s", epic.ID, epic.Title),
		})
	}
	sort.SliceStable(epicOptions, func(i, j int) bool { return epicOptions[i].Value < epicOptions[j].Value })

	assignees := make([]string, 0)
	seenAssignees := make(map[string]struct{})
	for _, backlog := range backlogPage.Items {
		if backlog.Assignee == nil || strings.TrimSpace(*backlog.Assignee) == "" {
			continue
		}
		assignee := *backlog.Assignee
		if _, seen := seenAssignees[assignee]; seen {
			continue
		}
		seenAssignees[assignee] = struct{}{}
		assignees = append(assignees, assignee)
	}
	sort.Strings(assignees)

	eventTypes := make([]string, 0)
	seenEventTypes := make(map[string]struct{})
	for _, event := range eventPage.Items {
		if event.EventType == "" {
			continue
		}
		if _, seen := seenEventTypes[event.EventType]; seen {
			continue
		}
		seenEventTypes[event.EventType] = struct{}{}
		eventTypes = append(eventTypes, event.EventType)
	}
	sort.Strings(eventTypes)

	return indexView{
		ActiveView:  filters.View,
		Filters:     makeFilterView(filters),
		ViewURLs:    makeViewURLs(filters),
		ReloadURL:   makeQueryURL(filters, ""),
		HasFilters:  filters.hasFilters(),
		Epics:       nonNilOptions(epicOptions),
		Assignees:   assignees,
		EventTypes:  eventTypes,
		Columns:     columns,
		Backlogs:    backlogs,
		EventGroups: groups,
		LastUpdated: latestUpdate(backlogPage.Items, eventPage.Items),
	}, nil
}

func emptyIndexView(filters indexFilters) indexView {
	return indexView{
		ActiveView:  filters.View,
		Filters:     makeFilterView(filters),
		ViewURLs:    makeViewURLs(filters),
		ReloadURL:   makeQueryURL(filters, ""),
		HasFilters:  filters.hasFilters(),
		Epics:       []optionView{},
		Columns:     makeColumns(nil),
		Backlogs:    []backlogView{},
		EventGroups: []eventGroupView{},
	}
}

func parseIndexFilters(values url.Values) indexFilters {
	filters := indexFilters{
		View:      values.Get("view"),
		Assignee:  boundedQueryValue(values.Get("assignee")),
		Status:    values.Get("status"),
		Search:    boundedQueryValue(values.Get("q")),
		Backlog:   values.Get("backlog"),
		Actor:     boundedQueryValue(values.Get("actor")),
		EventType: boundedQueryValue(values.Get("event_type")),
		From:      boundedQueryValue(values.Get("from")),
		To:        boundedQueryValue(values.Get("to")),
		Order:     values.Get("order"),
	}
	if !isView(filters.View) {
		filters.View = "kanban"
	}
	if filters.Status != "" && !isKnownStatus(filters.Status) {
		filters.Status = ""
	}
	if id, ok := parseID(values.Get("epic")); ok {
		filters.EpicID = &id
		filters.Epic = strconv.FormatInt(id, 10)
	}
	if id, ok := parseID(filters.Backlog); ok {
		filters.BacklogID = &id
		filters.Backlog = strconv.FormatInt(id, 10)
	} else {
		filters.BacklogID = nil
		filters.Backlog = ""
	}
	if filters.Order != "asc" && filters.Order != "desc" {
		filters.Order = "desc"
	}
	return filters
}

func isView(value string) bool {
	return value == "kanban" || value == "timeline" || value == "list"
}

func (filters indexFilters) hasFilters() bool {
	return filters.EpicID != nil || filters.Assignee != "" || filters.Status != "" || filters.Search != "" ||
		filters.BacklogID != nil || filters.Actor != "" || filters.EventType != "" || filters.From != "" || filters.To != ""
}

func makeFilterView(filters indexFilters) filterView {
	return filterView{
		Epic:      filters.Epic,
		Assignee:  filters.Assignee,
		Status:    filters.Status,
		Search:    filters.Search,
		Backlog:   filters.Backlog,
		Actor:     filters.Actor,
		EventType: filters.EventType,
		From:      filters.From,
		To:        filters.To,
		Order:     filters.Order,
	}
}

func makeViewURLs(filters indexFilters) viewURLs {
	return viewURLs{
		Kanban:   makeQueryURL(filters, "kanban"),
		Timeline: makeQueryURL(filters, "timeline"),
		List:     makeQueryURL(filters, "list"),
	}
}

func makeQueryURL(filters indexFilters, view string) string {
	values := url.Values{}
	if filters.Epic != "" {
		values.Set("epic", filters.Epic)
	}
	if filters.Assignee != "" {
		values.Set("assignee", filters.Assignee)
	}
	if filters.Status != "" {
		values.Set("status", filters.Status)
	}
	if filters.Search != "" {
		values.Set("q", filters.Search)
	}
	if filters.Backlog != "" {
		values.Set("backlog", filters.Backlog)
	}
	if filters.Actor != "" {
		values.Set("actor", filters.Actor)
	}
	if filters.EventType != "" {
		values.Set("event_type", filters.EventType)
	}
	if filters.From != "" {
		values.Set("from", filters.From)
	}
	if filters.To != "" {
		values.Set("to", filters.To)
	}
	if filters.Order != "" {
		values.Set("order", filters.Order)
	}
	if view == "" {
		view = filters.View
	}
	if view != "" {
		values.Set("view", view)
	}
	if encoded := values.Encode(); encoded != "" {
		return "/?" + encoded
	}
	return "/"
}

func makeBacklogView(backlog Backlog) backlogView {
	statusLabel, statusClass := displayStatus(backlog.Status)
	availabilityLabel, availabilityClass := displayAvailability(backlog)
	assignee := "Unassigned"
	if backlog.Assignee != nil && strings.TrimSpace(*backlog.Assignee) != "" {
		assignee = *backlog.Assignee
	}
	return backlogView{
		ID:                backlog.ID,
		DisplayID:         fmt.Sprintf("BL-%d", backlog.ID),
		EpicLabel:         fmt.Sprintf("EP-%d", backlog.EpicID),
		EpicTitle:         backlog.EpicTitle,
		Title:             backlog.Title,
		Description:       backlog.Description,
		Status:            backlog.Status,
		StatusLabel:       statusLabel,
		StatusClass:       statusClass,
		Availability:      backlog.Availability,
		AvailabilityLabel: availabilityLabel,
		AvailabilityClass: availabilityClass,
		Assignee:          assignee,
		Dependencies:      dependencySummary(backlog),
		Version:           backlog.Version,
		CreatedAt:         makeTimeView(backlog.CreatedAt),
		UpdatedAt:         makeTimeView(backlog.UpdatedAt),
		ClosedAt:          makeOptionalTimeView(backlog.ClosedAt),
		DetailURL:         fmt.Sprintf("/backlogs/%d", backlog.ID),
	}
}

func displayStatus(status string) (string, string) {
	switch status {
	case "open":
		return "Open", "status-open"
	case "in_progress":
		return "In Progress", "status-in-progress"
	case "done":
		return "Done", "status-done"
	case "cancelled":
		return "Cancelled", "status-cancelled"
	default:
		return "Unknown", "status-unknown"
	}
}

func displayAvailability(backlog Backlog) (string, string) {
	switch backlog.Availability {
	case "actionable":
		return "Actionable", "availability-actionable"
	case "blocked":
		return fmt.Sprintf("Blocked (%d dependencies)", backlog.UnsatisfiedDependencies), "availability-blocked"
	case "":
		return "Not applicable", "availability-none"
	default:
		return "Unknown availability", "availability-unknown"
	}
}

func dependencySummary(backlog Backlog) string {
	if backlog.DependencyCount <= 0 {
		return "No dependencies"
	}
	unsatisfied := backlog.UnsatisfiedDependencies
	if unsatisfied < 0 {
		unsatisfied = 0
	}
	if unsatisfied > backlog.DependencyCount {
		unsatisfied = backlog.DependencyCount
	}
	return fmt.Sprintf("%d of %d unsatisfied", unsatisfied, backlog.DependencyCount)
}

func makeColumns(backlogs []backlogView) []columnView {
	columns := []columnView{
		{Status: "open", Label: "Open", Items: []backlogView{}},
		{Status: "in_progress", Label: "In Progress", Items: []backlogView{}},
		{Status: "done", Label: "Done", Items: []backlogView{}},
		{Status: "cancelled", Label: "Cancelled", Items: []backlogView{}},
	}
	for _, backlog := range backlogs {
		for index := range columns {
			if columns[index].Status == backlog.Status {
				columns[index].Items = append(columns[index].Items, backlog)
				break
			}
		}
	}
	for index := range columns {
		sort.SliceStable(columns[index].Items, func(i, j int) bool {
			return columns[index].Items[i].ID < columns[index].Items[j].ID
		})
	}
	return columns
}

func sortBacklogsForList(backlogs []backlogView) {
	sort.SliceStable(backlogs, func(i, j int) bool {
		epicI, _ := strconv.ParseInt(strings.TrimPrefix(backlogs[i].EpicLabel, "EP-"), 10, 64)
		epicJ, _ := strconv.ParseInt(strings.TrimPrefix(backlogs[j].EpicLabel, "EP-"), 10, 64)
		if epicI != epicJ {
			return epicI < epicJ
		}
		rankI := statusRank(backlogs[i].Status)
		rankJ := statusRank(backlogs[j].Status)
		if rankI != rankJ {
			return rankI < rankJ
		}
		return backlogs[i].ID < backlogs[j].ID
	})
}

func statusRank(status string) int {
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

func makeEventViews(events []Event) []eventView {
	views := make([]eventView, 0, len(events))
	for _, event := range events {
		views = append(views, makeEventView(event))
	}
	return views
}

func makeEventView(event Event) eventView {
	summary := strings.TrimSpace(event.PayloadSummary)
	if summary == "" {
		summary = eventSummary(event.Payload, event.Comment)
	}
	return eventView{
		ID:           event.ID,
		BacklogID:    event.BacklogID,
		BacklogLabel: fmt.Sprintf("BL-%d", event.BacklogID),
		BacklogTitle: event.BacklogTitle,
		BacklogURL:   fmt.Sprintf("/backlogs/%d", event.BacklogID),
		Actor:        event.Actor,
		EventType:    event.EventType,
		Summary:      summary,
		Comment:      event.Comment,
		RawPayload:   event.Payload,
		OccurredAt:   makeTimeView(event.OccurredAt),
		Sequence:     event.Sequence,
	}
}

func eventSummary(payload, comment string) string {
	if strings.TrimSpace(comment) != "" {
		return strings.TrimSpace(comment)
	}
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return "No payload"
	}
	var decoded any
	if json.Unmarshal([]byte(payload), &decoded) == nil {
		if compact, err := json.Marshal(decoded); err == nil {
			payload = string(compact)
		}
	}
	if len(payload) > 240 {
		return payload[:240] + "…"
	}
	return payload
}

func makeEventGroups(events []eventView, order string) []eventGroupView {
	sortedEvents := append([]eventView(nil), events...)
	sort.SliceStable(sortedEvents, func(i, j int) bool {
		before := eventBefore(sortedEvents[i], sortedEvents[j])
		if order == "asc" {
			return before
		}
		return eventBefore(sortedEvents[j], sortedEvents[i])
	})
	groups := make([]eventGroupView, 0)
	for _, event := range sortedEvents {
		date := event.OccurredAt.Date
		if date == "" {
			date = "Unknown date"
		}
		if len(groups) == 0 || groups[len(groups)-1].Date != date {
			groups = append(groups, eventGroupView{Date: date, Events: []eventView{}})
		}
		last := len(groups) - 1
		groups[last].Events = append(groups[last].Events, event)
	}
	return groups
}

func eventBefore(left, right eventView) bool {
	leftTime, leftOK := parseTime(left.OccurredAt.RFC3339)
	rightTime, rightOK := parseTime(right.OccurredAt.RFC3339)
	if leftOK && rightOK && !leftTime.Equal(rightTime) {
		return leftTime.Before(rightTime)
	}
	if left.OccurredAt.Display != right.OccurredAt.Display {
		return left.OccurredAt.Display < right.OccurredAt.Display
	}
	return left.ID < right.ID
}

func makeDetailView(detail BacklogDetail, showRaw bool) detailView {
	backlog := makeBacklogView(detail.Backlog)
	dependencies := makeDependencyViews(detail.Dependencies)
	reverseDependencies := makeDependencyViews(detail.ReverseDependencies)
	events := makeEventViews(detail.Events)
	sort.SliceStable(events, func(i, j int) bool { return eventBefore(events[i], events[j]) })
	comments := make([]eventView, 0)
	for _, event := range events {
		if event.EventType == "commented" || event.Comment != "" {
			comments = append(comments, event)
		}
	}
	rawURL := fmt.Sprintf("/backlogs/%d?raw=1", detail.ID)
	return detailView{
		PageTitle:           fmt.Sprintf("%s - Agent Backlog", backlog.DisplayID),
		BackURL:             "/",
		Backlog:             backlog,
		Dependencies:        dependencies,
		ReverseDependencies: reverseDependencies,
		Events:              events,
		Comments:            comments,
		ShowRawPayload:      showRaw,
		RawPayloadURL:       rawURL,
		HideRawPayloadURL:   backlog.DetailURL,
		CLICommand:          fmt.Sprintf("backlog show %s", backlog.DisplayID),
	}
}

func makeDependencyViews(dependencies []Dependency) []dependencyView {
	views := make([]dependencyView, 0, len(dependencies))
	for _, dependency := range dependencies {
		statusLabel, statusClass := displayStatus(dependency.Status)
		views = append(views, dependencyView{
			ID:          dependency.ID,
			DisplayID:   fmt.Sprintf("BL-%d", dependency.ID),
			Title:       dependency.Title,
			Status:      dependency.Status,
			StatusLabel: statusLabel,
			StatusClass: statusClass,
			Satisfied:   dependency.Satisfied,
			DetailURL:   fmt.Sprintf("/backlogs/%d", dependency.ID),
		})
	}
	sort.SliceStable(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	return views
}

func makeTimeView(value string) timeView {
	value = strings.TrimSpace(value)
	if value == "" {
		return timeView{Display: "Unknown time"}
	}
	parsed, ok := parseTime(value)
	if !ok {
		return timeView{Display: value}
	}
	return timeView{
		Display: parsed.UTC().Format("2006-01-02 15:04:05Z"),
		RFC3339: parsed.Format(time.RFC3339Nano),
		Date:    parsed.UTC().Format("2006-01-02"),
	}
}

func makeOptionalTimeView(value *string) timeView {
	if value == nil {
		return timeView{}
	}
	return makeTimeView(*value)
}

func parseTime(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	return parsed, err == nil
}

func latestUpdate(backlogs []Backlog, events []Event) timeView {
	var latest time.Time
	var raw string
	for _, backlog := range backlogs {
		if parsed, ok := parseTime(backlog.UpdatedAt); ok && (latest.IsZero() || parsed.After(latest)) {
			latest = parsed
			raw = backlog.UpdatedAt
		}
	}
	for _, event := range events {
		if parsed, ok := parseTime(event.OccurredAt); ok && (latest.IsZero() || parsed.After(latest)) {
			latest = parsed
			raw = event.OccurredAt
		}
	}
	if raw == "" {
		return timeView{Display: "Unknown time"}
	}
	return makeTimeView(raw)
}

func nonNilOptions(items []optionView) []optionView {
	if items == nil {
		return []optionView{}
	}
	return items
}

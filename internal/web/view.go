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

	"github.com/autotaker/agent-harness-backlog/internal/domain"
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
	EventView string
	Kanban    map[string]string
	List      string
	Timeline  string
}

const (
	kanbanPageLimit = 40
	listPageLimit   = 100
	// Timeline and list share the same bounded dashboard page size.
	timelinePageLimit = 100
)

type statusOption struct {
	Value string
	Label string
}

var dashboardStatuses = []statusOption{
	{Value: "open", Label: "Open"},
	{Value: "in_progress", Label: "In Progress"},
	{Value: "done", Label: "Done"},
	{Value: "cancelled", Label: "Cancelled"},
}

func statusOptionFor(value string) statusOption {
	for _, status := range dashboardStatuses {
		if status.Value == value {
			return status
		}
	}
	return statusOption{Value: value, Label: "Unknown"}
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
	ActiveView    string
	EventView     string
	Filters       filterView
	ViewURLs      viewURLs
	EventModeURLs eventModeURLs
	ReloadURL     string
	HasFilters    bool
	Epics         []optionView
	Assignees     []string
	EventTypes    []string
	Columns       []columnView
	Backlogs      []backlogView
	Events        []eventView
	EventGroups   []eventGroupView
	ListPage      pageLinksView
	TimelinePage  pageLinksView
	LastUpdated   timeView
	Error         string
}

type indexData struct {
	Epics    EpicPage
	Kanban   map[string]BacklogPage
	List     BacklogPage
	Timeline EventPage
}

type columnView struct {
	Status string
	Label  string
	Items  []backlogView
	Page   pageLinksView
	Anchor string
}

type pageLinksView struct {
	HasNext   bool
	NextURL   string
	HasCursor bool
	FirstURL  string
}

type eventModeURLs struct {
	Rich string
	JSON string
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
	ID                int64
	BacklogID         int64
	BacklogLabel      string
	BacklogTitle      string
	BacklogURL        string
	Actor             string
	EventType         string
	PayloadVersion    int
	EventTypeLabel    string
	PresentationState string
	Summary           string
	Fields            []eventFieldView
	Comment           string
	RawJSON           string
	RawPayload        string
	OccurredAt        timeView
	Sequence          int64
}

type eventFieldView struct {
	Kind      string
	Label     string
	Value     string
	From      string
	To        string
	Href      string
	FromHref  string
	ToHref    string
	Multiline bool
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
	ReloadURL           string
	Backlog             backlogView
	Dependencies        []dependencyView
	ReverseDependencies []dependencyView
	Events              []eventView
	Comments            []eventView
	EventView           string
	EventModeURLs       eventModeURLs
	CLICommand          string
}

type timeView struct {
	Display     string
	RFC3339     string
	FallbackUTC string
	Date        string
}

type epicsView struct {
	PageTitle string
	Search    string
	HasSearch bool
	Cards     []epicCardView
	Page      pageLinksView
	ReloadURL string
}

type epicCardView struct {
	ID              int64
	DisplayID       string
	Anchor          string
	Title           string
	Description     string
	HasDescription  bool
	UpdatedAt       timeView
	Backlogs        []epicBacklogView
	HasMoreBacklogs bool
	AllBacklogsURL  string
}

type epicBacklogView struct {
	DisplayID   string
	Title       string
	StatusLabel string
	StatusClass string
	DetailURL   string
}

const (
	epicPageLimit       = 12
	epicChildFetchLimit = 13
)

func (s *Server) loadEpicsView(ctx context.Context, query EpicQuery) (epicsView, error) {
	page, err := s.provider.ListEpics(ctx, query)
	if err != nil {
		return epicsView{}, err
	}
	children := make(map[int64]BacklogPage, len(page.Items))
	for _, epic := range page.Items {
		id := epic.ID
		childPage, childErr := s.provider.ListBacklogs(ctx, BacklogQuery{
			PageQuery: PageQuery{Limit: epicChildFetchLimit},
			EpicID:    &id,
		})
		if childErr != nil {
			return epicsView{}, childErr
		}
		children[id] = childPage
	}
	return makeEpicsView(query, page, children), nil
}

func makeEpicsView(query EpicQuery, page EpicPage, children map[int64]BacklogPage) epicsView {
	cards := make([]epicCardView, 0, len(page.Items))
	for _, epic := range page.Items {
		childPage := children[epic.ID]
		items := append([]Backlog(nil), childPage.Items...)
		sort.SliceStable(items, func(i, j int) bool {
			rankI := statusRank(items[i].Status)
			rankJ := statusRank(items[j].Status)
			if rankI != rankJ {
				return rankI < rankJ
			}
			return items[i].ID < items[j].ID
		})
		hasMore := len(items) > epicPageLimit || childPage.NextCursor != ""
		if len(items) > epicPageLimit {
			items = items[:epicPageLimit]
		}
		cards = append(cards, epicCardView{
			ID:              epic.ID,
			DisplayID:       fmt.Sprintf("EP-%d", epic.ID),
			Anchor:          fmt.Sprintf("epic-%d", epic.ID),
			Title:           epic.Title,
			Description:     epic.Description,
			HasDescription:  strings.TrimSpace(epic.Description) != "",
			UpdatedAt:       makeTimeView(epic.UpdatedAt),
			Backlogs:        makeEpicBacklogViews(items),
			HasMoreBacklogs: hasMore,
			AllBacklogsURL:  fmt.Sprintf("/?view=list&epic=%d", epic.ID),
		})
	}
	return epicsView{
		PageTitle: "Epics - Agent Backlog",
		Search:    query.Search,
		HasSearch: strings.TrimSpace(query.Search) != "",
		Cards:     cards,
		Page:      makeEpicsPageLinks(query.Search, query.Cursor, page.NextCursor),
		ReloadURL: makeEpicsURL(query.Search, query.Cursor),
	}
}

func makeEpicBacklogViews(backlogs []Backlog) []epicBacklogView {
	views := make([]epicBacklogView, 0, len(backlogs))
	for _, backlog := range backlogs {
		statusLabel, statusClass := displayStatus(backlog.Status)
		views = append(views, epicBacklogView{
			DisplayID:   fmt.Sprintf("BL-%d", backlog.ID),
			Title:       backlog.Title,
			StatusLabel: statusLabel,
			StatusClass: statusClass,
			DetailURL:   fmt.Sprintf("/backlogs/%d", backlog.ID),
		})
	}
	return views
}

func makeEpicsPageLinks(search, cursor, nextCursor string) pageLinksView {
	page := pageLinksView{HasCursor: cursor != ""}
	if page.HasCursor {
		page.FirstURL = makeEpicsURL(search, "")
	}
	if nextCursor != "" {
		page.HasNext = true
		page.NextURL = makeEpicsURL(search, nextCursor)
	}
	return page
}

func makeEpicsURL(search, cursor string) string {
	values := url.Values{}
	if search != "" {
		values.Set("q", search)
	}
	if cursor != "" {
		values.Set("cursor", cursor)
	}
	if encoded := values.Encode(); encoded != "" {
		return "/epics?" + encoded
	}
	return "/epics"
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
	data := indexData{
		Epics:  epicPage,
		Kanban: make(map[string]BacklogPage, len(dashboardStatuses)),
	}

	switch filters.View {
	case "kanban":
		statuses := dashboardStatuses
		if filters.Status != "" {
			statuses = []statusOption{statusOptionFor(filters.Status)}
		}
		for _, status := range statuses {
			page, listErr := s.provider.ListBacklogs(ctx, BacklogQuery{
				PageQuery: PageQuery{Limit: kanbanPageLimit, Cursor: filters.Kanban[status.Value]},
				EpicID:    filters.EpicID,
				Assignee:  filters.Assignee,
				Status:    status.Value,
				Search:    filters.Search,
			})
			if listErr != nil {
				return indexView{}, listErr
			}
			data.Kanban[status.Value] = page
		}
	case "list":
		page, listErr := s.provider.ListBacklogs(ctx, BacklogQuery{
			PageQuery: PageQuery{Limit: listPageLimit, Cursor: filters.List},
			EpicID:    filters.EpicID,
			Assignee:  filters.Assignee,
			Status:    filters.Status,
			Search:    filters.Search,
		})
		if listErr != nil {
			return indexView{}, listErr
		}
		data.List = page
	case "timeline":
		page, eventErr := s.provider.ListEvents(ctx, EventQuery{
			PageQuery: PageQuery{Limit: timelinePageLimit, Cursor: filters.Timeline},
			EpicID:    filters.EpicID,
			BacklogID: filters.BacklogID,
			Actor:     filters.Actor,
			EventType: filters.EventType,
			From:      filters.From,
			To:        filters.To,
			Search:    filters.Search,
			Order:     filters.Order,
		})
		if eventErr != nil {
			return indexView{}, eventErr
		}
		data.Timeline = page
	}

	return makeIndexView(filters, data), nil
}

func makeIndexView(filters indexFilters, data indexData) indexView {
	view := indexView{
		ActiveView:    filters.View,
		EventView:     filters.EventView,
		Filters:       makeFilterView(filters),
		ViewURLs:      makeViewURLs(filters),
		EventModeURLs: makeEventModeURLs(filters),
		ReloadURL:     makeQueryURL(filters, ""),
		HasFilters:    filters.hasFilters(),
		Epics:         makeEpicOptions(data.Epics.Items),
		Assignees:     []string{},
		EventTypes:    []string{},
		Columns:       []columnView{},
		Backlogs:      []backlogView{},
		Events:        []eventView{},
		EventGroups:   []eventGroupView{},
	}

	switch filters.View {
	case "kanban":
		statuses := dashboardStatuses
		if filters.Status != "" {
			statuses = []statusOption{statusOptionFor(filters.Status)}
		}
		for _, status := range statuses {
			page := data.Kanban[status.Value]
			view.Columns = append(view.Columns, columnView{
				Status: status.Value,
				Label:  status.Label,
				Items:  makeBacklogViews(page.Items),
				Page:   makeColumnPageLinks(filters, status.Value, page.NextCursor),
				Anchor: "kanban-" + status.Value,
			})
			view.Assignees = appendUniqueAssignees(view.Assignees, page.Items)
		}
		view.LastUpdated = latestUpdateFromViews(view.Columns)
	case "list":
		page := data.List
		view.Backlogs = makeBacklogViews(page.Items)
		sortBacklogsForList(view.Backlogs)
		view.ListPage = makeListPageLinks(filters, page.NextCursor)
		view.Assignees = appendUniqueAssignees(view.Assignees, page.Items)
		view.LastUpdated = latestUpdate(page.Items, nil)
	case "timeline":
		page := data.Timeline
		view.Events = makeEventViews(page.Items)
		view.EventGroups = makeEventGroups(view.Events, filters.Order)
		view.EventTypes = makeEventTypes(page.Items)
		view.TimelinePage = makeTimelinePageLinks(filters, page.NextCursor)
		view.LastUpdated = latestUpdate(nil, page.Items)
	}

	return view
}

func emptyIndexView(filters indexFilters) indexView {
	return indexView{
		ActiveView:    filters.View,
		EventView:     filters.EventView,
		Filters:       makeFilterView(filters),
		ViewURLs:      makeViewURLs(filters),
		EventModeURLs: makeEventModeURLs(filters),
		ReloadURL:     makeQueryURL(filters, ""),
		HasFilters:    filters.hasFilters(),
		Epics:         []optionView{},
		Assignees:     []string{},
		EventTypes:    []string{},
		Columns:       emptyColumns(filters.Status),
		Backlogs:      []backlogView{},
		Events:        []eventView{},
		EventGroups:   []eventGroupView{},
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
		EventView: parseEventView(values),
		Kanban:    make(map[string]string, len(dashboardStatuses)),
		List:      parseCursor(values.Get("list_cursor")),
		Timeline:  parseCursor(values.Get("timeline_cursor")),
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
	for _, status := range dashboardStatuses {
		filters.Kanban[status.Value] = parseCursor(values.Get("kanban_" + status.Value + "_cursor"))
	}
	return filters
}

func parseEventView(values url.Values) string {
	view := values.Get("event_view")
	if view == "rich" || view == "json" {
		return view
	}
	return "rich"
}

func parseCursor(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 512 {
		return value[:512]
	}
	return value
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

func makeEventModeURLs(filters indexFilters) eventModeURLs {
	rich := filters
	rich.EventView = "rich"
	jsonView := filters
	jsonView.EventView = "json"
	return eventModeURLs{
		Rich: makeQueryURL(rich, ""),
		JSON: makeQueryURL(jsonView, ""),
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
	if filters.EventView != "" {
		values.Set("event_view", filters.EventView)
	}
	for _, status := range dashboardStatuses {
		if cursor := filters.Kanban[status.Value]; cursor != "" {
			values.Set("kanban_"+status.Value+"_cursor", cursor)
		}
	}
	if filters.List != "" {
		values.Set("list_cursor", filters.List)
	}
	if filters.Timeline != "" {
		values.Set("timeline_cursor", filters.Timeline)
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

func makeColumnPageLinks(filters indexFilters, status, nextCursor string) pageLinksView {
	current := filters.Kanban[status]
	page := pageLinksView{HasCursor: current != ""}
	if page.HasCursor {
		first := filters
		first.Kanban = cloneCursors(filters.Kanban)
		first.Kanban[status] = ""
		page.FirstURL = makeQueryURLWithFragment(first, "kanban", statusAnchor(status))
	}
	if nextCursor != "" {
		next := filters
		next.Kanban = cloneCursors(filters.Kanban)
		next.Kanban[status] = nextCursor
		page.HasNext = true
		page.NextURL = makeQueryURLWithFragment(next, "kanban", statusAnchor(status))
	}
	return page
}

func makeListPageLinks(filters indexFilters, nextCursor string) pageLinksView {
	page := pageLinksView{HasCursor: filters.List != ""}
	if page.HasCursor {
		first := filters
		first.List = ""
		page.FirstURL = makeQueryURL(first, "list")
	}
	if nextCursor != "" {
		next := filters
		next.List = nextCursor
		page.HasNext = true
		page.NextURL = makeQueryURL(next, "list")
	}
	return page
}

func makeTimelinePageLinks(filters indexFilters, nextCursor string) pageLinksView {
	page := pageLinksView{HasCursor: filters.Timeline != ""}
	if page.HasCursor {
		first := filters
		first.Timeline = ""
		page.FirstURL = makeQueryURL(first, "timeline")
	}
	if nextCursor != "" {
		next := filters
		next.Timeline = nextCursor
		page.HasNext = true
		page.NextURL = makeQueryURL(next, "timeline")
	}
	return page
}

func makeQueryURLWithFragment(filters indexFilters, view, fragment string) string {
	queryURL := makeQueryURL(filters, view)
	if fragment == "" {
		return queryURL
	}
	return queryURL + "#" + fragment
}

func statusAnchor(status string) string {
	return "kanban-" + status
}

func cloneCursors(cursors map[string]string) map[string]string {
	clone := make(map[string]string, len(dashboardStatuses))
	for _, status := range dashboardStatuses {
		clone[status.Value] = cursors[status.Value]
	}
	return clone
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

func makeBacklogViews(backlogs []Backlog) []backlogView {
	views := make([]backlogView, 0, len(backlogs))
	for _, backlog := range backlogs {
		views = append(views, makeBacklogView(backlog))
	}
	return views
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
	columns := make([]columnView, 0, len(dashboardStatuses))
	for _, status := range dashboardStatuses {
		columns = append(columns, columnView{Status: status.Value, Label: status.Label, Items: []backlogView{}, Anchor: statusAnchor(status.Value)})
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

func emptyColumns(status string) []columnView {
	if status != "" {
		option := statusOptionFor(status)
		return []columnView{{Status: option.Value, Label: option.Label, Items: []backlogView{}, Anchor: statusAnchor(option.Value)}}
	}
	return makeColumns(nil)
}

func latestUpdateFromViews(columns []columnView) timeView {
	backlogs := make([]Backlog, 0)
	for _, column := range columns {
		for _, item := range column.Items {
			backlogs = append(backlogs, Backlog{UpdatedAt: item.UpdatedAt.RFC3339})
		}
	}
	return latestUpdate(backlogs, nil)
}

func makeEpicOptions(epics []Epic) []optionView {
	options := make([]optionView, 0, len(epics))
	for _, epic := range epics {
		options = append(options, optionView{
			Value: strconv.FormatInt(epic.ID, 10),
			Label: fmt.Sprintf("EP-%d — %s", epic.ID, epic.Title),
		})
	}
	sort.SliceStable(options, func(i, j int) bool {
		left, _ := strconv.ParseInt(options[i].Value, 10, 64)
		right, _ := strconv.ParseInt(options[j].Value, 10, 64)
		return left < right
	})
	return options
}

func appendUniqueAssignees(current []string, backlogs []Backlog) []string {
	seen := make(map[string]struct{}, len(current))
	for _, value := range current {
		seen[value] = struct{}{}
	}
	for _, backlog := range backlogs {
		if backlog.Assignee == nil || strings.TrimSpace(*backlog.Assignee) == "" {
			continue
		}
		assignee := *backlog.Assignee
		if _, exists := seen[assignee]; exists {
			continue
		}
		seen[assignee] = struct{}{}
		current = append(current, assignee)
	}
	sort.Strings(current)
	return current
}

func makeEventTypes(events []Event) []string {
	seen := make(map[string]struct{}, len(events))
	types := make([]string, 0, len(events))
	for _, event := range events {
		if event.EventType == "" {
			continue
		}
		if _, exists := seen[event.EventType]; exists {
			continue
		}
		seen[event.EventType] = struct{}{}
		types = append(types, event.EventType)
	}
	sort.Strings(types)
	return types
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
	presentation := presentEvent(event)
	comment := event.Comment
	if comment == "" {
		for _, field := range presentation.Fields {
			if field.Label == "Comment" {
				comment = field.Value
				break
			}
		}
	}
	return eventView{
		ID:                event.ID,
		BacklogID:         event.BacklogID,
		BacklogLabel:      fmt.Sprintf("BL-%d", event.BacklogID),
		BacklogTitle:      event.BacklogTitle,
		BacklogURL:        fmt.Sprintf("/backlogs/%d", event.BacklogID),
		Actor:             event.Actor,
		EventType:         event.EventType,
		PayloadVersion:    event.PayloadVersion,
		EventTypeLabel:    presentation.Label,
		PresentationState: presentation.State,
		Summary:           presentation.Summary,
		Fields:            makeEventFieldViews(presentation.Fields),
		Comment:           comment,
		RawJSON:           prettyRawJSON(event.Payload),
		RawPayload:        string(event.Payload),
		OccurredAt:        makeTimeView(event.OccurredAt),
		Sequence:          event.Sequence,
	}
}

func presentEvent(event Event) EventPresentation {
	label := eventTypeLabel(event.EventType)
	if !isKnownEventVersion(event.EventType, event.PayloadVersion) {
		return EventPresentation{State: "unknown", Label: label, Summary: "This event type or payload version is not supported.", Fields: []EventField{}}
	}
	decoded, err := domain.DecodePayload(domain.EventType(event.EventType), event.PayloadVersion, []byte(event.Payload))
	if err != nil {
		return EventPresentation{State: "invalid", Label: label, Summary: "The known event payload is invalid.", Fields: []EventField{}}
	}
	presentation := EventPresentation{State: "known", Label: label, Fields: []EventField{}}
	switch value := decoded.(type) {
	case domain.CreatedV1:
		statusLabel, _ := displayStatus(string(value.Status))
		presentation.Summary = "Created in " + statusLabel
		presentation.Fields = append(presentation.Fields,
			EventField{Kind: "link", Label: "Epic", Value: fmt.Sprintf("EP-%d", value.EpicID), Href: fmt.Sprintf("/epics#epic-%d", value.EpicID)},
			EventField{Kind: "value", Label: "Title", Value: value.Title},
			EventField{Kind: "value", Label: "Description", Value: value.Description, Multiline: true},
			EventField{Kind: "value", Label: "Status", Value: statusLabel},
			EventField{Kind: "value", Label: "Assignee", Value: optionalAssignee(value.Assignee)},
		)
	case domain.StatusChangedV1:
		fromLabel, _ := displayStatus(string(value.From))
		toLabel, _ := displayStatus(string(value.To))
		presentation.Summary = fmt.Sprintf("%s → %s", fromLabel, toLabel)
		presentation.Fields = append(presentation.Fields, EventField{Kind: "change", Label: "Status", From: fromLabel, To: toLabel})
		if value.Reason != nil {
			presentation.Fields = append(presentation.Fields, EventField{Kind: "value", Label: "Reason", Value: *value.Reason, Multiline: true})
		}
	case domain.StatusChangedV2:
		fromLabel, _ := displayStatus(string(value.From))
		toLabel, _ := displayStatus(string(value.To))
		presentation.Summary = fmt.Sprintf("%s → %s", fromLabel, toLabel)
		presentation.Fields = append(presentation.Fields, EventField{Kind: "change", Label: "Status", From: fromLabel, To: toLabel})
		presentation.Fields = append(presentation.Fields, EventField{Kind: "value", Label: "Start HEAD", Value: value.StartHead})
		if value.Reason != nil {
			presentation.Fields = append(presentation.Fields, EventField{Kind: "value", Label: "Reason", Value: *value.Reason, Multiline: true})
		}
	case domain.AssignedV1:
		from := optionalAssignee(value.From)
		to := optionalAssignee(value.To)
		presentation.Summary = fmt.Sprintf("Assignee changed from %s to %s", from, to)
		presentation.Fields = append(presentation.Fields, EventField{Kind: "change", Label: "Assignee", From: from, To: to})
	case domain.EpicChangedV1:
		from := fmt.Sprintf("EP-%d", value.From)
		to := fmt.Sprintf("EP-%d", value.To)
		presentation.Summary = fmt.Sprintf("Epic changed from %s to %s", from, to)
		presentation.Fields = append(presentation.Fields, EventField{
			Kind: "change", Label: "Epic", From: from, To: to,
			FromHref: fmt.Sprintf("/epics#epic-%d", value.From), ToHref: fmt.Sprintf("/epics#epic-%d", value.To),
		})
	case domain.MetadataChangedV1:
		presentation.Summary = "Metadata changed"
		if value.Changes.Title != nil {
			presentation.Fields = append(presentation.Fields, EventField{Kind: "change", Label: "Title", From: value.Changes.Title.From, To: value.Changes.Title.To})
		}
		if value.Changes.Description != nil {
			presentation.Fields = append(presentation.Fields, EventField{Kind: "change", Label: "Description", From: value.Changes.Description.From, To: value.Changes.Description.To, Multiline: true})
		}
	case domain.DependencyV1:
		label := fmt.Sprintf("BL-%d", value.DependsOnID)
		verb := "Added"
		if event.EventType == string(domain.EventDependencyRemoved) {
			verb = "Removed"
		}
		presentation.Summary = fmt.Sprintf("%s dependency %s", verb, label)
		presentation.Fields = append(presentation.Fields, EventField{Kind: "link", Label: "Dependency", Value: label, Href: fmt.Sprintf("/backlogs/%d", value.DependsOnID)})
	case domain.CommentedV1:
		presentation.Summary = "Comment added"
		if value.Kind != nil {
			presentation.Fields = append(presentation.Fields, EventField{Kind: "value", Label: "Kind", Value: commentKindLabel(*value.Kind)})
		}
		presentation.Fields = append(presentation.Fields, EventField{Kind: "value", Label: "Comment", Value: value.Body, Multiline: true})
	case domain.CompletionEvidenceV1:
		if value.Kind == domain.EvidenceKindCommit {
			presentation.Summary = "Completion commit recorded"
			presentation.Fields = append(presentation.Fields, EventField{Kind: "value", Label: "Commit", Value: value.Commit})
		} else {
			presentation.Summary = "No-change evidence recorded"
			presentation.Fields = append(presentation.Fields, EventField{Kind: "value", Label: "Reason", Value: string(value.Reason)})
		}
		if len(value.SupersedesSequences) > 0 {
			sequences := make([]string, len(value.SupersedesSequences))
			for index, sequence := range value.SupersedesSequences {
				sequences[index] = strconv.FormatInt(sequence, 10)
			}
			presentation.Fields = append(presentation.Fields, EventField{Kind: "value", Label: "Supersedes", Value: strings.Join(sequences, ", ")})
		}
	}
	return presentation
}

// PresentEvent returns the fixed-schema presentation used by the JSON display
// and HTML rich view. It never includes the raw payload in the summary.
func PresentEvent(event Event) EventPresentation {
	return presentEvent(event)
}

func makeEventFieldViews(fields []EventField) []eventFieldView {
	views := make([]eventFieldView, 0, len(fields))
	for _, field := range fields {
		views = append(views, eventFieldView(field))
	}
	return views
}

func prettyRawJSON(payload string) string {
	var decoded any
	if err := json.Unmarshal([]byte(payload), &decoded); err != nil {
		return payload
	}
	pretty, err := json.MarshalIndent(decoded, "", "  ")
	if err != nil {
		return payload
	}
	return string(pretty)
}

func isKnownEventType(eventType string) bool {
	switch domain.EventType(eventType) {
	case domain.EventCreated, domain.EventStatusChanged, domain.EventAssigned, domain.EventEpicChanged,
		domain.EventMetadataChanged, domain.EventDependencyAdded, domain.EventDependencyRemoved, domain.EventCommented,
		domain.EventCompletionEvidenceRecorded:
		return true
	default:
		return false
	}
}

func isKnownEventVersion(eventType string, version int) bool {
	if !isKnownEventType(eventType) {
		return false
	}
	if eventType == string(domain.EventStatusChanged) {
		return version == 1 || version == 2
	}
	return version == 1
}

func eventTypeLabel(eventType string) string {
	switch domain.EventType(eventType) {
	case domain.EventCreated:
		return "Backlog created"
	case domain.EventStatusChanged:
		return "Status changed"
	case domain.EventAssigned:
		return "Assignee changed"
	case domain.EventEpicChanged:
		return "Epic changed"
	case domain.EventMetadataChanged:
		return "Metadata changed"
	case domain.EventDependencyAdded:
		return "Dependency added"
	case domain.EventDependencyRemoved:
		return "Dependency removed"
	case domain.EventCommented:
		return "Comment added"
	case domain.EventCompletionEvidenceRecorded:
		return "Completion evidence recorded"
	default:
		return "Unknown event"
	}
}

func optionalAssignee(value *string) string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return "Unassigned"
	}
	return *value
}

func commentKindLabel(kind domain.CommentKind) string {
	switch kind {
	case domain.CommentKindNote:
		return "Note"
	case domain.CommentKindProgress:
		return "Progress"
	case domain.CommentKindDecision:
		return "Decision"
	case domain.CommentKindWarning:
		return "Warning"
	default:
		return "Unknown kind"
	}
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

func makeDetailView(detail BacklogDetail, selectedEventView string) detailView {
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
	if selectedEventView != "json" {
		selectedEventView = "rich"
	}
	richURL := fmt.Sprintf("/backlogs/%d?event_view=rich", detail.ID)
	jsonURL := fmt.Sprintf("/backlogs/%d?event_view=json", detail.ID)
	return detailView{
		PageTitle:           fmt.Sprintf("%s - Agent Backlog", backlog.DisplayID),
		BackURL:             "/",
		ReloadURL:           fmt.Sprintf("/backlogs/%d?event_view=%s", detail.ID, selectedEventView),
		Backlog:             backlog,
		Dependencies:        dependencies,
		ReverseDependencies: reverseDependencies,
		Events:              events,
		Comments:            comments,
		EventView:           selectedEventView,
		EventModeURLs:       eventModeURLs{Rich: richURL, JSON: jsonURL},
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
		return timeView{Display: "Unknown time", FallbackUTC: "Unknown time"}
	}
	parsed, ok := parseTime(value)
	if !ok {
		return timeView{Display: "Unknown time", FallbackUTC: "Unknown time"}
	}
	parsed = parsed.UTC()
	fallback := parsed.Format("2006-01-02 15:04:05 UTC")
	return timeView{
		Display:     fallback,
		RFC3339:     parsed.Format(time.RFC3339Nano),
		FallbackUTC: fallback,
		Date:        parsed.Format("2006-01-02"),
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

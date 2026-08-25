package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	webstatic "github.com/autotaker/agent-harness-backlog/web/static"
	webtemplates "github.com/autotaker/agent-harness-backlog/web/templates"
)

const (
	defaultAddress = "127.0.0.1:4783"
	defaultLimit   = 100
	maxLimit       = 200

	contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"
)

var (
	// ErrInvalidAddress indicates that an address is not a loopback bind.
	ErrInvalidAddress = errors.New("web: address must bind to loopback")
	// ErrNotFound is returned by a ReadModel when the requested item is absent.
	ErrNotFound = errors.New("web: read model item not found")
)

// Option configures a Server.
type Option func(*serverConfig)

type serverConfig struct {
	address string
}

// WithAddress sets the address used by Server.ListenAndServe.
func WithAddress(address string) Option {
	return func(config *serverConfig) {
		config.address = address
	}
}

// WithAddr is a concise alias for WithAddress.
func WithAddr(address string) Option {
	return WithAddress(address)
}

// Server serves the read-only Web UI and JSON read model endpoints.
//
// Server does not own a database or a writer. All data access goes through
// the ReadModel supplied at construction time.
type Server struct {
	provider  ReadModel
	address   string
	templates *template.Template
}

// NewServer constructs a read-only Web server. The default listener address
// is 127.0.0.1:4783. A non-loopback address is rejected before a listener can
// be opened.
func NewServer(provider ReadModel, options ...Option) (*Server, error) {
	config := serverConfig{address: defaultAddress}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if err := ValidateLoopbackAddress(config.address); err != nil {
		return nil, err
	}

	templates, err := template.ParseFS(webtemplates.FS, "*.html")
	if err != nil {
		return nil, fmt.Errorf("parse web templates: %w", err)
	}
	if provider == nil {
		provider = emptyReadModel{}
	}
	return &Server{
		provider:  provider,
		address:   config.address,
		templates: templates,
	}, nil
}

// NewHandler returns an http.Handler for the default loopback Web server.
// The handler form is convenient when the caller owns http.Server and its
// lifecycle. Template assets are static package data, so construction errors
// are not expected; a construction failure is returned as a 500 handler.
func NewHandler(provider ReadModel) http.Handler {
	server, err := NewServer(provider)
	if err == nil {
		return server
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		setSecurityHeaders(writer)
		http.Error(writer, "web server unavailable", http.StatusInternalServerError)
	})
}

// Handler returns the server itself as an http.Handler.
func (s *Server) Handler() http.Handler {
	return s
}

// Address returns the validated listener address configured for the server.
func (s *Server) Address() string {
	if s == nil {
		return ""
	}
	return s.address
}

// ListenAndServe opens the configured loopback listener and serves requests.
// Callers that need shutdown control can pass Server.Handler to their own
// http.Server instead.
func (s *Server) ListenAndServe() error {
	if s == nil {
		return errors.New("web: nil server")
	}
	if err := ValidateLoopbackAddress(s.address); err != nil {
		return err
	}
	return http.ListenAndServe(s.address, s)
}

// ValidateLoopbackAddress accepts only explicit loopback addresses. The
// well-known localhost name is accepted for local development; wildcard and
// other host names are rejected so an unauthenticated server cannot be
// accidentally exposed on a network interface.
func ValidateLoopbackAddress(address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" {
		return fmt.Errorf("%w: invalid address %q", ErrInvalidAddress, address)
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 0 || portNumber > 65535 {
		return fmt.Errorf("%w: invalid port in %q", ErrInvalidAddress, address)
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !isLoopbackIP(ip) {
		return fmt.Errorf("%w: %q", ErrInvalidAddress, address)
	}
	return nil
}

func isLoopbackIP(ip net.IP) bool {
	if ip.IsLoopback() {
		return true
	}
	ipv4 := ip.To4()
	return ipv4 != nil && ipv4[0] == 127
}

func setSecurityHeaders(writer http.ResponseWriter) {
	writer.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.Header().Set("Referrer-Policy", "no-referrer")
}

func (s *Server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	setSecurityHeaders(writer)
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writer.Header().Set("Allow", "GET, HEAD")
		if strings.HasPrefix(request.URL.Path, "/api/") {
			writeJSONError(writer, request, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	switch {
	case request.URL.Path == "/":
		s.handleIndex(writer, request)
	case request.URL.Path == "/epics":
		s.handleEpicsPage(writer, request)
	case request.URL.Path == "/healthz":
		s.handleHealth(writer, request)
	case request.URL.Path == "/api/v1/epics":
		s.handleEpics(writer, request)
	case request.URL.Path == "/api/v1/backlogs":
		s.handleBacklogs(writer, request)
	case request.URL.Path == "/api/v1/events":
		s.handleEvents(writer, request)
	case strings.HasPrefix(request.URL.Path, "/api/v1/backlogs/"):
		s.handleBacklogAPI(writer, request)
	case strings.HasPrefix(request.URL.Path, "/backlogs/"):
		s.handleBacklogPage(writer, request)
	case request.URL.Path == "/static/app.css":
		s.handleStatic(writer, request, "app.css", "text/css; charset=utf-8")
	case request.URL.Path == "/static/app.js":
		s.handleStatic(writer, request, "app.js", "text/javascript; charset=utf-8")
	default:
		s.renderError(writer, request, http.StatusNotFound, "Page not found", "The requested page does not exist.", "/")
	}
}

func (s *Server) handleHealth(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, request, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleStatic(writer http.ResponseWriter, request *http.Request, name, contentType string) {
	data, err := fs.ReadFile(webstatic.FS, name)
	if err != nil {
		s.renderError(writer, request, http.StatusNotFound, "Asset not found", "The requested asset does not exist.", "/")
		return
	}
	writer.Header().Set("Content-Type", contentType)
	writer.Header().Set("Cache-Control", "no-cache")
	writer.WriteHeader(http.StatusOK)
	if request.Method != http.MethodHead {
		_, _ = writer.Write(data)
	}
}

func (s *Server) handleEpics(writer http.ResponseWriter, request *http.Request) {
	query, err := parseEpicQuery(request.URL.Query())
	if err != nil {
		writeJSONError(writer, request, http.StatusBadRequest, "invalid query")
		return
	}
	page, err := s.provider.ListEpics(request.Context(), query)
	if err != nil {
		writeReadModelError(writer, request, err)
		return
	}
	page.Items = normalizeEpics(nonNilEpics(page.Items))
	writeJSON(writer, request, http.StatusOK, page)
}

func (s *Server) handleEpicsPage(writer http.ResponseWriter, request *http.Request) {
	query, err := parseEpicsPageQuery(request.URL.Query())
	if err != nil {
		s.renderError(writer, request, http.StatusBadRequest, "Invalid query", "The requested page query is invalid.", "/epics")
		return
	}
	view, err := s.loadEpicsView(request.Context(), query)
	if err != nil {
		s.renderError(writer, request, http.StatusServiceUnavailable, "Epics unavailable", "The read model is temporarily unavailable. Please try again.", makeEpicsURL(query.Search, query.Cursor))
		return
	}
	s.renderTemplate(writer, request, http.StatusOK, "epics.html", view)
}

func (s *Server) handleBacklogs(writer http.ResponseWriter, request *http.Request) {
	query, err := parseBacklogQuery(request.URL.Query())
	if err != nil {
		writeJSONError(writer, request, http.StatusBadRequest, "invalid query")
		return
	}
	page, err := s.provider.ListBacklogs(request.Context(), query)
	if err != nil {
		writeReadModelError(writer, request, err)
		return
	}
	page.Items = normalizeBacklogs(nonNilBacklogs(page.Items))
	writeJSON(writer, request, http.StatusOK, page)
}

func (s *Server) handleEvents(writer http.ResponseWriter, request *http.Request) {
	query, err := parseEventQuery(request.URL.Query())
	if err != nil {
		writeJSONError(writer, request, http.StatusBadRequest, "invalid query")
		return
	}
	page, err := s.provider.ListEvents(request.Context(), query)
	if err != nil {
		writeReadModelError(writer, request, err)
		return
	}
	page.Items = normalizeEvents(nonNilEvents(page.Items))
	writeJSON(writer, request, http.StatusOK, page)
}

func (s *Server) handleBacklogAPI(writer http.ResponseWriter, request *http.Request) {
	id, dependencies, ok := parseBacklogAPIPath(request.URL.Path)
	if !ok {
		writeJSONError(writer, request, http.StatusNotFound, "not found")
		return
	}
	if dependencies {
		query, err := parsePageQuery(request.URL.Query())
		if err != nil {
			writeJSONError(writer, request, http.StatusBadRequest, "invalid query")
			return
		}
		page, err := s.provider.ListDependencies(request.Context(), id, query)
		if err != nil {
			writeReadModelError(writer, request, err)
			return
		}
		page.Dependencies = nonNilDependencies(page.Dependencies)
		page.ReverseDependencies = nonNilDependencies(page.ReverseDependencies)
		writeJSON(writer, request, http.StatusOK, page)
		return
	}

	detail, err := s.provider.GetBacklog(request.Context(), id)
	if err != nil {
		writeReadModelError(writer, request, err)
		return
	}
	detail.Dependencies = nonNilDependencies(detail.Dependencies)
	detail.ReverseDependencies = nonNilDependencies(detail.ReverseDependencies)
	detail.Events = normalizeEvents(nonNilEvents(detail.Events))
	detail.Backlog = normalizeBacklog(detail.Backlog)
	writeJSON(writer, request, http.StatusOK, detail)
}

func (s *Server) handleBacklogPage(writer http.ResponseWriter, request *http.Request) {
	id, ok := parseBacklogPagePath(request.URL.Path)
	if !ok {
		s.renderError(writer, request, http.StatusNotFound, "Backlog not found", "The requested Backlog does not exist.", "/")
		return
	}
	detail, err := s.provider.GetBacklog(request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			s.renderError(writer, request, http.StatusNotFound, "Backlog not found", "The requested Backlog does not exist.", "/")
			return
		}
		s.renderError(writer, request, http.StatusServiceUnavailable, "Backlog unavailable", "The read model is temporarily unavailable. Please try again.", "/")
		return
	}
	view := makeDetailView(detail, parseEventView(request.URL.Query()))
	s.renderTemplate(writer, request, http.StatusOK, "detail.html", view)
}

func parseBacklogAPIPath(requestPath string) (int64, bool, bool) {
	parts := strings.Split(strings.TrimPrefix(requestPath, "/"), "/")
	if len(parts) == 4 && parts[0] == "api" && parts[1] == "v1" && parts[2] == "backlogs" {
		id, ok := parseID(parts[3])
		return id, false, ok
	}
	if len(parts) == 5 && parts[0] == "api" && parts[1] == "v1" && parts[2] == "backlogs" && parts[4] == "dependencies" {
		id, ok := parseID(parts[3])
		return id, true, ok
	}
	return 0, false, false
}

func parseBacklogPagePath(requestPath string) (int64, bool) {
	parts := strings.Split(strings.TrimPrefix(requestPath, "/"), "/")
	if len(parts) != 2 || parts[0] != "backlogs" {
		return 0, false
	}
	return parseID(parts[1])
}

func parseID(value string) (int64, bool) {
	value = strings.TrimSpace(value)
	if len(value) > 3 && strings.EqualFold(value[:3], "bl-") {
		value = value[3:]
	}
	if value == "" || strings.HasPrefix(value, "+") || strings.HasPrefix(value, "-") {
		return 0, false
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}

func parsePageQuery(values url.Values) (PageQuery, error) {
	limit, err := parseLimit(values.Get("limit"))
	if err != nil {
		return PageQuery{}, err
	}
	cursor := strings.TrimSpace(values.Get("cursor"))
	if len(cursor) > 512 {
		return PageQuery{}, errors.New("cursor is too long")
	}
	return PageQuery{Limit: limit, Cursor: cursor}, nil
}

func parseLimit(value string) (int, error) {
	if value == "" {
		return defaultLimit, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit < 1 || limit > maxLimit {
		return 0, errors.New("limit is out of range")
	}
	return limit, nil
}

func parseEpicQuery(values url.Values) (EpicQuery, error) {
	page, err := parsePageQuery(values)
	if err != nil {
		return EpicQuery{}, err
	}
	return EpicQuery{PageQuery: page, Search: boundedQueryValue(values.Get("q"))}, nil
}

func parseEpicsPageQuery(values url.Values) (EpicQuery, error) {
	cursor := strings.TrimSpace(values.Get("cursor"))
	if len(cursor) > 512 {
		return EpicQuery{}, errors.New("cursor is too long")
	}
	return EpicQuery{
		PageQuery: PageQuery{Limit: epicPageLimit, Cursor: parseCursor(cursor)},
		Search:    boundedQueryValue(values.Get("q")),
	}, nil
}

func parseBacklogQuery(values url.Values) (BacklogQuery, error) {
	page, err := parsePageQuery(values)
	if err != nil {
		return BacklogQuery{}, err
	}
	epicID, err := optionalID(values.Get("epic"))
	if err != nil {
		return BacklogQuery{}, err
	}
	status := strings.TrimSpace(values.Get("status"))
	if status != "" && !isKnownStatus(status) {
		return BacklogQuery{}, errors.New("unknown status")
	}
	return BacklogQuery{
		PageQuery: page,
		EpicID:    epicID,
		Assignee:  boundedQueryValue(values.Get("assignee")),
		Status:    status,
		Search:    boundedQueryValue(values.Get("q")),
	}, nil
}

func parseEventQuery(values url.Values) (EventQuery, error) {
	page, err := parsePageQuery(values)
	if err != nil {
		return EventQuery{}, err
	}
	epicID, err := optionalID(values.Get("epic"))
	if err != nil {
		return EventQuery{}, err
	}
	backlogID, err := optionalID(values.Get("backlog"))
	if err != nil {
		return EventQuery{}, err
	}
	order := strings.TrimSpace(values.Get("order"))
	if order == "" {
		order = "desc"
	}
	if order != "asc" && order != "desc" {
		return EventQuery{}, errors.New("unknown event order")
	}
	return EventQuery{
		PageQuery: page,
		EpicID:    epicID,
		BacklogID: backlogID,
		Actor:     boundedQueryValue(values.Get("actor")),
		EventType: boundedQueryValue(values.Get("event_type")),
		From:      boundedQueryValue(values.Get("from")),
		To:        boundedQueryValue(values.Get("to")),
		Search:    boundedQueryValue(values.Get("q")),
		Order:     order,
	}, nil
}

func optionalID(value string) (*int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	id, ok := parseID(value)
	if !ok {
		return nil, errors.New("invalid id")
	}
	return &id, nil
}

func boundedQueryValue(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 200 {
		return value[:200]
	}
	return value
}

func isKnownStatus(status string) bool {
	switch status {
	case "open", "in_progress", "done", "cancelled":
		return true
	default:
		return false
	}
}

func writeJSON(writer http.ResponseWriter, request *http.Request, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	if request.Method == http.MethodHead {
		return
	}
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(value)
}

func writeJSONError(writer http.ResponseWriter, request *http.Request, status int, message string) {
	writeJSON(writer, request, status, map[string]string{"error": message})
}

func writeReadModelError(writer http.ResponseWriter, request *http.Request, err error) {
	if errors.Is(err, ErrNotFound) {
		writeJSONError(writer, request, http.StatusNotFound, "not found")
		return
	}
	writeJSONError(writer, request, http.StatusServiceUnavailable, "read model unavailable")
}

func (s *Server) renderTemplate(writer http.ResponseWriter, request *http.Request, status int, name string, value any) {
	var body bytes.Buffer
	if err := s.templates.ExecuteTemplate(&body, name, value); err != nil {
		s.renderError(writer, request, http.StatusInternalServerError, "Web UI unavailable", "The Web UI could not be rendered.", "/")
		return
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(status)
	if request.Method != http.MethodHead {
		_, _ = writer.Write(body.Bytes())
	}
}

func (s *Server) renderError(writer http.ResponseWriter, request *http.Request, status int, title, message, backURL string) {
	view := errorView{Title: title, Message: message, BackURL: backURL}
	s.renderTemplate(writer, request, status, "error.html", view)
}

type errorView struct {
	Title   string
	Message string
	BackURL string
}

type emptyReadModel struct{}

func (emptyReadModel) ListEpics(context.Context, EpicQuery) (EpicPage, error) {
	return EpicPage{Items: []Epic{}}, nil
}

func (emptyReadModel) ListBacklogs(context.Context, BacklogQuery) (BacklogPage, error) {
	return BacklogPage{Items: []Backlog{}}, nil
}

func (emptyReadModel) GetBacklog(context.Context, int64) (BacklogDetail, error) {
	return BacklogDetail{}, ErrNotFound
}

func (emptyReadModel) ListDependencies(context.Context, int64, PageQuery) (DependencyPage, error) {
	return DependencyPage{Dependencies: []Dependency{}, ReverseDependencies: []Dependency{}}, nil
}

func (emptyReadModel) ListEvents(context.Context, EventQuery) (EventPage, error) {
	return EventPage{Items: []Event{}}, nil
}

func nonNilEpics(items []Epic) []Epic {
	if items == nil {
		return []Epic{}
	}
	return items
}

func nonNilBacklogs(items []Backlog) []Backlog {
	if items == nil {
		return []Backlog{}
	}
	return items
}

func nonNilDependencies(items []Dependency) []Dependency {
	if items == nil {
		return []Dependency{}
	}
	return items
}

func nonNilEvents(items []Event) []Event {
	if items == nil {
		return []Event{}
	}
	return items
}

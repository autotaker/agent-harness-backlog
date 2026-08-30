package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	webstatic "github.com/autotaker/agent-harness-backlog/web/static"
	webtemplates "github.com/autotaker/agent-harness-backlog/web/templates"
)

const (
	defaultAddress = "127.0.0.1:4783"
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

// Server serves the read-only Web UI and its health check.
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
		if option == nil {
			panic("web: nil option")
		}
		option(&config)
	}
	if err := ValidateLoopbackAddress(config.address); err != nil {
		return nil, err
	}
	if isNilReadModel(provider) {
		panic("web: read model is nil")
	}

	templates, err := template.ParseFS(webtemplates.FS, "*.html")
	if err != nil {
		panic(fmt.Errorf("web: parse embedded templates: %w", err))
	}
	return &Server{
		provider:  provider,
		address:   config.address,
		templates: templates,
	}, nil
}

func isNilReadModel(provider ReadModel) bool {
	if provider == nil {
		return true
	}
	value := reflect.ValueOf(provider)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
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
		panic(fmt.Errorf("web: read embedded asset %q: %w", name, err))
	}
	writer.Header().Set("Content-Type", contentType)
	writer.Header().Set("Cache-Control", "no-cache")
	writer.WriteHeader(http.StatusOK)
	if request.Method != http.MethodHead {
		_, _ = writer.Write(data)
	}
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

func (s *Server) renderTemplate(writer http.ResponseWriter, request *http.Request, status int, name string, value any) {
	var body bytes.Buffer
	if err := s.templates.ExecuteTemplate(&body, name, value); err != nil {
		panic(fmt.Errorf("web: execute embedded template %q: %w", name, err))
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

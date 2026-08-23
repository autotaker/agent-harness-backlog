// Package cli contains the command-line adapter for Agent Backlog.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/autotaker/agent-harness-backlog/internal/app"
	"github.com/autotaker/agent-harness-backlog/internal/domain"
	"github.com/autotaker/agent-harness-backlog/internal/output"
	"github.com/autotaker/agent-harness-backlog/internal/store/sqlite"
	"github.com/autotaker/agent-harness-backlog/internal/web"
)

// ExitError carries the stable CLI exit code for an operation failure.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }

type config struct {
	db      string
	actor   string
	format  output.Format
	verbose bool
	quiet   bool
	noColor bool
}

const (
	defaultDBDir      = ".backlog"
	defaultDBFilename = "backlog.db"
)

// Run executes one CLI command. Successful data is written to stdout and
// diagnostics are written to stderr.
func Run(args []string, stdout, stderr io.Writer) error {
	cfg, rest, err := parseGlobal(args)
	if err != nil {
		return exit(2, err)
	}
	if len(rest) == 0 {
		_, _ = io.WriteString(stdout, usage)
		return nil
	}
	cfg, rest, err = extractOutputFlags(rest, cfg)
	if err != nil {
		return exit(2, err)
	}
	if cfg.format == "" {
		cfg.format = output.FormatTable
	}
	if rest[0] == "init" {
		return runInit(rest[1:], cfg, stdout)
	}
	if rest[0] == "serve" {
		return runServe(rest[1:], cfg, stderr)
	}
	ctx := context.Background()
	if rest[0] == "query" {
		return runQuery(ctx, rest[1:], cfg, stdout, stderr)
	}
	store, service, closeFn, err := openService(cfg, false)
	if err != nil {
		return exit(6, err)
	}
	defer closeFn()
	_ = store
	if cfg.verbose {
		_, _ = fmt.Fprintf(stderr, "db: %s\n", databasePath(cfg.db))
	}
	switch rest[0] {
	case "epic":
		return runEpic(ctx, service, rest[1:], cfg, stdout)
	case "create":
		return runCreateBacklog(ctx, service, rest[1:], cfg, stdout)
	case "show":
		return runShow(ctx, service, rest[1:], cfg, stdout)
	case "list":
		return runList(ctx, service, rest[1:], cfg, stdout)
	case "update":
		return runUpdateBacklog(ctx, service, rest[1:], cfg, stdout)
	case "assign", "unassign":
		return runAssign(ctx, service, rest[0], rest[1:], cfg, stdout)
	case "start", "release", "complete", "cancel", "reopen":
		return runLifecycle(ctx, service, rest[0], rest[1:], cfg, stdout)
	case "dependency":
		return runDependency(ctx, service, rest[1:], cfg, stdout)
	case "comment":
		return runComment(ctx, service, rest[1:], cfg, stdout)
	case "events":
		return runEvents(ctx, service, rest[1:], cfg, stdout)
	default:
		return exit(2, fmt.Errorf("unknown command %q\n\n%s", rest[0], usage))
	}
}

func extractOutputFlags(args []string, cfg config) (config, []string, error) {
	filtered := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "--json":
			cfg.format = output.FormatJSON
		case arg == "--format":
			if index+1 >= len(args) {
				return cfg, nil, errors.New("option --format requires a value")
			}
			cfg.format = output.Format(args[index+1])
			index++
		case strings.HasPrefix(arg, "--format="):
			cfg.format = output.Format(strings.TrimPrefix(arg, "--format="))
		default:
			filtered = append(filtered, arg)
		}
	}
	return cfg, filtered, validateFormat(cfg.format)
}

func parseGlobal(args []string) (config, []string, error) {
	cfg := config{}
	for len(args) > 0 {
		if !strings.HasPrefix(args[0], "-") || args[0] == "-" {
			break
		}
		name, value, consumed, err := option(args, 0)
		if err != nil {
			return cfg, nil, err
		}
		switch name {
		case "db":
			cfg.db = value
		case "actor":
			cfg.actor = value
		case "format":
			cfg.format = output.Format(value)
		case "json":
			cfg.format = output.FormatJSON
		case "verbose":
			cfg.verbose = true
		case "quiet":
			cfg.quiet = true
		case "no-color":
			cfg.noColor = true
		default:
			return cfg, nil, fmt.Errorf("unknown global option %q", name)
		}
		args = args[consumed:]
	}
	return cfg, args, validateFormat(cfg.format)
}

func option(args []string, index int) (string, string, int, error) {
	arg := strings.TrimLeft(args[index], "-")
	if arg == "" {
		return "", "", 0, errors.New("invalid option")
	}
	if strings.Contains(arg, "=") {
		parts := strings.SplitN(arg, "=", 2)
		return parts[0], parts[1], 1, nil
	}
	name := arg
	needsValue := name == "db" || name == "actor" || name == "format"
	if needsValue {
		if index+1 >= len(args) {
			return "", "", 0, fmt.Errorf("option --%s requires a value", name)
		}
		return name, args[index+1], 2, nil
	}
	return name, "", 1, nil
}

func validateFormat(format output.Format) error {
	if format == "" {
		return nil
	}
	switch format {
	case output.FormatTable, output.FormatJSON, output.FormatJSONL, output.FormatCSV:
		return nil
	default:
		return fmt.Errorf("unsupported format %q", format)
	}
}

func runInit(args []string, cfg config, stdout io.Writer) error {
	fs := newFlagSet("init")
	root := fs.String("root", ".", "project root")
	if err := fs.Parse(args); err != nil {
		return exit(2, err)
	}
	if fs.NArg() != 0 {
		return exit(2, errors.New("init accepts no positional arguments"))
	}
	path := cfg.db
	if path == "" {
		path = defaultDBPath(*root)
	}
	store, err := sqlite.OpenWriter(path)
	if err != nil {
		return exit(6, err)
	}
	defer store.Close()
	if err := store.Migrate(context.Background()); err != nil {
		return exit(7, err)
	}
	if cfg.format == output.FormatJSON {
		return output.WriteJSONValue(stdout, map[string]any{"db": path, "initialized": true})
	}
	if !cfg.quiet {
		_, err = fmt.Fprintln(stdout, path)
	}
	return err
}

func openService(cfg config, readOnly bool) (*sqlite.Store, *app.Service, func(), error) {
	path := resolveDB(cfg.db)
	var store *sqlite.Store
	var err error
	if readOnly {
		store, err = sqlite.OpenReadOnly(path)
	} else {
		store, err = sqlite.OpenWriter(path)
	}
	if err != nil {
		return nil, nil, func() {}, err
	}
	actor, actorErr := domain.ResolveActor(cfg.actor)
	_ = actor
	if actorErr != nil && cfg.actor != "" {
		store.Close()
		return nil, nil, func() {}, actorErr
	}
	return store, app.New(store, nil), func() { _ = store.Close() }, nil
}

func resolveDB(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if env := os.Getenv("BACKLOG_DB"); env != "" {
		return env
	}
	directory, err := os.Getwd()
	if err != nil {
		return defaultDBPath(".")
	}
	for {
		candidate := defaultDBPath(directory)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			break
		}
		directory = parent
	}
	return defaultDBPath(".")
}

func databasePath(explicit string) string { return resolveDB(explicit) }

func defaultDBPath(root string) string { return filepath.Join(root, defaultDBDir, defaultDBFilename) }

func runEpic(ctx context.Context, service *app.Service, args []string, cfg config, stdout io.Writer) error {
	if len(args) == 0 {
		return exit(2, errors.New("epic requires create, show, list, or update"))
	}
	switch args[0] {
	case "create":
		fs := newFlagSet("epic create")
		title := fs.String("title", "", "title")
		desc := fs.String("short-description", "", "short description")
		if err := fs.Parse(args[1:]); err != nil {
			return exit(2, err)
		}
		if *title == "" {
			return exit(2, errors.New("--title is required"))
		}
		var short *string
		if fs.Lookup("short-description") != nil && fs.Lookup("short-description").Value.String() != "" {
			short = desc
		}
		epic, err := service.CreateEpic(ctx, app.CreateEpicInput{Title: *title, ShortDescription: short})
		if err != nil {
			return classify(err)
		}
		return writeEpic(stdout, cfg, epic)
	case "show":
		if len(args) != 2 {
			return exit(2, errors.New("epic show requires an id"))
		}
		id, err := parseID(args[1], "EP-")
		if err != nil {
			return exit(2, err)
		}
		epic, err := service.GetEpic(ctx, id)
		if err != nil {
			return classify(err)
		}
		return writeEpic(stdout, cfg, epic)
	case "list":
		epics, err := service.ListEpics(ctx)
		if err != nil {
			return classify(err)
		}
		return writeEpics(stdout, cfg, epics)
	case "update":
		if len(args) < 2 {
			return exit(2, errors.New("epic update requires an id"))
		}
		id, err := parseID(args[1], "EP-")
		if err != nil {
			return exit(2, err)
		}
		fs := newFlagSet("epic update")
		title := fs.String("title", "", "title")
		desc := fs.String("short-description", "", "short description")
		if err := fs.Parse(args[2:]); err != nil {
			return exit(2, err)
		}
		var titlePtr *string
		if *title != "" {
			titlePtr = title
		}
		input := app.UpdateEpicInput{Title: titlePtr, ShortDescription: desc, ShortDescriptionProvided: fs.Lookup("short-description").Value.String() != ""}
		epic, err := service.UpdateEpic(ctx, id, input)
		if err != nil {
			return classify(err)
		}
		return writeEpic(stdout, cfg, epic)
	default:
		return exit(2, fmt.Errorf("unknown epic command %q", args[0]))
	}
}

func runCreateBacklog(ctx context.Context, service *app.Service, args []string, cfg config, stdout io.Writer) error {
	fs := newFlagSet("create")
	epic := fs.String("epic", "", "Epic id")
	title := fs.String("title", "", "title")
	description := fs.String("description", "", "description")
	actor := fs.String("actor", cfg.actor, "actor")
	assignee := fs.String("assignee", "", "assignee")
	if err := fs.Parse(args); err != nil {
		return exit(2, err)
	}
	epicID, err := parseID(*epic, "EP-")
	if err != nil {
		return exit(2, fmt.Errorf("--epic: %w", err))
	}
	resolved, err := resolveActor(*actor)
	if err != nil {
		return exit(2, err)
	}
	var assigned *string
	if *assignee != "" {
		assigned = assignee
	}
	result, err := service.CreateBacklog(ctx, app.CreateBacklogInput{EpicID: epicID, Title: *title, Description: *description, Actor: resolved, Assignee: assigned})
	if err != nil {
		return classify(err)
	}
	return writeMutation(stdout, cfg, result)
}

func runShow(ctx context.Context, service *app.Service, args []string, cfg config, stdout io.Writer) error {
	if len(args) != 1 {
		return exit(2, errors.New("show requires a backlog id"))
	}
	id, err := parseID(args[0], "BL-")
	if err != nil {
		return exit(2, err)
	}
	backlog, err := service.GetBacklog(ctx, id)
	if err != nil {
		return classify(err)
	}
	return writeBacklog(stdout, cfg, backlog)
}

func runList(ctx context.Context, service *app.Service, args []string, cfg config, stdout io.Writer) error {
	fs := newFlagSet("list")
	epic := fs.String("epic", "", "Epic id")
	status := multiFlag{}
	fs.Var(&status, "status", "status")
	assignee := fs.String("assignee", "", "assignee")
	unassigned := fs.Bool("unassigned", false, "unassigned only")
	actionable := fs.Bool("actionable", false, "actionable only")
	blocked := fs.Bool("blocked", false, "blocked only")
	active := fs.Bool("active", false, "active only")
	if err := fs.Parse(args); err != nil {
		return exit(2, err)
	}
	filter := sqlite.BacklogFilter{Unassigned: *unassigned, Active: *active}
	if *epic != "" {
		id, err := parseID(*epic, "EP-")
		if err != nil {
			return exit(2, err)
		}
		filter.EpicID = &id
	}
	if *assignee != "" {
		filter.Assignee = assignee
	}
	for _, value := range status.values {
		filter.Statuses = append(filter.Statuses, domain.Status(value))
	}
	if *actionable && *blocked {
		return exit(2, errors.New("--actionable and --blocked are mutually exclusive"))
	}
	if *actionable {
		v := domain.AvailabilityActionable
		filter.Availability = &v
	}
	if *blocked {
		v := domain.AvailabilityBlocked
		filter.Availability = &v
	}
	backlogs, err := service.ListBacklogs(ctx, filter)
	if err != nil {
		return classify(err)
	}
	return writeBacklogs(stdout, cfg, backlogs)
}

func runUpdateBacklog(ctx context.Context, service *app.Service, args []string, cfg config, stdout io.Writer) error {
	if len(args) < 1 {
		return exit(2, errors.New("update requires a backlog id"))
	}
	id, err := parseID(args[0], "BL-")
	if err != nil {
		return exit(2, err)
	}
	fs := newFlagSet("update")
	title := fs.String("title", "", "title")
	desc := fs.String("description", "", "description")
	epic := fs.String("epic", "", "Epic id")
	actor := fs.String("actor", cfg.actor, "actor")
	version := fs.Int64("if-version", 0, "expected version")
	if err := fs.Parse(args[1:]); err != nil {
		return exit(2, err)
	}
	resolved, err := resolveActor(*actor)
	if err != nil {
		return exit(2, err)
	}
	input := app.UpdateBacklogInput{BacklogID: id, Actor: resolved}
	if *title != "" {
		input.Title = title
	}
	if *desc != "" {
		input.Description = desc
	}
	if *epic != "" {
		v, e := parseID(*epic, "EP-")
		if e != nil {
			return exit(2, e)
		}
		input.EpicID = &v
	}
	if *version > 0 {
		input.IfVersion = version
	}
	result, err := service.UpdateBacklog(ctx, input)
	if err != nil {
		return classify(err)
	}
	return writeMutation(stdout, cfg, result)
}

func runAssign(ctx context.Context, service *app.Service, command string, args []string, cfg config, stdout io.Writer) error {
	if len(args) < 1 {
		return exit(2, fmt.Errorf("%s requires a backlog id", command))
	}
	id, err := parseID(args[0], "BL-")
	if err != nil {
		return exit(2, err)
	}
	fs := newFlagSet(command)
	actor := fs.String("actor", cfg.actor, "actor")
	version := fs.Int64("if-version", 0, "expected version")
	assignee := fs.String("assignee", "", "assignee")
	if command == "assign" && len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		assignee = &args[1]
		args = args[:1]
	}
	if err := fs.Parse(args[1:]); err != nil {
		return exit(2, err)
	}
	resolved, err := resolveActor(*actor)
	if err != nil {
		return exit(2, err)
	}
	var ver *int64
	if *version > 0 {
		ver = version
	}
	var result app.MutationResult
	if command == "assign" {
		if *assignee == "" {
			return exit(2, errors.New("assign requires an assignee"))
		}
		result, err = service.Assign(ctx, app.AssignInput{BacklogID: id, Actor: resolved, Assignee: *assignee, IfVersion: ver})
	} else {
		result, err = service.Unassign(ctx, id, resolved, ver)
	}
	if err != nil {
		return classify(err)
	}
	return writeMutation(stdout, cfg, result)
}

func runLifecycle(ctx context.Context, service *app.Service, command string, args []string, cfg config, stdout io.Writer) error {
	if len(args) < 1 {
		return exit(2, fmt.Errorf("%s requires a backlog id", command))
	}
	id, err := parseID(args[0], "BL-")
	if err != nil {
		return exit(2, err)
	}
	fs := newFlagSet(command)
	actor := fs.String("actor", cfg.actor, "actor")
	reason := fs.String("reason", "", "reason")
	version := fs.Int64("if-version", 0, "expected version")
	unassign := fs.Bool("unassign", false, "unassign on release")
	if err := fs.Parse(args[1:]); err != nil {
		return exit(2, err)
	}
	resolved, err := resolveActor(*actor)
	if err != nil {
		return exit(2, err)
	}
	var ver *int64
	if *version > 0 {
		ver = version
	}
	input := app.LifecycleInput{BacklogID: id, Actor: resolved, IfVersion: ver, Unassign: *unassign}
	if *reason != "" {
		input.Reason = reason
	}
	var result app.MutationResult
	switch command {
	case "start":
		result, err = service.Start(ctx, input)
	case "release":
		result, err = service.Release(ctx, input)
	case "complete":
		result, err = service.Complete(ctx, input)
	case "cancel":
		result, err = service.Cancel(ctx, input)
	case "reopen":
		result, err = service.Reopen(ctx, input)
	}
	if err != nil {
		return classify(err)
	}
	return writeMutation(stdout, cfg, result)
}

func runDependency(ctx context.Context, service *app.Service, args []string, cfg config, stdout io.Writer) error {
	if len(args) < 1 {
		return exit(2, errors.New("dependency requires add, remove, or list"))
	}
	command := args[0]
	if command == "list" {
		if len(args) != 2 {
			return exit(2, errors.New("dependency list requires an id"))
		}
		id, err := parseID(args[1], "BL-")
		if err != nil {
			return exit(2, err)
		}
		deps, err := service.ListDependencies(ctx, id)
		if err != nil {
			return classify(err)
		}
		return writeDependencies(stdout, cfg, deps)
	}
	if len(args) < 2 {
		return exit(2, fmt.Errorf("dependency %s requires an id", command))
	}
	id, err := parseID(args[1], "BL-")
	if err != nil {
		return exit(2, err)
	}
	fs := newFlagSet("dependency")
	on := fs.String("on", "", "dependency id")
	actor := fs.String("actor", cfg.actor, "actor")
	version := fs.Int64("if-version", 0, "expected version")
	if err := fs.Parse(args[2:]); err != nil {
		return exit(2, err)
	}
	onID, err := parseID(*on, "BL-")
	if err != nil {
		return exit(2, err)
	}
	resolved, err := resolveActor(*actor)
	if err != nil {
		return exit(2, err)
	}
	var ver *int64
	if *version > 0 {
		ver = version
	}
	input := app.DependencyInput{BacklogID: id, DependsOnID: onID, Actor: resolved, IfVersion: ver}
	var result app.MutationResult
	if command == "add" {
		result, err = service.AddDependency(ctx, input)
	} else if command == "remove" {
		result, err = service.RemoveDependency(ctx, input)
	} else {
		return exit(2, fmt.Errorf("unknown dependency command %q", command))
	}
	if err != nil {
		return classify(err)
	}
	return writeMutation(stdout, cfg, result)
}

func runComment(ctx context.Context, service *app.Service, args []string, cfg config, stdout io.Writer) error {
	if len(args) < 2 {
		return exit(2, errors.New("comment requires id and body"))
	}
	id, err := parseID(args[0], "BL-")
	if err != nil {
		return exit(2, err)
	}
	body := args[1]
	fs := newFlagSet("comment")
	actor := fs.String("actor", cfg.actor, "actor")
	kind := fs.String("kind", "", "kind")
	version := fs.Int64("if-version", 0, "expected version")
	if err := fs.Parse(args[2:]); err != nil {
		return exit(2, err)
	}
	resolved, err := resolveActor(*actor)
	if err != nil {
		return exit(2, err)
	}
	var k *domain.CommentKind
	if *kind != "" {
		v := domain.CommentKind(*kind)
		k = &v
	}
	var ver *int64
	if *version > 0 {
		ver = version
	}
	result, err := service.Comment(ctx, app.CommentInput{BacklogID: id, Actor: resolved, Body: body, Kind: k, IfVersion: ver})
	if err != nil {
		return classify(err)
	}
	return writeMutation(stdout, cfg, result)
}

func runEvents(ctx context.Context, service *app.Service, args []string, cfg config, stdout io.Writer) error {
	fs := newFlagSet("events")
	epic := fs.String("epic", "", "Epic id")
	backlog := fs.String("backlog", "", "Backlog id")
	actor := fs.String("actor", "", "actor")
	typ := fs.String("type", "", "event type")
	since := fs.String("since", "", "since")
	until := fs.String("until", "", "until")
	if err := fs.Parse(args); err != nil {
		return exit(2, err)
	}
	filter := sqlite.EventFilter{}
	if *epic != "" {
		v, e := parseID(*epic, "EP-")
		if e != nil {
			return exit(2, e)
		}
		filter.EpicID = &v
	}
	if *backlog != "" {
		v, e := parseID(*backlog, "BL-")
		if e != nil {
			return exit(2, e)
		}
		filter.BacklogID = &v
	}
	if *actor != "" {
		filter.Actor = actor
	}
	if *typ != "" {
		v := domain.EventType(*typ)
		filter.EventType = &v
	}
	if *since != "" {
		filter.Since = since
	}
	if *until != "" {
		filter.Until = until
	}
	events, err := service.Events(ctx, filter)
	if err != nil {
		return classify(err)
	}
	return writeEvents(stdout, cfg, events)
}

func runQuery(ctx context.Context, args []string, cfg config, stdout, stderr io.Writer) error {
	fs := newFlagSet("query")
	format := fs.String("format", string(cfg.format), "format")
	jsonFlag := fs.Bool("json", cfg.format == output.FormatJSON, "JSON")
	maxRows := fs.Int("max-rows", 0, "maximum rows")
	statement := fs.String("sql", "", "SQL statement")
	file := fs.String("file", "", "SQL file")
	db := fs.String("db", cfg.db, "database")
	if err := fs.Parse(args); err != nil {
		return exit(2, err)
	}
	if fs.NArg() > 0 && *statement == "" {
		*statement = fs.Arg(0)
	}
	if *file != "" {
		data, err := os.ReadFile(*file)
		if err != nil {
			return exit(2, err)
		}
		*statement = string(data)
	}
	if *statement == "" {
		return exit(2, errors.New("query requires SQL or --file"))
	}
	fmtValue := output.Format(*format)
	if *jsonFlag {
		fmtValue = output.FormatJSON
	}
	if err := validateFormat(fmtValue); err != nil {
		return exit(2, err)
	}
	store, _, closeFn, err := openService(config{db: *db}, true)
	if err != nil {
		return exit(6, err)
	}
	defer closeFn()
	result, err := store.Query(ctx, *statement, sqlite.QueryOptions{MaxRows: *maxRows})
	if err != nil {
		return exit(6, err)
	}
	rows := &materializedRows{columns: result.Columns, data: result.Rows}
	if err := output.Write(stdout, rows, fmtValue); err != nil {
		return exit(6, err)
	}
	if result.Truncated {
		_, _ = fmt.Fprintln(stderr, "QUERY_TRUNCATED")
	}
	return nil
}

func runServe(args []string, cfg config, stderr io.Writer) error {
	fs := newFlagSet("serve")
	addr := fs.String("addr", "127.0.0.1:4783", "listen address")
	if err := fs.Parse(args); err != nil {
		return exit(2, err)
	}
	store, service, closeFn, err := openService(cfg, false)
	if err != nil {
		return exit(6, err)
	}
	defer closeFn()
	provider := newWebProvider(service, store)
	server, err := web.NewServer(provider, web.WithAddress(*addr))
	if err != nil {
		return exit(2, err)
	}
	_, _ = fmt.Fprintf(stderr, "listening on http://%s\n", server.Address())
	return server.ListenAndServe()
}

func resolveActor(value string) (string, error) { return domain.ResolveActor(value) }
func parseID(value, prefix string) (int64, error) {
	value = strings.TrimSpace(value)
	if len(value) >= len(prefix) && strings.EqualFold(value[:len(prefix)], prefix) {
		value = value[len(prefix):]
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id %q", value)
	}
	return id, nil
}
func classify(err error) error {
	if errors.Is(err, sqlite.ErrNotFound) || errors.Is(err, domain.ErrInvalidInput) {
		if errors.Is(err, sqlite.ErrNotFound) {
			return exit(3, err)
		}
		return exit(2, err)
	}
	if errors.Is(err, sqlite.ErrVersionConflict) || errors.Is(err, domain.ErrAssigneeConflict) {
		return exit(4, err)
	}
	if errors.Is(err, domain.ErrInvalidTransition) || errors.Is(err, domain.ErrDependenciesUnsatisfied) || errors.Is(err, domain.ErrDependencyCycle) || errors.Is(err, domain.ErrSelfDependency) || errors.Is(err, domain.ErrCrossEpicDependency) || errors.Is(err, domain.ErrCancelledDependency) {
		return exit(5, err)
	}
	return exit(6, err)
}
func exit(code int, err error) error { return &ExitError{Code: code, Err: err} }
func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

type multiFlag struct{ values []string }

func (f *multiFlag) String() string     { return strings.Join(f.values, ",") }
func (f *multiFlag) Set(v string) error { f.values = append(f.values, v); return nil }

type materializedRows struct {
	columns []string
	data    [][]any
	index   int
}

func (r *materializedRows) Columns() ([]string, error) { return r.columns, nil }
func (r *materializedRows) Next() bool                 { return r.index < len(r.data) }
func (r *materializedRows) Scan(dest ...any) error {
	row := r.data[r.index]
	r.index++
	if len(dest) != len(row) {
		return errors.New("scan column count mismatch")
	}
	for i := range dest {
		p, ok := dest[i].(*any)
		if !ok {
			return errors.New("scan destination must be *any")
		}
		*p = row[i]
	}
	return nil
}
func (r *materializedRows) Err() error   { return nil }
func (r *materializedRows) Close() error { return nil }

type epicView struct {
	ID               int64   `json:"id"`
	Title            string  `json:"title"`
	ShortDescription *string `json:"short_description"`
	CreatedAt        string  `json:"created_at"`
	UpdatedAt        string  `json:"updated_at"`
	BacklogCount     int64   `json:"backlog_count"`
	DoneCount        int64   `json:"done_count"`
	CancelledCount   int64   `json:"cancelled_count"`
	DerivedState     string  `json:"derived_state"`
}
type backlogView struct {
	ID                         int64                `json:"id"`
	EpicID                     int64                `json:"epic_id"`
	EpicTitle                  string               `json:"epic_title"`
	Title                      string               `json:"title"`
	Description                string               `json:"description"`
	Status                     domain.Status        `json:"status"`
	Availability               *domain.Availability `json:"availability"`
	UnsatisfiedDependencyCount int64                `json:"unsatisfied_dependency_count"`
	CreatedBy                  string               `json:"created_by"`
	Assignee                   *string              `json:"assignee"`
	Version                    int64                `json:"version"`
	CreatedAt                  string               `json:"created_at"`
	UpdatedAt                  string               `json:"updated_at"`
	ClosedAt                   *string              `json:"closed_at"`
}
type eventView struct {
	ID             int64            `json:"id"`
	BacklogID      int64            `json:"backlog_id"`
	EpicID         int64            `json:"epic_id"`
	BacklogTitle   string           `json:"backlog_title"`
	Sequence       int64            `json:"sequence"`
	EventType      domain.EventType `json:"event_type"`
	PayloadVersion int              `json:"payload_version"`
	Actor          string           `json:"actor"`
	OccurredAt     string           `json:"occurred_at"`
	Payload        json.RawMessage  `json:"payload"`
}
type mutationView struct {
	Backlog backlogView `json:"backlog"`
	Events  []eventView `json:"events"`
}

func timeString(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func toEpic(e domain.Epic) epicView {
	return epicView{e.ID, e.Title, e.ShortDescription, timeString(e.CreatedAt), timeString(e.UpdatedAt), e.BacklogCount, e.DoneCount, e.CancelledCount, e.DerivedState}
}
func toBacklog(b domain.Backlog) backlogView {
	var closed *string
	if b.ClosedAt != nil {
		v := timeString(*b.ClosedAt)
		closed = &v
	}
	return backlogView{b.ID, b.EpicID, b.EpicTitle, b.Title, b.Description, b.Status, b.Availability, b.UnsatisfiedDependencyCount, b.CreatedBy, b.Assignee, b.Version, timeString(b.CreatedAt), timeString(b.UpdatedAt), closed}
}
func toEvent(e domain.Event) eventView {
	return eventView{e.ID, e.BacklogID, e.EpicID, e.BacklogTitle, e.Sequence, e.EventType, e.PayloadVersion, e.Actor, timeString(e.OccurredAt), json.RawMessage(e.Payload)}
}
func writeEpic(w io.Writer, c config, e domain.Epic) error {
	if c.format == output.FormatJSON {
		return output.WriteJSONValue(w, toEpic(e))
	}
	_, err := fmt.Fprintf(w, "EP-%d\t%s\t%s\n", e.ID, e.Title, e.DerivedState)
	return err
}
func writeEpics(w io.Writer, c config, es []domain.Epic) error {
	if c.format == output.FormatJSON {
		v := make([]epicView, len(es))
		for i, e := range es {
			v[i] = toEpic(e)
		}
		return output.WriteJSONValue(w, v)
	}
	_, err := fmt.Fprintln(w, "ID\tTITLE\tSTATE\tBACKLOGS")
	for _, e := range es {
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "EP-%d\t%s\t%s\t%d\n", e.ID, e.Title, e.DerivedState, e.BacklogCount); err != nil {
			return err
		}
	}
	return nil
}
func writeBacklog(w io.Writer, c config, b domain.Backlog) error {
	if c.format == output.FormatJSON {
		return output.WriteJSONValue(w, toBacklog(b))
	}
	_, err := fmt.Fprintf(w, "BL-%d\t%s\t%s\n", b.ID, b.Status, b.Title)
	return err
}
func writeBacklogs(w io.Writer, c config, bs []domain.Backlog) error {
	if c.format == output.FormatJSON {
		v := make([]backlogView, len(bs))
		for i, b := range bs {
			v[i] = toBacklog(b)
		}
		return output.WriteJSONValue(w, v)
	}
	_, err := fmt.Fprintln(w, "ID\tEPIC\tTITLE\tSTATUS\tAVAILABILITY\tASSIGNEE")
	for _, b := range bs {
		if err != nil {
			return err
		}
		availability := ""
		if b.Availability != nil {
			availability = string(*b.Availability)
		}
		assignee := ""
		if b.Assignee != nil {
			assignee = *b.Assignee
		}
		if _, err = fmt.Fprintf(w, "BL-%d\tEP-%d\t%s\t%s\t%s\t%s\n", b.ID, b.EpicID, b.Title, b.Status, availability, assignee); err != nil {
			return err
		}
	}
	return nil
}
func writeMutation(w io.Writer, c config, r app.MutationResult) error {
	v := mutationView{Backlog: toBacklog(r.Backlog), Events: make([]eventView, len(r.Events))}
	for i, e := range r.Events {
		v.Events[i] = toEvent(e)
	}
	if c.format == output.FormatJSON {
		return output.WriteJSONValue(w, v)
	}
	_, err := fmt.Fprintf(w, "BL-%d\t%s\tversion %d\n", r.Backlog.ID, r.Backlog.Status, r.Backlog.Version)
	return err
}
func writeEvents(w io.Writer, c config, es []domain.Event) error {
	if c.format == output.FormatJSON {
		v := make([]eventView, len(es))
		for i, e := range es {
			v[i] = toEvent(e)
		}
		return output.WriteJSONValue(w, v)
	}
	_, err := fmt.Fprintln(w, "ID\tBACKLOG\tEVENT\tACTOR\tOCCURRED")
	for _, e := range es {
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "%d\tBL-%d\t%s\t%s\t%s\n", e.ID, e.BacklogID, e.EventType, e.Actor, timeString(e.OccurredAt)); err != nil {
			return err
		}
	}
	return nil
}
func writeDependencies(w io.Writer, c config, ds []domain.Dependency) error {
	if c.format == output.FormatJSON {
		return output.WriteJSONValue(w, ds)
	}
	_, err := fmt.Fprintln(w, "BACKLOG\tDEPENDS_ON\tSTATUS\tSATISFIED")
	for _, d := range ds {
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "BL-%d\tBL-%d\t%s\t%t\n", d.BacklogID, d.DependsOnID, d.DependsOnStatus, d.Satisfied); err != nil {
			return err
		}
	}
	return nil
}

const usage = `Usage:
  backlog init [--root <dir>]
  backlog epic create|show|list|update
  backlog create|show|list|update
  backlog start|release|complete|cancel|reopen <backlog-id>
  backlog dependency add|remove|list
  backlog assign|unassign <backlog-id>
  backlog comment <backlog-id> <body>
  backlog events [filters]
  backlog query '<select-or-with-statement>'
  backlog serve [--addr 127.0.0.1:4783]
`

// keep imports used by the Web adapter in the follow-up integration file.
var _ = user.Current
var _ = web.ErrInvalidAddress

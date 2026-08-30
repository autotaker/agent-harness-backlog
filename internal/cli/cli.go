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
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/autotaker/agent-harness-backlog/internal/app"
	"github.com/autotaker/agent-harness-backlog/internal/domain"
	gitboundary "github.com/autotaker/agent-harness-backlog/internal/git"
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
	db                string
	actor             string
	format            output.Format
	formatSet         bool
	formatOptionSet   bool
	jsonOptionSet     bool
	outputOptionCount int
	verbose           bool
	quiet             bool
	noColor           bool
}

const (
	defaultDBDir      = ".backlog"
	defaultDBFilename = "backlog.db"
)

var errDatabaseNotInitialized = errors.New("database is not initialized")

type commandExecution struct {
	ctx     context.Context
	cfg     config
	stdout  io.Writer
	stderr  io.Writer
	command *commandDefinition
	service *app.Service
	store   *sqlite.Store
	version VersionInfo
}

// Run executes one CLI command. Successful data is written to stdout and
// diagnostics are written to stderr.
func Run(args []string, stdout, stderr io.Writer) error {
	return RunWithVersion(args, stdout, stderr, VersionInfo{
		Version:   "dev",
		Commit:    "unknown",
		BuildTime: "unknown",
	})
}

// RunWithVersion executes one CLI command with linker-provided build metadata.
func RunWithVersion(args []string, stdout, stderr io.Writer, version VersionInfo) error {
	cfg, rest, err := parseGlobal(args)
	if err != nil {
		return exit(2, err)
	}
	cfg, rest, err = extractOutputFlags(rest, cfg)
	if err != nil {
		return exit(2, err)
	}
	if cfg.format == "" {
		cfg.format = output.FormatTable
	}
	if len(rest) == 0 {
		return runHelpPath(nil, cfg, stdout)
	}
	if rest[0] == "help" {
		if len(rest) >= 2 && (rest[len(rest)-1] == "--help" || rest[len(rest)-1] == "-h") {
			path := rest[1 : len(rest)-1]
			if len(path) == 0 {
				path = []string{"help"}
			}
			return runHelpPath(path, cfg, stdout)
		}
		return runHelpPath(rest[1:], cfg, stdout)
	}
	if rest[0] == "--help" || rest[0] == "-h" {
		if len(rest) != 1 {
			return exit(2, errors.New("root help aliases do not accept arguments"))
		}
		return runHelpPath(nil, cfg, stdout)
	}
	for index, arg := range rest {
		if arg != "--help" && arg != "-h" {
			continue
		}
		if index != len(rest)-1 {
			return exit(2, errors.New("help aliases must be the final argument"))
		}
		return runHelpPath(rest[:index], cfg, stdout)
	}

	command, commandArgs, ok := commands().executable(rest)
	if !ok {
		if command == commands().root {
			return exit(2, fmt.Errorf("unknown command %q", rest[0]))
		}
		return exit(2, fmt.Errorf("unknown command %q", rest[len(rest)-1]))
	}
	if command.kind != commandLeaf {
		return exit(2, fmt.Errorf("%s requires a subcommand", strings.Join(command.path, " ")))
	}
	if command.runner == nil {
		panic(fmt.Sprintf("command %q is not executable", strings.Join(command.path, " ")))
	}
	execution := &commandExecution{
		ctx:     context.Background(),
		cfg:     cfg,
		stdout:  stdout,
		stderr:  stderr,
		command: command,
		version: version,
	}
	if command.database == databaseWriter {
		store, service, closeFn, openErr := openService(cfg, false)
		if openErr != nil {
			return classifyDatabaseResolution(openErr)
		}
		defer closeFn()
		execution.store = store
		execution.service = service
		if cfg.verbose {
			path, pathErr := databasePath(cfg.db)
			if pathErr != nil {
				return exit(6, pathErr)
			}
			_, _ = fmt.Fprintf(stderr, "db: %s\n", path)
		}
	}
	return command.runner(execution, commandArgs)
}

func extractOutputFlags(args []string, cfg config) (config, []string, error) {
	filtered := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "--json":
			if err := setOutputFormat(&cfg, "json", true); err != nil {
				return cfg, nil, err
			}
		case arg == "--format":
			if index+1 >= len(args) || strings.HasPrefix(args[index+1], "-") {
				return cfg, nil, errors.New("option --format requires a value")
			}
			if err := setOutputFormat(&cfg, args[index+1], false); err != nil {
				return cfg, nil, err
			}
			index++
		case strings.HasPrefix(arg, "--format="):
			if err := setOutputFormat(&cfg, strings.TrimPrefix(arg, "--format="), false); err != nil {
				return cfg, nil, err
			}
		default:
			filtered = append(filtered, arg)
		}
	}
	return cfg, filtered, validateFormat(cfg.format)
}

func parseGlobal(args []string) (config, []string, error) {
	cfg := config{}
	for len(args) > 0 {
		if args[0] == "--help" || args[0] == "-h" {
			break
		}
		if !strings.HasPrefix(args[0], "-") || args[0] == "-" {
			break
		}
		name, value, consumed, err := option(args, 0)
		if err != nil {
			return cfg, nil, err
		}
		definition, ok := commands().globalOption(name)
		if !ok {
			return cfg, nil, fmt.Errorf("unknown global option %q", name)
		}
		if definition.applyGlobal != nil {
			if err := definition.applyGlobal(&cfg, value); err != nil {
				return cfg, nil, err
			}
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
	definition, known := commands().globalOption(name)
	needsValue := known && definition.kind != optionBool
	if needsValue {
		if index+1 >= len(args) || strings.HasPrefix(args[index+1], "-") {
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

func setOutputFormat(cfg *config, value string, jsonAlias bool) error {
	if cfg.outputOptionCount > 0 {
		return errors.New("multiple output options are not allowed")
	}
	if value == "" {
		return errors.New("unsupported format \"\"")
	}
	if err := validateFormat(output.Format(value)); err != nil {
		return err
	}
	cfg.format = output.Format(value)
	cfg.formatSet = true
	cfg.outputOptionCount++
	if jsonAlias {
		cfg.jsonOptionSet = true
	} else {
		cfg.formatOptionSet = true
	}
	return nil
}

func runInit(args []string, cfg config, stdout io.Writer) error {
	fs := newFlagSet("init", cfg)
	root := fs.String("root")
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
	path, resolveErr := resolveDB(cfg.db)
	if resolveErr != nil {
		return nil, nil, func() {}, fmt.Errorf("resolve database path: %w", resolveErr)
	}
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

func resolveDB(explicit string) (string, error) {
	environment := os.Getenv("BACKLOG_DB")
	if explicit != "" || environment != "" {
		candidates := databaseCandidates(explicit, environment, "")
		return candidates[0], nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	for _, candidate := range databaseCandidates("", "", cwd) {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("stat database candidate %s: %w", candidate, err)
		}
	}
	return "", errDatabaseNotInitialized
}

func databasePath(explicit string) (string, error) { return resolveDB(explicit) }

func databaseCandidates(explicit, environment, cwd string) []string {
	if explicit != "" {
		return []string{explicit}
	}
	if environment != "" {
		return []string{environment}
	}

	var candidates []string
	for directory := cwd; ; {
		candidates = append(candidates, defaultDBPath(directory))
		parent := filepath.Dir(directory)
		if parent == directory {
			break
		}
		directory = parent
	}
	return candidates
}

func defaultDBPath(root string) string { return filepath.Join(root, defaultDBDir, defaultDBFilename) }

func classifyDatabaseResolution(err error) error {
	if errors.Is(err, errDatabaseNotInitialized) {
		return exit(3, err)
	}
	return exit(6, err)
}

func runEpic(ctx context.Context, service *app.Service, args []string, cfg config, stdout io.Writer) error {
	if len(args) == 0 {
		return exit(2, errors.New("epic requires create, show, list, or update"))
	}
	switch args[0] {
	case "create":
		fs := newFlagSet("epic create", cfg)
		title := fs.String("title")
		desc := fs.String("short-description")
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
		fs := newFlagSet("epic update", cfg)
		title := fs.String("title")
		desc := fs.String("short-description")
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
	fs := newFlagSet("create", cfg)
	epic := fs.String("epic")
	title := fs.String("title")
	description := fs.String("description")
	actor := fs.String("actor")
	assignee := fs.String("assignee")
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
	fs := newFlagSet("list", cfg)
	epic := fs.String("epic")
	status := fs.Multi("status")
	assignee := fs.String("assignee")
	unassigned := fs.Bool("unassigned")
	actionable := fs.Bool("actionable")
	blocked := fs.Bool("blocked")
	active := fs.Bool("active")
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
	fs := newFlagSet("update", cfg)
	title := fs.String("title")
	desc := fs.String("description")
	epic := fs.String("epic")
	actor := fs.String("actor")
	version := fs.Int64("if-version")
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
	fs := newFlagSet(command, cfg)
	actor := fs.String("actor")
	version := fs.Int64("if-version")
	var assignee *string
	if fs.Lookup("assignee") != nil {
		assignee = fs.String("assignee")
	}
	if command == "assign" && len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		if assignee == nil {
			return exit(2, errors.New("assign does not accept a positional assignee"))
		}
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
		if assignee == nil || *assignee == "" {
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
	fs := newFlagSet(command, cfg)
	actor := fs.String("actor")
	version := fs.Int64("if-version")
	var reason *string
	if fs.Lookup("reason") != nil {
		reason = fs.String("reason")
	}
	var unassign *bool
	if fs.Lookup("unassign") != nil {
		unassign = fs.Bool("unassign")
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
	input := app.LifecycleInput{BacklogID: id, Actor: resolved, IfVersion: ver}
	if unassign != nil {
		input.Unassign = *unassign
	}
	if reason != nil && *reason != "" {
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
	fs := newFlagSet("dependency "+command, cfg)
	on := fs.String("on")
	actor := fs.String("actor")
	version := fs.Int64("if-version")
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
	fs := newFlagSet("comment", cfg)
	actor := fs.String("actor")
	kind := fs.String("kind")
	version := fs.Int64("if-version")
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
	fs := newFlagSet("events", cfg)
	epic := fs.String("epic")
	backlog := fs.String("backlog")
	actor := fs.String("actor")
	typ := fs.String("type")
	since := fs.String("since")
	until := fs.String("until")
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

func runEvidence(ctx context.Context, service *app.Service, args []string, cfg config, stdout, stderr io.Writer) error {
	if len(args) < 1 {
		return exit(2, errors.New("evidence requires add, none, replace, or list"))
	}
	command := args[0]
	if len(args) < 2 {
		return exit(2, fmt.Errorf("evidence %s requires a backlog id", command))
	}
	id, err := parseID(args[1], "BL-")
	if err != nil {
		return exit(2, err)
	}
	if command == "list" {
		fs := newFlagSet("evidence list", cfg)
		all := fs.Bool("all")
		if err := fs.Parse(args[2:]); err != nil {
			return exit(2, err)
		}
		if fs.NArg() != 0 {
			return exit(2, errors.New("evidence list accepts no positional arguments"))
		}
		records, err := service.ListEvidence(ctx, id, *all)
		if err != nil {
			return classify(err)
		}
		return writeEvidenceRecords(stdout, cfg, records)
	}
	if command != "add" && command != "none" && command != "replace" {
		return exit(2, fmt.Errorf("unknown evidence command %q", command))
	}
	fs := newFlagSet("evidence "+command, cfg)
	var commit, reason *string
	if command != "none" {
		commit = fs.String("commit")
	}
	if command == "none" {
		reason = fs.String("reason")
	}
	actor := fs.String("actor")
	version := fs.Int64("if-version")
	supersedes := fs.Multi("supersedes")
	if err := fs.Parse(args[2:]); err != nil {
		return exit(2, err)
	}
	if fs.NArg() != 0 {
		return exit(2, fmt.Errorf("evidence %s accepts no positional arguments after the id", command))
	}
	resolved, err := resolveActor(*actor)
	if err != nil {
		return exit(2, err)
	}
	var sequences []int64
	if supersedes != nil {
		for _, value := range supersedes.values {
			sequence, parseErr := strconv.ParseInt(value, 10, 64)
			if parseErr != nil || sequence < 1 {
				return exit(2, fmt.Errorf("--supersedes: invalid event sequence %q", value))
			}
			sequences = append(sequences, sequence)
		}
	}
	var ver *int64
	if *version > 0 {
		ver = version
	}
	commitValue, reasonValue := "", ""
	if commit != nil {
		commitValue = *commit
	}
	if reason != nil {
		reasonValue = *reason
	}
	input := app.EvidenceInput{BacklogID: id, Actor: resolved, Commit: commitValue, Reason: domain.EvidenceReason(reasonValue), SupersedesSequences: sequences, IfVersion: ver}
	var result app.EvidenceMutationResult
	switch command {
	case "add":
		result, err = service.AddEvidence(ctx, input)
	case "none":
		result, err = service.NoneEvidence(ctx, input)
	case "replace":
		result, err = service.ReplaceEvidence(ctx, input)
	}
	if err != nil {
		return classify(err)
	}
	if err := writeMutation(stdout, cfg, result.MutationResult); err != nil {
		return exit(6, err)
	}
	if err := writeEvidenceWarning(stderr, cfg, result.Warning); err != nil {
		return exit(6, err)
	}
	return nil
}

func runQuery(ctx context.Context, args []string, cfg config, stdout, stderr io.Writer) error {
	fs := newFlagSet("query", cfg)
	format := fs.String("format")
	jsonFlag := fs.Bool("json")
	maxRows := fs.Int("max-rows")
	statement := fs.String("sql")
	file := fs.String("file")
	db := fs.String("db")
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
		return classifyDatabaseResolution(err)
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

func runBackupCommand(execution *commandExecution, args []string) error {
	return runBackup(execution.ctx, args, execution.cfg, execution.stdout, execution.stderr)
}

func runDoctorCommand(execution *commandExecution, args []string) error {
	return runDoctor(execution.ctx, args, execution.cfg, execution.stdout, execution.stderr)
}

func runBackup(ctx context.Context, args []string, cfg config, stdout, stderr io.Writer) error {
	if err := validateOperationFormat(cfg.format); err != nil {
		return exit(2, err)
	}
	if optionOccurrences(args, "output") != 1 {
		return exit(2, errors.New("backup requires --output exactly once"))
	}
	fs := newFlagSet("backup", cfg)
	output := fs.String("output")
	if err := fs.Parse(args); err != nil {
		return exit(2, err)
	}
	if fs.NArg() != 0 {
		return exit(2, errors.New("backup accepts no positional arguments"))
	}
	if strings.TrimSpace(*output) == "" || *output == "-" {
		return exit(2, errors.New("--output must be a filesystem path"))
	}
	resolvedDB, err := resolveDB(cfg.db)
	if err != nil {
		return classifyDatabaseResolution(fmt.Errorf("resolve database path: %w", err))
	}
	sourcePath, err := normalizeCLIPath(resolvedDB)
	if err != nil {
		return exit(6, fmt.Errorf("resolve database path: %w", err))
	}
	info, err := os.Stat(sourcePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return exit(3, fmt.Errorf("database does not exist: %s", sourcePath))
		}
		return exit(6, fmt.Errorf("stat database: %w", err))
	}
	if !info.Mode().IsRegular() {
		return exit(6, fmt.Errorf("database is not a regular file: %s", sourcePath))
	}
	outputPath, err := normalizeCLIPath(*output)
	if err != nil {
		return exit(6, fmt.Errorf("resolve backup output: %w", err))
	}
	store, err := sqlite.OpenReadOnly(sourcePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return exit(3, fmt.Errorf("database does not exist: %s", sourcePath))
		}
		return exit(6, err)
	}
	defer store.Close()
	if cfg.verbose {
		_, _ = fmt.Fprintf(stderr, "db: %s\n", sourcePath)
	}
	result, err := app.New(store, nil).Backup(ctx, outputPath)
	if err != nil {
		return classifyBackup(err)
	}
	if err := writeBackupResult(stdout, cfg, result); err != nil {
		return exit(6, err)
	}
	return nil
}

func runDoctor(ctx context.Context, args []string, cfg config, stdout, stderr io.Writer) error {
	if err := validateOperationFormat(cfg.format); err != nil {
		return exit(2, err)
	}
	fs := newFlagSet("doctor", cfg)
	if err := fs.Parse(args); err != nil {
		return exit(2, err)
	}
	if fs.NArg() != 0 {
		return exit(2, errors.New("doctor accepts no positional arguments"))
	}
	resolvedDB, err := resolveDB(cfg.db)
	if err != nil {
		return classifyDatabaseResolution(fmt.Errorf("resolve database path: %w", err))
	}
	databasePath, err := normalizeCLIPath(resolvedDB)
	if err != nil {
		return exit(6, fmt.Errorf("resolve database path: %w", err))
	}
	info, err := os.Stat(databasePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return exit(3, fmt.Errorf("database does not exist: %s", databasePath))
		}
		return exit(6, fmt.Errorf("stat database: %w", err))
	}
	if !info.Mode().IsRegular() {
		return exit(6, fmt.Errorf("database is not a regular file: %s", databasePath))
	}
	store, err := sqlite.OpenReadOnly(databasePath)
	if err != nil {
		if sqlite.IsCorruptError(err) {
			report := sqlite.NewCorruptDoctorReport(databasePath)
			if writeErr := writeDoctorResult(stdout, cfg, report); writeErr != nil {
				return exit(6, writeErr)
			}
			return exit(8, errors.New("doctor found a corrupt or non-database file"))
		}
		return exit(6, err)
	}
	defer store.Close()
	if cfg.verbose {
		_, _ = fmt.Fprintf(stderr, "db: %s\n", databasePath)
	}
	report, err := app.New(store, nil).Doctor(ctx)
	if err != nil {
		return exit(6, err)
	}
	if err := writeDoctorResult(stdout, cfg, report); err != nil {
		return exit(6, err)
	}
	if report.Status != sqlite.DoctorPass {
		return exit(8, errors.New("doctor found an integrity issue"))
	}
	return nil
}

func validateOperationFormat(format output.Format) error {
	if format != output.FormatTable && format != output.FormatJSON {
		return fmt.Errorf("operations support only table or json output, got %q", format)
	}
	return nil
}

func optionOccurrences(args []string, name string) int {
	prefix := "--" + name
	count := 0
	for _, arg := range args {
		if arg == prefix || strings.HasPrefix(arg, prefix+"=") {
			count++
		}
	}
	return count
}

func normalizeCLIPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func classifyBackup(err error) error {
	switch {
	case errors.Is(err, sqlite.ErrBackupPathConflict):
		return exit(2, err)
	case errors.Is(err, sqlite.ErrBackupOutputExists):
		return exit(5, err)
	default:
		return exit(6, err)
	}
}

func writeBackupResult(w io.Writer, cfg config, result sqlite.BackupResult) error {
	if cfg.format == output.FormatJSON {
		return output.WriteJSONValue(w, result)
	}
	_, err := fmt.Fprintf(w, "DB\tOUTPUT\tBYTES\n%s\t%s\t%d\n", result.DB, result.Output, result.Bytes)
	return err
}

func writeDoctorResult(w io.Writer, cfg config, report sqlite.DoctorReport) error {
	if cfg.format == output.FormatJSON {
		return output.WriteJSONValue(w, report)
	}
	if _, err := fmt.Fprintln(w, "CHECK\tSTATUS\tISSUES\tUNKNOWN"); err != nil {
		return err
	}
	for _, check := range report.Checks {
		issues, unknown := "-", "-"
		if check.Issues != nil {
			issues = strconv.Itoa(*check.Issues)
		}
		if check.Unknown != nil {
			unknown = strconv.Itoa(*check.Unknown)
		}
		if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", check.ID, check.Status, issues, unknown); err != nil {
			return err
		}
	}
	return nil
}

func runServe(args []string, cfg config, stderr io.Writer) error {
	fs := newFlagSet("serve", cfg)
	addr := fs.String("addr")
	if err := fs.Parse(args); err != nil {
		return exit(2, err)
	}
	store, service, closeFn, err := openService(cfg, true)
	if err != nil {
		return classifyDatabaseResolution(err)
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
	if errors.Is(err, gitboundary.ErrInvalidHash) {
		return exit(2, err)
	}
	if errors.Is(err, gitboundary.ErrCommitNotFound) || errors.Is(err, app.ErrEvidenceNotFound) {
		return exit(3, err)
	}
	if errors.Is(err, sqlite.ErrVersionConflict) || errors.Is(err, domain.ErrAssigneeConflict) {
		return exit(4, err)
	}
	if errors.Is(err, domain.ErrInvalidTransition) || errors.Is(err, domain.ErrDependenciesUnsatisfied) || errors.Is(err, domain.ErrDependencyCycle) || errors.Is(err, domain.ErrSelfDependency) || errors.Is(err, domain.ErrCrossEpicDependency) || errors.Is(err, domain.ErrCancelledDependency) || errors.Is(err, app.ErrStartHeadUnavailable) || errors.Is(err, app.ErrCommitEvidenceRequired) || errors.Is(err, app.ErrEvidenceKindConflict) || errors.Is(err, app.ErrNoneEvidenceInvalid) || errors.Is(err, gitboundary.ErrBeforeStart) || errors.Is(err, gitboundary.ErrNotReachable) {
		return exit(5, err)
	}
	return exit(6, err)
}
func exit(code int, err error) error { return &ExitError{Code: code, Err: err} }

type commandFlagSet struct {
	set      *flag.FlagSet
	strings  map[string]*string
	bools    map[string]*bool
	ints     map[string]*int
	int64s   map[string]*int64
	repeated map[string]*multiFlag
}

func newFlagSet(path string, cfg config) *commandFlagSet {
	command, ok := commands().resolve(strings.Fields(path))
	if !ok || command.kind != commandLeaf {
		panic(fmt.Sprintf("command %q is not a leaf in the command registry", path))
	}
	flags := &commandFlagSet{
		set:      flag.NewFlagSet(path, flag.ContinueOnError),
		strings:  make(map[string]*string),
		bools:    make(map[string]*bool),
		ints:     make(map[string]*int),
		int64s:   make(map[string]*int64),
		repeated: make(map[string]*multiFlag),
	}
	flags.set.SetOutput(io.Discard)
	for _, option := range commands().optionsForCommand(command) {
		switch option.kind {
		case optionString:
			value := commandStringDefault(option, cfg)
			flags.strings[option.name] = flags.set.String(option.name, value, option.description)
		case optionBool:
			flags.bools[option.name] = flags.set.Bool(option.name, false, option.description)
		case optionInt:
			value, _ := strconv.Atoi(commandStringDefault(option, cfg))
			flags.ints[option.name] = flags.set.Int(option.name, value, option.description)
		case optionInt64:
			value, _ := strconv.ParseInt(commandStringDefault(option, cfg), 10, 64)
			flags.int64s[option.name] = flags.set.Int64(option.name, value, option.description)
		case optionStringList:
			value := &multiFlag{}
			flags.repeated[option.name] = value
			flags.set.Var(value, option.name, option.description)
		}
	}
	return flags
}

func commandStringDefault(option optionDefinition, cfg config) string {
	switch option.defaultValue {
	case "empty", "unchanged", "unassigned", "none", "all", "required", "unspecified":
		return ""
	case "environment or OS user":
		return cfg.actor
	case "BACKLOG_DB or parent search":
		return cfg.db
	case "table":
		if cfg.format == "" {
			return string(output.FormatTable)
		}
		return string(cfg.format)
	default:
		return option.defaultValue
	}
}

func (f *commandFlagSet) String(name string) *string    { return f.strings[name] }
func (f *commandFlagSet) Bool(name string) *bool        { return f.bools[name] }
func (f *commandFlagSet) Int(name string) *int          { return f.ints[name] }
func (f *commandFlagSet) Int64(name string) *int64      { return f.int64s[name] }
func (f *commandFlagSet) Multi(name string) *multiFlag  { return f.repeated[name] }
func (f *commandFlagSet) Parse(args []string) error     { return f.set.Parse(args) }
func (f *commandFlagSet) NArg() int                     { return f.set.NArg() }
func (f *commandFlagSet) Arg(index int) string          { return f.set.Arg(index) }
func (f *commandFlagSet) Lookup(name string) *flag.Flag { return f.set.Lookup(name) }

func runHelpPath(path []string, cfg config, stdout io.Writer) error {
	if cfg.outputOptionCount > 0 {
		return exit(2, errors.New("help does not support output formats"))
	}
	text, err := commands().render(path)
	if err != nil {
		return exit(2, err)
	}
	_, err = io.WriteString(stdout, text)
	return err
}

func runHelpCommand(execution *commandExecution, args []string) error {
	return runHelpPath(args, execution.cfg, execution.stdout)
}

func runVersionCommand(execution *commandExecution, args []string) error {
	if len(args) != 0 {
		return exit(2, errors.New("version accepts no positional arguments"))
	}
	if execution.cfg.formatOptionSet {
		return exit(2, errors.New("version accepts only --json"))
	}
	if execution.cfg.format == output.FormatJSON {
		return json.NewEncoder(execution.stdout).Encode(execution.version)
	}
	_, err := fmt.Fprintln(execution.stdout, execution.version.Version)
	return err
}

func runInitCommand(execution *commandExecution, args []string) error {
	return runInit(args, execution.cfg, execution.stdout)
}

func runEpicCreateCommand(execution *commandExecution, args []string) error {
	return runEpic(execution.ctx, execution.service, append([]string{"create"}, args...), execution.cfg, execution.stdout)
}

func runEpicShowCommand(execution *commandExecution, args []string) error {
	return runEpic(execution.ctx, execution.service, append([]string{"show"}, args...), execution.cfg, execution.stdout)
}

func runEpicListCommand(execution *commandExecution, args []string) error {
	return runEpic(execution.ctx, execution.service, append([]string{"list"}, args...), execution.cfg, execution.stdout)
}

func runEpicUpdateCommand(execution *commandExecution, args []string) error {
	return runEpic(execution.ctx, execution.service, append([]string{"update"}, args...), execution.cfg, execution.stdout)
}

func runCreateBacklogCommand(execution *commandExecution, args []string) error {
	return runCreateBacklog(execution.ctx, execution.service, args, execution.cfg, execution.stdout)
}

func runShowBacklogCommand(execution *commandExecution, args []string) error {
	return runShow(execution.ctx, execution.service, args, execution.cfg, execution.stdout)
}

func runListBacklogCommand(execution *commandExecution, args []string) error {
	return runList(execution.ctx, execution.service, args, execution.cfg, execution.stdout)
}

func runUpdateBacklogCommand(execution *commandExecution, args []string) error {
	return runUpdateBacklog(execution.ctx, execution.service, args, execution.cfg, execution.stdout)
}

func runAssignCommand(execution *commandExecution, args []string) error {
	return runAssign(execution.ctx, execution.service, "assign", args, execution.cfg, execution.stdout)
}

func runUnassignCommand(execution *commandExecution, args []string) error {
	return runAssign(execution.ctx, execution.service, "unassign", args, execution.cfg, execution.stdout)
}

func runLifecycleCommand(execution *commandExecution, args []string) error {
	return runLifecycle(execution.ctx, execution.service, execution.command.name, args, execution.cfg, execution.stdout)
}

func runDependencyAddCommand(execution *commandExecution, args []string) error {
	return runDependency(execution.ctx, execution.service, append([]string{"add"}, args...), execution.cfg, execution.stdout)
}

func runDependencyRemoveCommand(execution *commandExecution, args []string) error {
	return runDependency(execution.ctx, execution.service, append([]string{"remove"}, args...), execution.cfg, execution.stdout)
}

func runDependencyListCommand(execution *commandExecution, args []string) error {
	return runDependency(execution.ctx, execution.service, append([]string{"list"}, args...), execution.cfg, execution.stdout)
}

func runCommentCommand(execution *commandExecution, args []string) error {
	return runComment(execution.ctx, execution.service, args, execution.cfg, execution.stdout)
}

func runEventsCommand(execution *commandExecution, args []string) error {
	return runEvents(execution.ctx, execution.service, args, execution.cfg, execution.stdout)
}

func runEvidenceCommand(execution *commandExecution, args []string) error {
	return runEvidence(execution.ctx, execution.service, append([]string{execution.command.name}, args...), execution.cfg, execution.stdout, execution.stderr)
}

func runQueryCommand(execution *commandExecution, args []string) error {
	return runQuery(execution.ctx, args, execution.cfg, execution.stdout, execution.stderr)
}

func runServeCommand(execution *commandExecution, args []string) error {
	return runServe(args, execution.cfg, execution.stderr)
}

type multiFlag struct{ values []string }

func (f *multiFlag) String() string     { return strings.Join(f.values, ",") }
func (f *multiFlag) Set(v string) error { f.values = append(f.values, v); return nil }

type materializedRows struct {
	columns    []string
	data       [][]any
	index      int
	current    int
	hasCurrent bool
}

func (r *materializedRows) Columns() ([]string, error) { return r.columns, nil }
func (r *materializedRows) Next() bool {
	if r.index >= len(r.data) {
		r.hasCurrent = false
		return false
	}
	r.current = r.index
	r.index++
	r.hasCurrent = true
	return true
}
func (r *materializedRows) Scan(dest ...any) error {
	if !r.hasCurrent || r.current < 0 || r.current >= len(r.data) {
		panic("materialized rows scan called without a current row")
	}
	row := r.data[r.current]
	if len(row) != len(r.columns) {
		panic("materialized rows column count mismatch")
	}
	if len(dest) != len(row) {
		panic("materialized rows scan column count mismatch")
	}
	for i := range dest {
		p, ok := dest[i].(*any)
		if !ok {
			panic("materialized rows scan destination must be *any")
		}
		*p = row[i]
	}
	r.hasCurrent = false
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

type evidenceView struct {
	ID         int64                 `json:"id"`
	BacklogID  int64                 `json:"backlog_id"`
	Sequence   int64                 `json:"sequence"`
	Kind       domain.EvidenceKind   `json:"kind"`
	Commit     string                `json:"commit,omitempty"`
	Reason     domain.EvidenceReason `json:"reason,omitempty"`
	Actor      string                `json:"actor"`
	OccurredAt string                `json:"occurred_at"`
	Superseded bool                  `json:"superseded"`
}

func toEvidence(record app.EvidenceRecord) evidenceView {
	return evidenceView{ID: record.ID, BacklogID: record.BacklogID, Sequence: record.Sequence, Kind: record.Kind, Commit: record.Commit, Reason: record.Reason, Actor: record.Actor, OccurredAt: timeString(record.OccurredAt), Superseded: record.Superseded}
}

func writeEvidenceRecords(w io.Writer, c config, records []app.EvidenceRecord) error {
	if c.format == output.FormatJSON {
		views := make([]evidenceView, len(records))
		for index, record := range records {
			views[index] = toEvidence(record)
		}
		return output.WriteJSONValue(w, views)
	}
	if _, err := fmt.Fprintln(w, "ID\tBACKLOG\tSEQUENCE\tKIND\tVALUE\tACTOR\tOCCURRED\tSUPERSEDED"); err != nil {
		return err
	}
	for _, record := range records {
		value := string(record.Reason)
		if record.Kind == domain.EvidenceKindCommit {
			value = record.Commit
		}
		if _, err := fmt.Fprintf(w, "%d\tBL-%d\t%d\t%s\t%s\t%s\t%s\t%t\n", record.ID, record.BacklogID, record.Sequence, record.Kind, value, record.Actor, timeString(record.OccurredAt), record.Superseded); err != nil {
			return err
		}
	}
	return nil
}

func writeEvidenceWarning(w io.Writer, c config, warning *app.EvidenceWarning) error {
	if warning == nil {
		return nil
	}
	paths, err := json.Marshal(warning.Paths)
	if err != nil {
		return err
	}
	if c.format == output.FormatJSON {
		_, err = fmt.Fprintf(w, "{\"code\":\"UNCOMMITTED_PATH_OVERLAP\",\"commit\":%q,\"paths\":%s}\n", warning.Commit, paths)
		return err
	}
	_, err = fmt.Fprintf(w, "UNCOMMITTED_PATH_OVERLAP commit=%s paths=%s\n", warning.Commit, paths)
	return err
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

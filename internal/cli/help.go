package cli

import (
	"fmt"
	"strings"
	"sync"
)

// VersionInfo contains the build information printed by the version command.
type VersionInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"build_time"`
}

type commandKind uint8

const (
	commandGroup commandKind = iota
	commandLeaf
)

type databaseMode uint8

const (
	databaseNone databaseMode = iota
	databaseWriter
	databaseReader
	databaseServer
)

type optionKind uint8

const (
	optionString optionKind = iota
	optionBool
	optionInt
	optionInt64
	optionStringList
)

type argumentDefinition struct {
	name        string
	description string
	identifier  string
	required    bool
	repeatable  bool
}

type optionDefinition struct {
	name          string
	valueName     string
	description   string
	defaultValue  string
	allowedValues []string
	required      bool
	repeatable    bool
	kind          optionKind
	global        bool
	applyGlobal   func(*config, string) error
}

type commandDefinition struct {
	name                 string
	category             string
	summary              string
	kind                 commandKind
	children             []*commandDefinition
	arguments            []argumentDefinition
	options              []optionDefinition
	terminalGlobals      []string
	helpGlobalNames      []string
	constraints          []string
	outputAndSideEffects string
	formats              []string
	examples             []string
	database             databaseMode
	runner               commandRunner
	path                 []string
}

type commandRegistry struct {
	root    *commandDefinition
	globals []optionDefinition
}

type commandRunner func(*commandExecution, []string) error

var (
	commandRegistryOnce    sync.Once
	defaultCommandRegistry *commandRegistry
)

func commands() *commandRegistry {
	commandRegistryOnce.Do(func() {
		defaultCommandRegistry = buildCommandRegistry()
	})
	return defaultCommandRegistry
}

func stringOption(name, valueName, description, defaultValue string) optionDefinition {
	return optionDefinition{
		name:         name,
		valueName:    valueName,
		description:  description,
		defaultValue: defaultValue,
		kind:         optionString,
	}
}

func boolOption(name, description string) optionDefinition {
	return optionDefinition{name: name, description: description, kind: optionBool}
}

func intOption(name, valueName, description, defaultValue string) optionDefinition {
	return optionDefinition{
		name:         name,
		valueName:    valueName,
		description:  description,
		defaultValue: defaultValue,
		kind:         optionInt,
	}
}

func int64Option(name, valueName, description, defaultValue string) optionDefinition {
	return optionDefinition{
		name:         name,
		valueName:    valueName,
		description:  description,
		defaultValue: defaultValue,
		kind:         optionInt64,
	}
}

func repeatedStringOption(name, valueName, description string) optionDefinition {
	return optionDefinition{
		name:        name,
		valueName:   valueName,
		description: description,
		kind:        optionStringList,
		repeatable:  true,
	}
}

func requiredOption(option optionDefinition) optionDefinition {
	option.required = true
	return option
}

func allowed(option optionDefinition, values ...string) optionDefinition {
	option.allowedValues = append([]string(nil), values...)
	return option
}

func argument(name, description, identifier string, required, repeatable bool) argumentDefinition {
	return argumentDefinition{
		name:        name,
		description: description,
		identifier:  identifier,
		required:    required,
		repeatable:  repeatable,
	}
}

func leaf(name, category, summary string, args []argumentDefinition, options []optionDefinition, constraints []string, output string, formats []string, examples []string, database databaseMode, globals []string, runner commandRunner) *commandDefinition {
	return &commandDefinition{
		name:                 name,
		category:             category,
		summary:              summary,
		kind:                 commandLeaf,
		arguments:            args,
		options:              options,
		terminalGlobals:      append([]string(nil), globals...),
		helpGlobalNames:      defaultHelpGlobals(name),
		constraints:          constraints,
		outputAndSideEffects: output,
		formats:              formats,
		examples:             examples,
		database:             database,
		runner:               runner,
	}
}

func group(name, summary string, children ...*commandDefinition) *commandDefinition {
	return &commandDefinition{
		name:     name,
		summary:  summary,
		kind:     commandGroup,
		children: children,
	}
}

func defaultHelpGlobals(name string) []string {
	switch name {
	case "help":
		return []string{"db", "actor", "format", "json", "no-color", "quiet", "verbose"}
	case "version":
		return []string{"json"}
	default:
		return []string{"db", "actor", "format", "json", "no-color", "quiet", "verbose"}
	}
}

func globalOptionDefinitions() []optionDefinition {
	return []optionDefinition{
		{
			name:         "db",
			valueName:    "path",
			description:  "database path; help and version do not use it",
			defaultValue: "BACKLOG_DB or parent search",
			kind:         optionString,
			global:       true,
			applyGlobal: func(cfg *config, value string) error {
				cfg.db = value
				return nil
			},
		},
		{
			name:         "actor",
			valueName:    "name",
			description:  "actor for update operations",
			defaultValue: "BACKLOG_ACTOR or user:<OS username>",
			kind:         optionString,
			global:       true,
			applyGlobal: func(cfg *config, value string) error {
				cfg.actor = value
				return nil
			},
		},
		{
			name:          "format",
			valueName:     "format",
			description:   "output format",
			defaultValue:  "table",
			allowedValues: []string{"table", "json", "jsonl", "csv"},
			kind:          optionString,
			global:        true,
			applyGlobal: func(cfg *config, value string) error {
				return setOutputFormat(cfg, value, false)
			},
		},
		{
			name:        "json",
			description: "alias for --format json",
			kind:        optionBool,
			global:      true,
			applyGlobal: func(cfg *config, value string) error {
				if value != "" {
					return fmt.Errorf("option --json does not accept a value")
				}
				return setOutputFormat(cfg, "json", true)
			},
		},
		{
			name:        "no-color",
			description: "disable color output",
			kind:        optionBool,
			global:      true,
			applyGlobal: func(cfg *config, value string) error {
				if value != "" {
					return fmt.Errorf("option --no-color does not accept a value")
				}
				cfg.noColor = true
				return nil
			},
		},
		{
			name:        "quiet",
			description: "suppress successful status messages",
			kind:        optionBool,
			global:      true,
			applyGlobal: func(cfg *config, value string) error {
				if value != "" {
					return fmt.Errorf("option --quiet does not accept a value")
				}
				cfg.quiet = true
				return nil
			},
		},
		{
			name:        "verbose",
			description: "write database and timing diagnostics to stderr",
			kind:        optionBool,
			global:      true,
			applyGlobal: func(cfg *config, value string) error {
				if value != "" {
					return fmt.Errorf("option --verbose does not accept a value")
				}
				cfg.verbose = true
				return nil
			},
		},
	}
}

func buildCommandRegistry() *commandRegistry {
	registry := &commandRegistry{globals: globalOptionDefinitions()}

	epics := group(
		"epic",
		"エピックを作成、表示、一覧表示、更新する。",
		leaf(
			"create", "Epics", "エピックを作成する。",
			nil,
			[]optionDefinition{
				requiredOption(stringOption("title", "title", "epic title", "")),
				stringOption("short-description", "text", "short description", "empty"),
			},
			[]string{"--title is required; the title is 1-200 characters and cannot be whitespace-only"},
			"Writes one epic. No backlog event or version is changed.",
			[]string{"table", "json"},
			[]string{"backlog epic create --title \"Authentication\""},
			databaseWriter,
			[]string{"format", "json"},
			runEpicCreateCommand,
		),
		leaf(
			"show", "Epics", "一つのエピックを表示する。",
			[]argumentDefinition{argument("epic-id", "epic identifier", "EP-<positive integer> or positive integer", true, false)},
			nil,
			[]string{"The epic must exist; identifiers accept EP- prefixes without case folding of command names."},
			"Reads one epic and its derived counts.",
			[]string{"table", "json"},
			[]string{"backlog epic show EP-1"},
			databaseWriter,
			[]string{"format", "json"},
			runEpicShowCommand,
		),
		leaf(
			"list", "Epics", "エピックを識別子の昇順で一覧表示する。",
			nil,
			nil,
			[]string{"Results are ordered by epic identifier ascending."},
			"Reads epics; it does not write events.",
			[]string{"table", "json"},
			[]string{"backlog epic list"},
			databaseWriter,
			[]string{"format", "json"},
			runEpicListCommand,
		),
		leaf(
			"update", "Epics", "選択したエピックのメタデータを更新する。",
			[]argumentDefinition{argument("epic-id", "epic identifier", "EP-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				stringOption("title", "title", "replacement title", "unchanged"),
				stringOption("short-description", "text", "replacement short description", "unchanged"),
			},
			[]string{"Only supplied values change. An empty short description is a valid value when the parser receives it."},
			"Writes the epic projection when a value changes; no backlog event is created.",
			[]string{"table", "json"},
			[]string{"backlog epic update EP-1 --title \"Updated\""},
			databaseWriter,
			[]string{"format", "json"},
			runEpicUpdateCommand,
		),
	)

	dependencies := group(
		"dependency",
		"バックログの依存関係を追加、削除、表示する。",
		leaf(
			"add", "Dependencies", "依存関係を一つ追加する。",
			[]argumentDefinition{argument("backlog-id", "dependent backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				requiredOption(stringOption("on", "dependency-id", "backlog this item depends on", "")),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"The target must be open, in the same epic, and free of self or circular dependencies."},
			"Writes a dependency_added event in a write transaction.",
			[]string{"table", "json"},
			[]string{"backlog dependency add BL-2 --on BL-1 --actor worker"},
			databaseWriter,
			[]string{"format", "json"},
			runDependencyAddCommand,
		),
		leaf(
			"remove", "Dependencies", "依存関係を一つ削除する。",
			[]argumentDefinition{argument("backlog-id", "dependent backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				requiredOption(stringOption("on", "dependency-id", "backlog dependency to remove", "")),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"Only an existing edge can be removed, and the target must be open."},
			"Writes a dependency_removed event in a write transaction.",
			[]string{"table", "json"},
			[]string{"backlog dependency remove BL-2 --on BL-1 --actor worker"},
			databaseWriter,
			[]string{"format", "json"},
			runDependencyRemoveCommand,
		),
		leaf(
			"list", "Dependencies", "一つのバックログの依存関係を一覧表示する。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			nil,
			[]string{"Dependencies are ordered by dependency identifier and include status and satisfaction."},
			"Reads dependency edges without side effects.",
			[]string{"table", "json"},
			[]string{"backlog dependency list BL-2"},
			databaseWriter,
			[]string{"format", "json"},
			runDependencyListCommand,
		),
	)

	evidence := group(
		"evidence",
		"完了に必要なコミットまたは無変更の証跡を記録、置換、表示する。",
		leaf(
			"add", "History", "現在の作業周期へコミット証跡を追加する。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				requiredOption(stringOption("commit", "full-hash", "complete commit hash", "required")),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"The commit must be a complete local commit strictly after the current work-cycle start and reachable from HEAD."},
			"Writes one completion_evidence_recorded event. A path-overlap warning, when present, is sent to stderr after successful output.",
			[]string{"table", "json"},
			[]string{"backlog evidence add BL-1 --commit 0123456789abcdef0123456789abcdef01234567 --actor root"},
			databaseWriter,
			[]string{"format", "json"},
			runEvidenceCommand,
		),
		leaf(
			"none", "History", "変更のない作業周期の証跡を記録する。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				requiredOption(allowed(stringOption("reason", "read_only|qa", "reason for no repository change", "required"), "read_only", "qa")),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"Only read_only or qa is accepted. HEAD must equal start_head and the worktree must be clean."},
			"Writes one completion_evidence_recorded event after verifying a clean worktree; no Git details are stored.",
			[]string{"table", "json"},
			[]string{"backlog evidence none BL-1 --reason read_only --actor worker"},
			databaseWriter,
			[]string{"format", "json"},
			runEvidenceCommand,
		),
		leaf(
			"replace", "History", "現在有効な証跡を新しいコミットで置換する。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				requiredOption(stringOption("commit", "full-hash", "replacement complete commit hash", "required")),
				requiredOption(repeatedStringOption("supersedes", "event-sequence", "current evidence event sequence to supersede")),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"Each --supersedes value must identify a current active evidence event in this work cycle, in ascending order. Done items may replace commit evidence only."},
			"Appends one replacement completion_evidence_recorded event; prior evidence remains in the immutable history.",
			[]string{"table", "json"},
			[]string{"backlog evidence replace BL-1 --supersedes 7 --commit 0123456789abcdef0123456789abcdef01234567 --actor root"},
			databaseWriter,
			[]string{"format", "json"},
			runEvidenceCommand,
		),
		leaf(
			"list", "History", "保存済みの完了証跡を一覧表示する。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{boolOption("all", "include superseded evidence")},
			[]string{"The default list contains current active evidence only. Listing never invokes Git or re-emits overlap warnings."},
			"Reads saved evidence events only; --all includes superseded history and no Git-derived commit details.",
			[]string{"table", "json"},
			[]string{"backlog evidence list BL-1 --all"},
			databaseWriter,
			[]string{"format", "json"},
			runEvidenceCommand,
		),
	)

	root := group(
		"",
		"ローカルバックログCLIのヘルプを表示して実行する。",
		leaf(
			"help", "Help", "ルート、コマンド群、末端コマンドのヘルプを表示する。",
			[]argumentDefinition{argument("command-path", "zero or more exact command names", "registered command names", false, true)},
			nil,
			[]string{"Command names are exact lowercase tokens. Help is plain text, deterministic, and database-free."},
			"Writes human-readable text only; it does not inspect the database or invoke application services.",
			[]string{"text"},
			[]string{"backlog help epic create"},
			databaseNone,
			[]string{"db", "actor", "format", "json", "no-color", "quiet", "verbose"},
			runHelpCommand,
		),
		leaf(
			"version", "Project", "ビルドのバージョン情報を表示する。",
			nil,
			nil,
			[]string{"No positional arguments are accepted. --json is the only command-specific output form."},
			"Reads build variables only; it does not use a database.",
			[]string{"text", "json"},
			[]string{"backlog version --json"},
			databaseNone,
			[]string{"json"},
			runVersionCommand,
		),
		leaf(
			"init", "Project", "標準データベースを作成または移行する。",
			nil,
			[]optionDefinition{stringOption("root", "dir", "project root", ".")},
			[]string{"--root defaults to the current directory. Existing valid databases are not deleted."},
			"Creates or migrates a database and may create SQLite sidecar files.",
			[]string{"table", "json"},
			[]string{"backlog init --root ."},
			databaseNone,
			[]string{"format", "json"},
			runInitCommand,
		),
		epics,
		leaf(
			"create", "Backlogs", "エピック内にバックログ項目を作成する。",
			nil,
			[]optionDefinition{
				requiredOption(stringOption("epic", "epic-id", "owning epic identifier", "")),
				requiredOption(stringOption("title", "title", "backlog title", "")),
				stringOption("description", "text", "backlog description", "empty"),
				stringOption("assignee", "name", "initial assignee", "unassigned"),
				stringOption("actor", "name", "event actor", "environment or OS user"),
			},
			[]string{"--epic and --title are required. New items start open at version 1."},
			"Writes the backlog projection and its created event in one transaction.",
			[]string{"table", "json"},
			[]string{"backlog create --epic EP-1 --title \"Investigate API\" --actor researcher"},
			databaseWriter,
			[]string{"format", "json"},
			runCreateBacklogCommand,
		),
		leaf(
			"show", "Backlogs", "一つのバックログと導出された着手可否を表示する。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			nil,
			[]string{"The backlog must exist."},
			"Reads one backlog and its derived dependency availability.",
			[]string{"table", "json"},
			[]string{"backlog show BL-1"},
			databaseWriter,
			[]string{"format", "json"},
			runShowBacklogCommand,
		),
		leaf(
			"list", "Backlogs", "任意のフィルターでバックログを一覧表示する。",
			nil,
			[]optionDefinition{
				stringOption("epic", "epic-id", "filter by epic", "all"),
				repeatedStringOption("status", "status", "filter by status; repeat for OR semantics"),
				stringOption("assignee", "name", "filter by assignee", "all"),
				boolOption("unassigned", "only unassigned items"),
				boolOption("actionable", "only actionable items"),
				boolOption("blocked", "only dependency-blocked items"),
				boolOption("active", "only open or in-progress items"),
			},
			[]string{"--actionable and --blocked are mutually exclusive. Status accepts open, in_progress, done, or cancelled and may repeat."},
			"Reads backlogs in epic, status, and identifier order.",
			[]string{"table", "json"},
			[]string{"backlog list --active --format json"},
			databaseWriter,
			[]string{"format", "json"},
			runListBacklogCommand,
		),
		leaf(
			"update", "Backlogs", "選択したバックログのメタデータを更新する。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				stringOption("title", "title", "replacement title", "unchanged"),
				stringOption("description", "text", "replacement description", "unchanged"),
				stringOption("epic", "epic-id", "replacement epic identifier", "unchanged"),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"Only supplied non-empty values are changed by the current parser. --if-version must be a positive integer when supplied."},
			"Writes metadata, epic, and event changes in the application transaction.",
			[]string{"table", "json"},
			[]string{"backlog update BL-1 --title \"Updated\" --actor worker"},
			databaseWriter,
			[]string{"format", "json"},
			runUpdateBacklogCommand,
		),
		leaf(
			"assign", "Backlogs", "バックログを指定した人またはエージェントに担当させる。",
			[]argumentDefinition{
				argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false),
				argument("assignee", "optional positional assignee", "non-blank name", false, false),
			},
			[]optionDefinition{
				stringOption("assignee", "name", "assignee when not supplied positionally", "required"),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"The positional assignee and --assignee are mutually exclusive. Terminal backlogs cannot change assignee."},
			"Writes an assigned event when the assignee changes.",
			[]string{"table", "json"},
			[]string{"backlog assign BL-1 worker --actor root"},
			databaseWriter,
			[]string{"format", "json"},
			runAssignCommand,
		),
		leaf(
			"unassign", "Backlogs", "バックログの担当者を解除する。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"Terminal backlogs cannot change assignee."},
			"Writes an assigned event when an assignee is removed.",
			[]string{"table", "json"},
			[]string{"backlog unassign BL-1 --actor root"},
			databaseWriter,
			[]string{"format", "json"},
			runUnassignCommand,
		),
		leaf(
			"start", "Lifecycle", "着手可能なバックログを開始する。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"The backlog must be open, all dependencies must be done, and an existing assignee must match the actor."},
			"Writes status_changed, and assigned first when an unassigned item is started.",
			[]string{"table", "json"},
			[]string{"backlog start BL-1 --actor worker"},
			databaseWriter,
			[]string{"format", "json"},
			runLifecycleCommand,
		),
		leaf(
			"release", "Lifecycle", "進行中のバックログをオープン状態へ戻す。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				boolOption("unassign", "also remove the assignee"),
				stringOption("reason", "text", "lifecycle reason", "none"),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"The backlog must be in progress. --unassign is release-only."},
			"Writes status_changed and, when requested, assigned in that order.",
			[]string{"table", "json"},
			[]string{"backlog release BL-1 --unassign --actor worker"},
			databaseWriter,
			[]string{"format", "json"},
			runLifecycleCommand,
		),
		leaf(
			"complete", "Lifecycle", "進行中のバックログを完了する。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				stringOption("reason", "text", "lifecycle reason", "none"),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"The backlog must be in progress. Completion sets closed_at."},
			"Writes status_changed and closes the backlog.",
			[]string{"table", "json"},
			[]string{"backlog complete BL-1 --actor worker"},
			databaseWriter,
			[]string{"format", "json"},
			runLifecycleCommand,
		),
		leaf(
			"cancel", "Lifecycle", "オープンまたは進行中のバックログを取り消す。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				stringOption("reason", "text", "lifecycle reason", "none"),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"The backlog must be open or in progress. Cancellation sets closed_at."},
			"Writes status_changed and closes the backlog.",
			[]string{"table", "json"},
			[]string{"backlog cancel BL-1 --reason \"No longer needed\" --actor worker"},
			databaseWriter,
			[]string{"format", "json"},
			runLifecycleCommand,
		),
		leaf(
			"reopen", "Lifecycle", "終端状態のバックログを再開する。",
			[]argumentDefinition{argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false)},
			[]optionDefinition{
				stringOption("reason", "text", "lifecycle reason", "none"),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"The backlog must be done or cancelled. Reopening clears closed_at."},
			"Writes status_changed and reopens the backlog.",
			[]string{"table", "json"},
			[]string{"backlog reopen BL-1 --actor worker"},
			databaseWriter,
			[]string{"format", "json"},
			runLifecycleCommand,
		),
		dependencies,
		evidence,
		leaf(
			"comment", "History", "プレーンテキストのコメントイベントを追加する。",
			[]argumentDefinition{
				argument("backlog-id", "backlog identifier", "BL-<positive integer> or positive integer", true, false),
				argument("body", "comment text", "1-65,536 UTF-8 characters", true, false),
			},
			[]optionDefinition{
				allowed(stringOption("kind", "kind", "comment kind", "none"), "note", "progress", "decision", "warning"),
				stringOption("actor", "name", "event actor", "environment or OS user"),
				int64Option("if-version", "n", "expected current version", "unspecified"),
			},
			[]string{"The body is plain UTF-8 text; file and standard-input forms are not implemented."},
			"Writes one commented event, including for terminal backlogs.",
			[]string{"table", "json"},
			[]string{"backlog comment BL-1 \"仕様を確認\" --kind note --actor worker"},
			databaseWriter,
			[]string{"format", "json"},
			runCommentCommand,
		),
		leaf(
			"events", "History", "フィルターしたイベント履歴を一覧表示する。",
			nil,
			[]optionDefinition{
				stringOption("epic", "epic-id", "filter by epic", "all"),
				stringOption("backlog", "backlog-id", "filter by backlog", "all"),
				stringOption("type", "event-type", "filter by event type", "all"),
				stringOption("actor", "name", "filter by actor", "all"),
				stringOption("since", "timestamp", "inclusive RFC 3339 lower bound", "none"),
				stringOption("until", "timestamp", "inclusive RFC 3339 upper bound", "none"),
			},
			[]string{"Filters combine with AND. Results are ordered by occurred_at then event id; no positional arguments are accepted."},
			"Reads event history without adding events.",
			[]string{"table", "json"},
			[]string{"backlog events --actor worker --since 2026-01-01T00:00:00Z"},
			databaseWriter,
			[]string{"format", "json"},
			runEventsCommand,
		),
		leaf(
			"backup", "Operations", "一貫したSQLiteバックアップを作成する。",
			nil,
			[]optionDefinition{
				requiredOption(stringOption("output", "path", "new backup database path", "required")),
			},
			[]string{"--output is required exactly once; its parent must already exist and the destination must not exist."},
			"Reads the database through SQLite's online backup API and creates one new synchronized database file. It does not checkpoint or migrate the source.",
			[]string{"table", "json"},
			[]string{"backlog backup --output .backlog/backlog-backups/snapshot.db"},
			databaseNone,
			[]string{"format", "json"},
			runBackupCommand,
		),
		leaf(
			"doctor", "Operations", "読み取り専用の一貫したスナップショットを診断する。",
			nil,
			nil,
			[]string{"No positional or command-specific options are accepted. The ten checks run in a single read-only snapshot and never repair or migrate the database."},
			"Reads the database without changing application data, events, migrations, WAL, or backups.",
			[]string{"table", "json"},
			[]string{"backlog doctor --format json"},
			databaseNone,
			[]string{"format", "json"},
			runDoctorCommand,
		),
		leaf(
			"query", "Read-only access", "読み取り専用のSQL文を一つ実行する。",
			[]argumentDefinition{argument("select-or-with-statement", "optional SQL statement", "one SELECT or WITH statement", false, false)},
			[]optionDefinition{
				stringOption("sql", "statement", "SQL statement", "none"),
				stringOption("file", "path", "read SQL from a file; - is not standard input", "none"),
				intOption("max-rows", "n", "maximum rows; zero means no limit", "0"),
			},
			[]string{"Exactly one positional statement, --sql, or --file is required. SQL must be a single SELECT or WITH statement."},
			"Opens a read-only database connection and never writes application data. Allowed formats are table, json, jsonl, and csv.",
			[]string{"table", "json", "jsonl", "csv"},
			[]string{"backlog query \"SELECT * FROM v_backlogs\" --format json"},
			databaseReader,
			[]string{"db", "format", "json"},
			runQueryCommand,
		),
		leaf(
			"serve", "Read-only access", "読み取り専用のウェブ画面を提供する。",
			nil,
			[]optionDefinition{stringOption("addr", "address", "loopback listen address", "127.0.0.1:4783")},
			[]string{"The address must be loopback-only. HTTP exposes GET read paths and no update operations."},
			"Opens the database for read-only web access and listens until stopped.",
			[]string{"none"},
			[]string{"backlog serve --addr 127.0.0.1:4783"},
			databaseServer,
			[]string{"format", "json"},
			runServeCommand,
		),
	)

	registry.root = root
	assignCommandPaths(root, nil)
	return registry
}

func assignCommandPaths(command *commandDefinition, parent []string) {
	command.path = append(append([]string(nil), parent...), command.name)
	if command.name == "" {
		command.path = nil
	}
	for _, child := range command.children {
		assignCommandPaths(child, command.path)
	}
}

func (r *commandRegistry) globalOption(name string) (optionDefinition, bool) {
	for _, option := range r.globals {
		if option.name == name {
			return option, true
		}
	}
	return optionDefinition{}, false
}

func (r *commandRegistry) resolve(path []string) (*commandDefinition, bool) {
	current := r.root
	for _, name := range path {
		var next *commandDefinition
		for _, child := range current.children {
			if child.name == name {
				next = child
				break
			}
		}
		if next == nil {
			return nil, false
		}
		current = next
	}
	return current, true
}

func (r *commandRegistry) executable(args []string) (*commandDefinition, []string, bool) {
	current := r.root
	consumed := 0
	for consumed < len(args) {
		var next *commandDefinition
		for _, child := range current.children {
			if child.name == args[consumed] {
				next = child
				break
			}
		}
		if next == nil {
			break
		}
		current = next
		consumed++
		if current.kind == commandLeaf {
			return current, args[consumed:], true
		}
	}
	if current.kind != commandLeaf {
		return current, args[consumed:], false
	}
	return current, args[consumed:], true
}

func (r *commandRegistry) optionsForCommand(command *commandDefinition) []optionDefinition {
	options := append([]optionDefinition(nil), command.options...)
	for _, name := range command.terminalGlobals {
		option, ok := r.globalOption(name)
		if !ok {
			continue
		}
		if hasOption(options, name) {
			continue
		}
		options = append(options, option)
	}
	return options
}

func hasOption(options []optionDefinition, name string) bool {
	for _, option := range options {
		if option.name == name {
			return true
		}
	}
	return false
}

func (r *commandRegistry) optionsForHelp(command *commandDefinition) []optionDefinition {
	options := make([]optionDefinition, 0, len(command.options)+len(command.helpGlobalNames))
	for _, name := range command.helpGlobalNames {
		option, ok := r.globalOption(name)
		if ok && !hasOption(options, name) {
			options = append(options, option)
		}
	}
	for _, option := range command.options {
		if !hasOption(options, option.name) {
			options = append(options, option)
		}
	}
	return options
}

func (r *commandRegistry) render(path []string) (string, error) {
	command, ok := r.resolve(path)
	if !ok {
		return "", fmt.Errorf("unknown help topic %q", strings.Join(path, " "))
	}
	if command == r.root {
		return r.renderRoot(), nil
	}
	if command.kind == commandGroup {
		return r.renderGroup(command), nil
	}
	return r.renderLeaf(command), nil
}

func (r *commandRegistry) renderRoot() string {
	var b strings.Builder
	sections := []string{"Help", "Project", "Epics", "Backlogs", "Lifecycle", "Dependencies", "History", "Operations", "Read-only access"}
	for _, section := range sections {
		b.WriteString(section)
		b.WriteString(":\n")
		for _, command := range r.rootLeaves() {
			if command.category != section {
				continue
			}
			fmt.Fprintf(&b, "  %-24s %s\n", strings.Join(command.path, " "), command.summary)
		}
	}
	b.WriteString("\nDescription:\n")
	b.WriteString("  Human-readable command help; output is deterministic and does not use a database.\n\n")
	b.WriteString("Usage:\n")
	b.WriteString("  backlog [global options] <command> [arguments]\n")
	b.WriteString("  backlog help [<command-path> ...]\n")
	b.WriteString("  backlog <command-path> --help\n")
	b.WriteString("  backlog <command-path> -h\n\n")
	b.WriteString("Global options:\n")
	for _, option := range r.globals {
		writeOption(&b, option)
	}
	b.WriteString("\nOutput formats:\n")
	b.WriteString("  help: human-readable plain text only\n")
	b.WriteString("  version: text or JSON with --json\n")
	b.WriteString("  data commands: table or JSON; query also allows JSONL and CSV\n\n")
	b.WriteString("Exit codes:\n")
	b.WriteString("  0 success; 2 input, route, or help/output conflict; 3 not found\n")
	b.WriteString("  4 version or assignee conflict; 5 state/dependency precondition; 6 database or SQL error; 8 doctor found an integrity issue\n\n")
	b.WriteString("Constraints:\n")
	b.WriteString("  Command names use exact lowercase matches; no abbreviations or case folding are accepted.\n")
	b.WriteString("  --format and --json are mutually exclusive; help accepts plain text only and ignores --quiet/--verbose.\n")
	b.WriteString("  Public operations include backup and doctor. Migration, restore, retention, repair, and dependency graph commands are not registered.\n")
	return b.String()
}

func (r *commandRegistry) rootLeaves() []*commandDefinition {
	var leaves []*commandDefinition
	var visit func(*commandDefinition)
	visit = func(command *commandDefinition) {
		if command.kind == commandLeaf {
			leaves = append(leaves, command)
			return
		}
		for _, child := range command.children {
			visit(child)
		}
	}
	visit(r.root)
	return leaves
}

func (r *commandRegistry) renderGroup(command *commandDefinition) string {
	var b strings.Builder
	path := strings.Join(command.path, " ")
	fmt.Fprintf(&b, "Usage:\n  backlog %s <command>\n\n", path)
	fmt.Fprintf(&b, "Summary:\n  %s\n\n", command.summary)
	b.WriteString("Commands:\n")
	for _, child := range command.children {
		fmt.Fprintf(&b, "  %-16s %s\n", child.name, child.summary)
	}
	b.WriteString("\nConstraints:\n")
	b.WriteString("  Child names are exact lowercase matches and must be direct children of this group.\n")
	b.WriteString("  Use `backlog help ")
	b.WriteString(path)
	b.WriteString(" <command>` for a child.\n\n")
	b.WriteString("Related command paths:\n")
	for _, child := range command.children {
		fmt.Fprintf(&b, "  backlog %s\n", strings.Join(child.path, " "))
	}
	return b.String()
}

func (r *commandRegistry) renderLeaf(command *commandDefinition) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Usage:\n  %s\n\n", leafUsage(command))
	fmt.Fprintf(&b, "Summary:\n  %s\n\n", command.summary)
	if len(command.arguments) > 0 {
		b.WriteString("Arguments:\n")
		for _, argument := range command.arguments {
			writeArgument(&b, argument)
		}
		b.WriteString("\n")
	}
	b.WriteString("Options:\n")
	for _, option := range r.optionsForHelp(command) {
		writeOption(&b, option)
	}
	b.WriteString("\nConstraints:\n")
	for _, constraint := range command.constraints {
		fmt.Fprintf(&b, "  %s\n", constraint)
	}
	b.WriteString("\nOutput and side effects:\n")
	fmt.Fprintf(&b, "  %s\n", command.outputAndSideEffects)
	fmt.Fprintf(&b, "  Allowed output: %s.\n\n", strings.Join(command.formats, ", "))
	b.WriteString("Examples:\n")
	for _, example := range command.examples {
		fmt.Fprintf(&b, "  %s\n", example)
	}
	b.WriteString("\nRelated command paths:\n")
	fmt.Fprintf(&b, "  backlog help %s\n", strings.Join(command.path, " "))
	if parent := r.parent(command); parent != nil {
		for _, sibling := range parent.children {
			if sibling == command {
				continue
			}
			fmt.Fprintf(&b, "  backlog %s\n", strings.Join(sibling.path, " "))
		}
	}
	return b.String()
}

func leafUsage(command *commandDefinition) string {
	usage := "backlog " + strings.Join(command.path, " ")
	for _, argument := range command.arguments {
		if argument.repeatable {
			part := "<" + argument.name + "> ..."
			if !argument.required {
				part = "[<" + argument.name + "> ...]"
			}
			usage += " " + part
			continue
		}
		part := "<" + argument.name + ">"
		if !argument.required {
			part = "[" + part + "]"
		}
		usage += " " + part
	}
	for _, option := range command.options {
		part := "--" + option.name
		if option.valueName != "" {
			part += " <" + option.valueName + ">"
		}
		if !option.required {
			part = "[" + part + "]"
		}
		usage += " " + part
	}
	return usage
}

func writeArgument(b *strings.Builder, argument argumentDefinition) {
	if argument.repeatable {
		name := "<" + argument.name + "> ..."
		if !argument.required {
			name = "[<" + argument.name + "> ...]"
		}
		details := []string{argument.description}
		if argument.identifier != "" {
			details = append(details, "form: "+argument.identifier)
		}
		if argument.required {
			details = append(details, "required: yes")
		} else {
			details = append(details, "required: no")
		}
		details = append(details, "repeatable: yes")
		fmt.Fprintf(b, "  %-24s %s\n", name, strings.Join(details, "; "))
		return
	}
	name := "<" + argument.name + ">"
	if !argument.required {
		name = "[<" + argument.name + ">]"
	}
	details := []string{argument.description}
	if argument.identifier != "" {
		details = append(details, "form: "+argument.identifier)
	}
	if argument.required {
		details = append(details, "required: yes")
	} else {
		details = append(details, "required: no")
	}
	details = append(details, "repeatable: no")
	fmt.Fprintf(b, "  %-24s %s\n", name, strings.Join(details, "; "))
}

func writeOption(b *strings.Builder, option optionDefinition) {
	name := "--" + option.name
	if option.valueName != "" {
		name += " <" + option.valueName + ">"
	}
	details := []string{option.description}
	if option.defaultValue != "" {
		details = append(details, "default: "+option.defaultValue)
	}
	if len(option.allowedValues) > 0 {
		details = append(details, "allowed: "+strings.Join(option.allowedValues, ", "))
	}
	if option.required {
		details = append(details, "required: yes")
	} else {
		details = append(details, "required: no")
	}
	if option.repeatable {
		details = append(details, "repeatable: yes")
	} else {
		details = append(details, "repeatable: no")
	}
	fmt.Fprintf(b, "  %-24s %s\n", name, strings.Join(details, "; "))
}

func (r *commandRegistry) parent(target *commandDefinition) *commandDefinition {
	var find func(*commandDefinition) *commandDefinition
	find = func(command *commandDefinition) *commandDefinition {
		for _, child := range command.children {
			if child == target {
				return command
			}
			if parent := find(child); parent != nil {
				return parent
			}
		}
		return nil
	}
	return find(r.root)
}

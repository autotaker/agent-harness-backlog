package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type acceptanceCommandResult struct {
	stdout   string
	stderr   string
	exitCode int
}

func TestCLIHelpAcceptance(t *testing.T) {
	binary := buildAcceptanceBinary(t)

	t.Run("root and nested aliases cover the accepted route set", func(t *testing.T) {
		root := t.TempDir()
		env := []string{"BACKLOG_DB=" + filepath.Join(root, "sentinel", "not-created.db")}

		rootForms := [][]string{nil, {"help"}, {"--help"}, {"-h"}}
		rootResults := make([]acceptanceCommandResult, 0, len(rootForms))
		for _, args := range rootForms {
			result := runAcceptanceCommand(t, binary, root, env, args...)
			requireHelpSuccess(t, args, result)
			rootResults = append(rootResults, result)
		}
		for index, result := range rootResults[1:] {
			if result.stdout != rootResults[0].stdout || result.stderr != rootResults[0].stderr || result.exitCode != rootResults[0].exitCode {
				t.Errorf("root form %v differs from form %v", rootForms[index+1], rootForms[0])
			}
		}

		if got := parseRootHelpRoutes(rootResults[0].stdout); !sameStrings(got, expectedRootHelpRoutes()) {
			t.Fatalf("root help routes = %v, want %v", got, expectedRootHelpRoutes())
		}

		for _, path := range expectedHelpPaths() {
			path := path
			t.Run(path, func(t *testing.T) {
				pathArgs := strings.Fields(path)
				canonicalArgs := append([]string{"help"}, pathArgs...)
				longAliasArgs := append(append([]string{}, pathArgs...), "--help")
				shortAliasArgs := append(append([]string{}, pathArgs...), "-h")

				canonical := runAcceptanceCommand(t, binary, root, env, canonicalArgs...)
				requireHelpSuccess(t, canonicalArgs, canonical)
				for _, alias := range [][]string{longAliasArgs, shortAliasArgs} {
					got := runAcceptanceCommand(t, binary, root, env, alias...)
					requireHelpSuccess(t, alias, got)
					if got.stdout != canonical.stdout || got.stderr != canonical.stderr || got.exitCode != canonical.exitCode {
						t.Errorf("%v differs from canonical form %v", alias, canonicalArgs)
					}
				}
			})
		}

		quietVerbose := runAcceptanceCommand(t, binary, root, env, "--quiet", "--verbose", "help", "epic")
		requireHelpSuccess(t, []string{"--quiet", "--verbose", "help", "epic"}, quietVerbose)
	})

	t.Run("help output has the documented section contracts", func(t *testing.T) {
		root := t.TempDir()
		env := []string{"BACKLOG_DB=" + filepath.Join(root, "missing", "backlog.db")}

		group := runAcceptanceCommand(t, binary, root, env, "help", "epic")
		requireHelpSuccess(t, []string{"help", "epic"}, group)
		requireOrderedSections(t, group.stdout, []string{"Usage:", "Summary:", "Commands:", "Constraints:", "Related command paths:"})
		for _, child := range []string{"create", "show", "list", "update"} {
			if !strings.Contains(group.stdout, "  "+child) {
				t.Errorf("epic group help omits direct child %q", child)
			}
		}

		leaf := runAcceptanceCommand(t, binary, root, env, "help", "epic", "create")
		requireHelpSuccess(t, []string{"help", "epic", "create"}, leaf)
		requireOrderedSections(t, leaf.stdout, []string{"Usage:", "Summary:", "Options:", "Constraints:", "Output and side effects:", "Examples:", "Related command paths:"})

		t.Run("root route summaries are Japanese", func(t *testing.T) {
			rootHelp := runAcceptanceCommand(t, binary, root, env)
			requireHelpSuccess(t, nil, rootHelp)
			summaries := parseRootHelpSummaries(rootHelp.stdout)
			for _, route := range expectedRootHelpRoutes() {
				summary, ok := summaries[route]
				if !ok {
					t.Errorf("root help has no summary for %q", route)
					continue
				}
				if !hasJapaneseText(summary) {
					t.Errorf("root help summary for %q is not Japanese: %q", route, summary)
				}
			}
		})
	})

	t.Run("unknown and unsupported paths use exit 2 and the specified diagnostic", func(t *testing.T) {
		root := t.TempDir()
		env := []string{"BACKLOG_DB=" + filepath.Join(root, "missing", "backlog.db")}
		cases := []struct {
			name  string
			args  []string
			topic string
		}{
			{name: "canonical unknown leaf", args: []string{"help", "epic", "delete"}, topic: "epic delete"},
			{name: "long alias unknown leaf", args: []string{"epic", "delete", "--help"}, topic: "epic delete"},
			{name: "short alias unknown leaf", args: []string{"epic", "delete", "-h"}, topic: "epic delete"},
			{name: "unknown top-level route", args: []string{"help", "migrate"}, topic: "migrate"},
			{name: "unimplemented command group child", args: []string{"dependency", "graph", "--help"}, topic: "dependency graph"},
			{name: "unimplemented option path", args: []string{"serve", "--open", "--help"}, topic: "serve --open"},
			{name: "unimplemented description file", args: []string{"help", "create", "--description-file"}, topic: "create --description-file"},
			{name: "unimplemented comment file", args: []string{"help", "comment", "--file"}, topic: "comment --file"},
			{name: "unimplemented query timeout", args: []string{"help", "query", "--timeout"}, topic: "query --timeout"},
			{name: "unimplemented query no truncate", args: []string{"help", "query", "--no-truncate"}, topic: "query --no-truncate"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				result := runAcceptanceCommand(t, binary, root, env, tc.args...)
				wantStderr := fmt.Sprintf("backlog: unknown help topic %q\n", tc.topic)
				if result.exitCode != 2 || result.stdout != "" || result.stderr != wantStderr {
					t.Fatalf("%v = %#v, want exit 2, empty stdout, stderr %q", tc.args, result, wantStderr)
				}
			})
		}

		positionalHelp := runAcceptanceCommand(t, binary, root, env, "epic", "help")
		if positionalHelp.exitCode != 2 || positionalHelp.stdout != "" || positionalHelp.stderr == "" {
			t.Fatalf("unsupported positional help = %#v, want exit 2 and a diagnostic", positionalHelp)
		}
	})

	t.Run("help rejects machine output formats", func(t *testing.T) {
		root := t.TempDir()
		env := []string{"BACKLOG_DB=" + filepath.Join(root, "missing", "backlog.db")}
		cases := [][]string{
			{"--json", "--help"},
			{"--format", "json", "--help"},
			{"--format", "table", "help", "epic"},
			{"help", "epic", "--json"},
			{"help", "epic", "--format", "json"},
			{"epic", "create", "--help", "--format", "json"},
		}
		for _, args := range cases {
			result := runAcceptanceCommand(t, binary, root, env, args...)
			wantStderr := "backlog: help does not support output formats\n"
			if result.exitCode != 2 || result.stdout != "" || result.stderr != wantStderr {
				t.Errorf("%v = %#v, want exit 2, empty stdout, stderr %q", args, result, wantStderr)
			}
		}
	})

	t.Run("help and errors are deterministic and database-free", func(t *testing.T) {
		root := t.TempDir()
		sentinelDir := filepath.Join(root, "sentinel")
		if err := os.MkdirAll(sentinelDir, 0o700); err != nil {
			t.Fatal(err)
		}
		sentinelFile := filepath.Join(sentinelDir, "keep.txt")
		const sentinelContents = "do not modify\n"
		if err := os.WriteFile(sentinelFile, []byte(sentinelContents), 0o600); err != nil {
			t.Fatal(err)
		}
		databasePath := filepath.Join(sentinelDir, "missing", "backlog.db")
		env := []string{"BACKLOG_DB=" + databasePath}
		cases := [][]string{
			{"--db", databasePath, "--verbose", "help", "epic", "create"},
			{"--quiet", "--verbose", "help", "dependency", "list"},
			{"help", "epic", "delete"},
			{"epic", "delete", "--help"},
			{"--db", databasePath, "help", "epic", "create", "--json"},
		}
		for _, args := range cases {
			first := runAcceptanceCommand(t, binary, root, env, args...)
			second := runAcceptanceCommand(t, binary, root, env, args...)
			if first != second {
				t.Errorf("%v changed between runs: first=%#v second=%#v", args, first, second)
			}
			requireNoDatabaseArtifacts(t, root, databasePath, sentinelFile, sentinelContents)
		}
	})

	t.Run("version and representative data commands remain functional", func(t *testing.T) {
		root := t.TempDir()
		databasePath := filepath.Join(root, "sentinel", "version.db")
		env := []string{"BACKLOG_DB=" + databasePath}

		version := runAcceptanceCommand(t, binary, root, env, "version")
		if version.exitCode != 0 || version.stdout != "dev\n" || version.stderr != "" {
			t.Fatalf("version = %#v, want dev text on stdout", version)
		}
		versionJSON := runAcceptanceCommand(t, binary, root, env, "version", "--json")
		if versionJSON.exitCode != 0 || versionJSON.stderr != "" {
			t.Fatalf("version --json = %#v, want success with no diagnostics", versionJSON)
		}
		var buildInfo struct {
			Version   string `json:"version"`
			Commit    string `json:"commit"`
			BuildTime string `json:"build_time"`
		}
		if err := json.Unmarshal([]byte(versionJSON.stdout), &buildInfo); err != nil {
			t.Fatalf("decode version --json: %v; output=%q", err, versionJSON.stdout)
		}
		if buildInfo.Version != "dev" || buildInfo.Commit != "unknown" || buildInfo.BuildTime != "unknown" {
			t.Fatalf("version --json = %#v, want source-build defaults", buildInfo)
		}
		requireNoDatabaseArtifacts(t, root, databasePath, "", "")

		dataRoot := t.TempDir()
		init := runAcceptanceCommand(t, binary, dataRoot, []string{"BACKLOG_DB="}, "init", "--root", dataRoot)
		wantDatabase := filepath.Join(dataRoot, ".backlog", "backlog.db")
		if init.exitCode != 0 || init.stdout != wantDatabase+"\n" || init.stderr != "" {
			t.Fatalf("init = %#v, want canonical database path", init)
		}
		if _, err := os.Stat(wantDatabase); err != nil {
			t.Fatalf("init did not create database: %v", err)
		}

		created := runAcceptanceCommand(t, binary, dataRoot, []string{"BACKLOG_DB="}, "epic", "create", "--title", "Acceptance Epic", "--json")
		if created.exitCode != 0 || created.stderr != "" {
			t.Fatalf("epic create = %#v, want success with no diagnostics", created)
		}
		var epic struct {
			ID    int64  `json:"id"`
			Title string `json:"title"`
		}
		if err := json.Unmarshal([]byte(created.stdout), &epic); err != nil {
			t.Fatalf("decode epic create: %v; output=%q", err, created.stdout)
		}
		if epic.ID != 1 || epic.Title != "Acceptance Epic" {
			t.Fatalf("epic create = %#v, want id 1 and title Acceptance Epic", epic)
		}

		listed := runAcceptanceCommand(t, binary, dataRoot, []string{"BACKLOG_DB="}, "epic", "list", "--json")
		if listed.exitCode != 0 || listed.stderr != "" {
			t.Fatalf("epic list = %#v, want success with no diagnostics", listed)
		}
		var epics []struct {
			ID    int64  `json:"id"`
			Title string `json:"title"`
		}
		if err := json.Unmarshal([]byte(listed.stdout), &epics); err != nil {
			t.Fatalf("decode epic list: %v; output=%q", err, listed.stdout)
		}
		if len(epics) != 1 || epics[0].ID != epic.ID || epics[0].Title != epic.Title {
			t.Fatalf("epic list = %#v, want the created epic", epics)
		}
	})
}

func buildAcceptanceBinary(t *testing.T) string {
	t.Helper()
	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed while locating the repository")
	}
	repositoryRoot := filepath.Clean(filepath.Join(filepath.Dir(sourceFile), "..", ".."))
	outputDir := t.TempDir()
	binaryPath := filepath.Join(outputDir, "backlog")
	cachePath := filepath.Join(outputDir, "go-cache")
	command := exec.Command("go", "build", "-trimpath", "-o", binaryPath, "./cmd/backlog")
	command.Dir = repositoryRoot
	command.Env = acceptanceEnvironment("CGO_ENABLED=0", "GOCACHE="+cachePath)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("build acceptance binary: %v\n%s", err, output)
	}
	return binaryPath
}

func runAcceptanceCommand(t *testing.T, binary, directory string, env []string, args ...string) acceptanceCommandResult {
	t.Helper()
	command := exec.Command(binary, args...)
	command.Dir = directory
	command.Env = acceptanceEnvironment(env...)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run %v: %v", args, err)
		}
		exitCode = exitErr.ExitCode()
	}
	return acceptanceCommandResult{stdout: stdout.String(), stderr: stderr.String(), exitCode: exitCode}
}

func acceptanceEnvironment(overrides ...string) []string {
	replaced := make(map[string]struct{}, len(overrides))
	for _, override := range overrides {
		key, _, ok := strings.Cut(override, "=")
		if ok {
			replaced[key] = struct{}{}
		}
	}
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if _, ok := replaced[key]; ok {
			continue
		}
		env = append(env, entry)
	}
	return append(env, overrides...)
}

func requireHelpSuccess(t *testing.T, args []string, result acceptanceCommandResult) {
	t.Helper()
	if result.exitCode != 0 || result.stderr != "" || result.stdout == "" || !strings.HasSuffix(result.stdout, "\n") {
		t.Fatalf("%v = %#v, want exit 0, non-empty newline-terminated stdout, empty stderr", args, result)
	}
}

func requireOrderedSections(t *testing.T, text string, sections []string) {
	t.Helper()
	position := -1
	for _, section := range sections {
		next := strings.Index(text, section)
		if next <= position {
			t.Fatalf("sections %v are not in order in %q", sections, text)
		}
		position = next
	}
}

func parseRootHelpRoutes(text string) []string {
	sections := []string{"Help:", "Project:", "Epics:", "Backlogs:", "Lifecycle:", "Dependencies:", "History:", "Operations:", "Read-only access:"}
	sectionIndex := 0
	routes := make([]string, 0, len(expectedRootHelpRoutes()))
	for _, line := range strings.Split(text, "\n") {
		if line == "Description:" {
			break
		}
		if sectionIndex < len(sections) && line == sections[sectionIndex] {
			sectionIndex++
			continue
		}
		if strings.TrimSpace(line) == "" || !strings.HasPrefix(line, "  ") {
			continue
		}
		parts := strings.SplitN(strings.TrimSpace(line), "  ", 2)
		routes = append(routes, parts[0])
	}
	return routes
}

func parseRootHelpSummaries(text string) map[string]string {
	sections := []string{"Help:", "Project:", "Epics:", "Backlogs:", "Lifecycle:", "Dependencies:", "History:", "Operations:", "Read-only access:"}
	sectionIndex := 0
	summaries := make(map[string]string)
	for _, line := range strings.Split(text, "\n") {
		if line == "Description:" {
			break
		}
		if sectionIndex < len(sections) && line == sections[sectionIndex] {
			sectionIndex++
			continue
		}
		if strings.TrimSpace(line) == "" || !strings.HasPrefix(line, "  ") {
			continue
		}
		parts := strings.SplitN(strings.TrimSpace(line), "  ", 2)
		if len(parts) == 2 {
			summaries[parts[0]] = strings.TrimSpace(parts[1])
		}
	}
	return summaries
}

func hasJapaneseText(text string) bool {
	for _, character := range text {
		if character >= '\u3040' && character <= '\u30ff' {
			return true
		}
		if character >= '\u3400' && character <= '\u9fff' {
			return true
		}
	}
	return false
}

func requireNoDatabaseArtifacts(t *testing.T, root, databasePath, sentinelFile, sentinelContents string) {
	t.Helper()
	paths := []string{
		databasePath,
		databasePath + "-wal",
		databasePath + "-shm",
		databasePath + "-journal",
		filepath.Dir(databasePath),
		filepath.Join(root, ".backlog"),
		filepath.Join(root, ".backlog", "backlog.db"),
		filepath.Join(root, ".backlog", "backlog.db-wal"),
		filepath.Join(root, ".backlog", "backlog.db-shm"),
	}
	for _, path := range paths {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("unexpected help artifact %q: stat error = %v", path, err)
		}
	}
	if sentinelFile == "" {
		return
	}
	contents, err := os.ReadFile(sentinelFile)
	if err != nil {
		t.Errorf("read sentinel %q: %v", sentinelFile, err)
		return
	}
	if string(contents) != sentinelContents {
		t.Errorf("sentinel %q changed to %q", sentinelFile, contents)
	}
}

func expectedHelpPaths() []string {
	return []string{
		"help",
		"version",
		"init",
		"epic",
		"epic create",
		"epic show",
		"epic list",
		"epic update",
		"create",
		"show",
		"list",
		"update",
		"assign",
		"unassign",
		"start",
		"release",
		"complete",
		"cancel",
		"reopen",
		"dependency",
		"dependency add",
		"dependency remove",
		"dependency list",
		"evidence",
		"evidence add",
		"evidence none",
		"evidence replace",
		"evidence list",
		"comment",
		"events",
		"backup",
		"doctor",
		"query",
		"serve",
	}
}

func expectedRootHelpRoutes() []string {
	paths := expectedHelpPaths()
	routes := make([]string, 0, len(paths)-2)
	for _, path := range paths {
		if path == "epic" || path == "dependency" || path == "evidence" {
			continue
		}
		routes = append(routes, path)
	}
	return routes
}

func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

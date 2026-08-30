package cli

import (
	"strings"
	"testing"
)

func TestCommandRegistryContainsEveryImplementedLeaf(t *testing.T) {
	want := []string{
		"help",
		"version",
		"init",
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
		"dependency add",
		"dependency remove",
		"dependency list",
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

	registry := commands()
	actual := make([]string, 0, len(registry.rootLeaves()))
	for _, command := range registry.rootLeaves() {
		actual = append(actual, strings.Join(command.path, " "))
		if command.runner == nil {
			t.Errorf("registered leaf %q has no dispatch runner", strings.Join(command.path, " "))
		}
	}
	if strings.Join(actual, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("registered leaves = %v, want %v", actual, want)
	}

	for _, path := range want {
		command, ok := registry.resolve(strings.Fields(path))
		if !ok {
			t.Errorf("registered path %q does not resolve", path)
			continue
		}
		text, err := registry.render(strings.Fields(path))
		if err != nil {
			t.Errorf("render(%q): %v", path, err)
			continue
		}
		if !strings.Contains(text, "Usage:") {
			t.Errorf("help for %q has no usage section", path)
		}
		for _, option := range registry.optionsForCommand(command) {
			if !strings.Contains(text, "--"+option.name) {
				t.Errorf("help for %q does not document registered option --%s", path, option.name)
			}
		}
	}
}

func TestCommandRegistryGroupsExposeOnlyDirectChildren(t *testing.T) {
	registry := commands()
	checks := map[string][]string{
		"epic":       {"create", "show", "list", "update"},
		"dependency": {"add", "remove", "list"},
		"evidence":   {"add", "none", "replace", "list"},
	}
	for groupName, want := range checks {
		group, ok := registry.resolve([]string{groupName})
		if !ok || group.kind != commandGroup {
			t.Fatalf("%q is not a registered command group", groupName)
		}
		got := make([]string, 0, len(group.children))
		for _, child := range group.children {
			got = append(got, child.name)
		}
		if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
			t.Errorf("children of %q = %v, want %v", groupName, got, want)
		}
	}
}

func TestCommandRegistryDoesNotRegisterDeferredRoutes(t *testing.T) {
	registry := commands()
	for _, path := range []string{"migrate", "restore", "retention", "repair", "dependency graph", "serve --open"} {
		if _, ok := registry.resolve(strings.Fields(path)); ok {
			t.Errorf("unimplemented route %q is registered", path)
		}
	}
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectionWalksUpAndUsesNearestFile(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "parent")
	child := filepath.Join(parent, "child")
	if err := os.MkdirAll(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".ccenv"), []byte("family\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, ".ccenv"), []byte("rarebit # project\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c := config{Default: "fundbright", Profiles: map[string]profile{
		"fundbright": {Dir: "/tmp/fundbright"},
		"family":     {Dir: "/tmp/family"},
		"rarebit":    {Dir: "/tmp/rarebit"},
	}}
	s, err := selectProfile(c, child, "")
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "rarebit" || s.Source != filepath.Join(parent, ".ccenv") {
		t.Fatalf("got %+v", s)
	}
	s, err = selectProfile(c, child, "family")
	if err != nil || s.Name != "family" || s.Source != "--profile" {
		t.Fatalf("override: %+v, %v", s, err)
	}
}

func TestSelectionFailsClosed(t *testing.T) {
	root := t.TempDir()
	c := config{Default: "fundbright", Profiles: map[string]profile{
		"fundbright": {Dir: "/tmp/fundbright"},
	}}
	for _, value := range []string{"unregistered\n", "../family\n", "\n"} {
		if err := os.WriteFile(filepath.Join(root, ".ccenv"), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := selectProfile(c, root, ""); err == nil {
			t.Fatalf("expected an error for %q", value)
		}
	}
	if err := os.Remove(filepath.Join(root, ".ccenv")); err != nil {
		t.Fatal(err)
	}
	s, err := selectProfile(c, root, "")
	if err != nil || s.Name != "fundbright" || s.Source != "global default" {
		t.Fatalf("default: %+v, %v", s, err)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("CCENV_CONFIG", p)
	c := config{Default: "work", Profiles: map[string]profile{
		"work": {Dir: "/tmp/claude-work", Email: "work@example.test", OrgID: "org-1"},
	}}
	if err := saveConfig(c); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config mode %o", info.Mode().Perm())
	}
	got, err := loadConfig()
	if err != nil || got.Default != "work" || got.Profiles["work"].Email != "work@example.test" {
		t.Fatalf("load: %+v, %v", got, err)
	}
}

func TestConfiguredClaudePluginsFollowEveryLaunch(t *testing.T) {
	dir := t.TempDir()
	c := config{ClaudePluginDirs: []string{dir, dir}}
	got, err := configuredClaudeArgs(c, []string{"--print", "hello"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--plugin-dir", dir, "--print", "hello"}
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("Claude args = %q, want %q", got, want)
	}
	c.ClaudePluginDirs = []string{"relative/plugin"}
	if _, err := configuredClaudeArgs(c, nil); err == nil {
		t.Fatal("relative plugin path was accepted")
	}
	c.ClaudePluginDirs = []string{filepath.Join(dir, "missing")}
	if _, err := configuredClaudeArgs(c, nil); err == nil {
		t.Fatal("missing plugin path was accepted")
	}
}

func TestVerifyRejectsChangedAccount(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "claude")
	script := "#!/bin/sh\nprintf '%s\\n' '{\"loggedIn\":true,\"email\":\"other@example.test\",\"orgId\":\"other-org\",\"authMethod\":\"claude.ai\"}'\n"
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CCENV_CLAUDE_BIN", bin)
	err := verify("work", profile{Dir: root, Email: "work@example.test", OrgID: "work-org"})
	if err == nil || !strings.Contains(err.Error(), "identity changed") {
		t.Fatalf("expected identity mismatch, got %v", err)
	}
}

func TestDefaultConfigDirLeavesVariablesUnset(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	def := filepath.Join(home, ".claude")
	other := filepath.Join(home, ".claude-work")
	env := []string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/stale", "CLAUDE_SECURESTORAGE_CONFIG_DIR=/stale"}
	got := strings.Join(withClaudeDirs(env, def, def), "\n")
	if got != "PATH=/bin" {
		t.Fatalf("default dir must unset both variables, got:\n%s", got)
	}
	got = strings.Join(withClaudeDirs(env, other, def), "\n")
	if !strings.Contains(got, "CLAUDE_CONFIG_DIR="+other) || !strings.Contains(got, "CLAUDE_SECURESTORAGE_CONFIG_DIR="+def) {
		t.Fatalf("a split with the default account must still name both, got:\n%s", got)
	}
	got = strings.Join(withClaudeDirs(env, other, other), "\n")
	if !strings.Contains(got, "CLAUDE_CONFIG_DIR="+other) {
		t.Fatalf("a named dir must be set, got:\n%s", got)
	}
}

func TestSplitFromDefaultConfigCopiesHomeAccountCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	def := filepath.Join(home, ".claude")
	if err := os.MkdirAll(def, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"home":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(def, ".claude.json"), []byte(`{"stub":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	overlay, err := splitConfigDir(def, filepath.Join(home, ".claude-other"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(overlay, ".claude.json"))
	if err != nil || string(b) != `{"home":true}` {
		t.Fatalf("overlay cache: %s, %v", b, err)
	}
}

func TestRequiredSelection(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(root, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	c := config{Default: "team", HomeSelector: true, Profiles: map[string]profile{"team": {Dir: root}}}
	path := filepath.Join(root, ".ccenv")
	reject := func(required string) {
		t.Helper()
		if s, err := requiredSelection(c, child, required); err == nil {
			t.Fatalf("accepted %q: %+v", required, s)
		}
	}
	reject(path)
	if err := os.WriteFile(path, []byte("team"), 0600); err != nil {
		t.Fatal(err)
	}
	if s, err := requiredSelection(c, child, path); err != nil || s.Source != path || s.Name != "team" {
		t.Fatalf("%+v %v", s, err)
	}
	reject(".ccenv")
	reject(filepath.Join(root, "other", ".ccenv"))
	shadow := filepath.Join(child, ".ccenv")
	if err := os.Symlink(path, shadow); err != nil {
		t.Fatal(err)
	}
	reject(shadow)
	reject(path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	reject(path)
}

func TestBoundRunRejectsOverrides(t *testing.T) {
	t.Setenv("CCENV_CONFIG", filepath.Join(t.TempDir(), "missing"))
	for _, flag := range []string{"--profile=other", "--ignore-pin"} {
		if err := run([]string{"--require-selector=/.ccenv", flag}); err == nil || !strings.Contains(err.Error(), "conflicts") {
			t.Fatal(err)
		}
	}
	t.Setenv("ANTHROPIC_CUSTOM_HEADERS", "override")
	if err := run([]string{"--require-selector=/.ccenv"}); err == nil || !strings.Contains(err.Error(), "ANTHROPIC_CUSTOM_HEADERS") {
		t.Fatal(err)
	}
}

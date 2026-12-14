package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const roleSnapshot = `{"version":1,"revision":2,"roles":{"opus":"claude-opus-5-5","sonnet":"claude-sonnet-4-6","haiku":"claude-haiku-4-5-20251001","fable":"claude-fable-5-1"}}`

func TestRoleSnapshotValidation(t *testing.T) {
	for _, bad := range []string{
		roleSnapshot + "{}",
		strings.Replace(roleSnapshot, "1", "2", 1),
		strings.Replace(roleSnapshot, "2", "0", 1),
		strings.Replace(roleSnapshot, `"revision"`, `"version":1,"revision"`, 1),
		strings.Replace(roleSnapshot, `"opus"`, `"opus":"claude-opus-4","opus"`, 1),
		strings.Replace(roleSnapshot, "haiku", "extra", 1),
		strings.Replace(roleSnapshot, "claude-opus-5-5", "other/claude-opus-5-5", 1),
		strings.Replace(roleSnapshot, "claude-opus-5-5", "claude-opus-latest", 1),
		strings.Replace(roleSnapshot, "claude-opus-5-5", `claude-opus-5\n`, 1),
	} {
		if _, err := decodeModelRoles([]byte(bad)); err == nil {
			t.Fatal("accepted invalid catalogue")
		}
	}
	root := t.TempDir()
	t.Setenv("CCENV_CONFIG", filepath.Join(root, "config.json"))
	path := filepath.Join(root, "model-roles.json")
	if roles, err := loadModelRoles(); err != nil || roles != nil {
		t.Fatal("missing catalogue must opt out")
	}
	if err := os.WriteFile(path, []byte(roleSnapshot+strings.Repeat(" ", 16385)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadModelRoles(); err == nil {
		t.Fatal("accepted oversized catalogue")
	}
	if err := os.WriteFile(path, []byte(roleSnapshot), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0660); err != nil {
		t.Fatal(err)
	}
	if _, err := loadModelRoles(); err == nil {
		t.Fatal("accepted group-writable catalogue")
	}
	if err := os.Rename(path, path+".real"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path+".real", 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".real", path); err != nil {
		t.Fatal(err)
	}
	if _, err := loadModelRoles(); err == nil {
		t.Fatal("accepted symlink")
	}
}

func TestRoleSnapshotRouting(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CCENV_CONFIG", filepath.Join(root, "config.json"))
	path := filepath.Join(root, "model-roles.json")
	if err := os.WriteFile(path, []byte(roleSnapshot), 0600); err != nil {
		t.Fatal(err)
	}
	folder, err := decodeDotfile(".ccenv", []byte(`{"profile":"work","proxy":{"url":"https://example.test","api_key_file":"key","model":"work/old","default_models":{"opus":"work/old","sonnet":"work/s","haiku":"work/h"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	p := *folder.Proxy
	pool, err := proxyForAccount(p, "work", "other-pool")
	if err != nil || pool.Model != "other-pool/claude-opus-5-5" || pool.DefaultModels["fable"] != "other-pool/claude-fable-5-1" {
		t.Fatalf("pool: %v %v", pool, err)
	}
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	fallback, err := proxyForAccount(p, "work", "other-fallback")
	if err != nil || fallback.Model != "other-fallback/claude-opus-5-5" {
		t.Fatalf("fallback reloaded snapshot: %v %v", fallback, err)
	}
	account, err := proxyForAccount(p, "work", "other")
	if err != nil || account.Model != "other/old" || account.DefaultModels["fable"] != "" {
		t.Fatal("changed account route")
	}
	p.Model = "work/pinned"
	pinned, err := proxyForAccount(p, "work", "other-pool")
	if err != nil || pinned.Model != "other-pool/pinned" {
		t.Fatal("changed explicit startup pin")
	}
	p.Model = "work/old"
	p.DefaultModels["haiku"] = p.Model
	if _, err := proxyForAccount(p, "work", "other-pool"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatal("accepted ambiguous startup")
	}
	p.DefaultModels["haiku"] = "wrong/h"
	if _, err := proxyForAccount(p, "work", "other-pool"); err == nil || !strings.Contains(err.Error(), "prefix") {
		t.Fatal("masked invalid prefix")
	}
}

func TestPooledRoleLaunch(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "ccenv")
	if output, err := exec.Command("go", "build", "-buildvcs=false", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	write := func(name, body string) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	config := write("config.json", fmt.Sprintf(`{"proxy_only":true,"profiles":{"fundbright":{"dir":%q},"family":{"dir":%q}}}`, root, root))
	claude := write("claude", `#!/bin/sh
echo "START=$ANTHROPIC_MODEL"
echo "SUB=$CLAUDE_CODE_SUBAGENT_MODEL"
echo "FABLE=$ANTHROPIC_DEFAULT_FABLE_MODEL"
for arg in "$@"; do echo "ARG=$arg"; done
`)
	write("key", "test-key")
	catalogue := write("model-roles.json", roleSnapshot)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/pool-status" {
			fmt.Fprint(w, "{}")
			return
		}
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"fundbright-pool/claude-opus-5-5"},{"id":"fundbright-pool/claude-sonnet-4-6"},{"id":"fundbright-pool/claude-haiku-4-5-20251001"},{"id":"fundbright-pool/claude-fable-5-1"}]}`)
	}))
	defer server.Close()
	selector := write(".ccenv", fmt.Sprintf(`{"profile":"family","launches":[{"name":"fund","profile":"fundbright","proxy_route":"fundbright-pool","gateway_auth":true}],"proxy":{"url":%q,"api_key_file":"key","model":"family/old-f","default_models":{"opus":"family/old-o","sonnet":"family/old-s","haiku":"family/old-h","fable":"family/old-f"}}}`, server.URL))
	run := func(cmd *exec.Cmd) (string, error) {
		cmd.Dir = root
		cmd.Env = append(testCLIEnv(config, claude), "PATH="+root+":"+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	for i, cmd := range []*exec.Cmd{
		exec.Command("bash", "--noprofile", "--norc", "-c", `eval "$(ccenv init bash)"; cc`),
		exec.Command(bin, "run", "--choice", "fund", "--"),
		exec.Command(bin, "run", "--require-selector", selector, "--choice", "fund", "--", "--model", "fundbright-pool/claude-opus-5-5"),
	} {
		out, err := run(cmd)
		if err != nil {
			t.Fatalf("case %d: %v %s", i, err, out)
		}
		for _, want := range []string{"Startup model: fundbright-pool/claude-fable-5-1", "START=fundbright-pool/claude-fable-5-1", "SUB=fundbright-pool/claude-sonnet-4-6", "FABLE=fundbright-pool/claude-fable-5-1", `"claude-haiku-4-5-20251001":"fundbright-pool/claude-haiku-4-5-20251001"`} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %s in %s", want, out)
			}
		}
		if i == 2 && !strings.HasSuffix(out, "ARG=--model\nARG=fundbright-pool/claude-opus-5-5\n") {
			t.Fatalf("override changed: %s", out)
		}
	}
	if err := os.WriteFile(catalogue, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := run(exec.Command(bin, "run", "--choice", "fund", "--")); err == nil || !strings.Contains(out, "model-roles.json") || strings.Contains(out, "START=") {
		t.Fatalf("invalid snapshot: %v %s", err, out)
	}
}

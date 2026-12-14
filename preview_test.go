package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflinePreview(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "src")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "ccenv")
	if b, err := exec.Command("go", "build", "-buildvcs=false", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, b)
	}
	write := func(path, value string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("preview contacted a gateway")
		http.Error(w, "unexpected", 500)
	}))
	defer server.Close()
	config := filepath.Join(root, "config.json")
	selector := filepath.Join(root, ".ccenv")
	key := filepath.Join(root, "sensitive-key-path")
	snapshot := filepath.Join(root, "model-roles.json")
	marker := filepath.Join(root, "called")
	fake := filepath.Join(root, "claude")
	write(fake, "#!/bin/sh\ntouch \"$MARKER\"\nexit 1\n")
	if err := os.Chmod(fake, 0700); err != nil {
		t.Fatal(err)
	}
	write(key, "sensitive-bearer")
	cfg := `{"default":"work","profiles":{"work":{"dir":"/isolated/work","email":"private@example.test","org_id":"sensitive-org"},"guest":{"dir":"/isolated/guest"}}}`
	write(config, cfg)
	folder := fmt.Sprintf(`{"profile":"work","proxy":{"url":%q,"api_key_file":%q,"auth_mode":"claudeai","model":"work/claude-opus-4","default_models":{"opus":"work/claude-opus-4","sonnet":"work/claude-sonnet-4","haiku":"work/claude-haiku-4"}},"launches":[{"name":"pool","proxy_route":"work-pool","gateway_auth":true},{"name":"reserve","profile":"guest","proxy_route":"work-fallback","gateway_auth":true}]}`, server.URL, key)
	write(selector, folder)
	args := []string{"--require-selector", selector, "--json"}
	call := func(success bool, flags ...string) []menuChoice {
		t.Helper()
		cmd := exec.Command(bin, append([]string{"preview"}, flags...)...)
		cmd.Dir = nested
		cmd.Env = []string{"HOME=" + root, "CCENV_CONFIG=" + config, "CCENV_CLAUDE_BIN=" + fake, "MARKER=" + marker, "PATH=/usr/bin:/bin"}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, err := cmd.Output()
		for _, secret := range []string{"sensitive", "@", server.URL, "claude.ai", "accounts", "auth_mode", "endpoint"} {
			if strings.Contains(string(b)+stderr.String(), secret) {
				t.Fatalf("preview exposed private fields: %q %q", b, stderr.String())
			}
		}
		if !success {
			if err == nil || len(b) != 0 {
				t.Fatalf("expected failure without output, got %q %v", b, err)
			}
			return nil
		}
		if err != nil || stderr.Len() != 0 {
			t.Fatalf("preview: %v %s", err, stderr.String())
		}
		var result struct {
			Choices []menuChoice `json:"choices"`
		}
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if err := d.Decode(&result); err != nil {
			t.Fatal(err)
		}
		return result.Choices
	}
	choices := call(true, args...)
	if len(choices) != 2 || choices[0].Model != "work-pool/claude-opus-4" || len(choices[0].Models) != 3 {
		t.Fatal(choices)
	}
	write(snapshot, roleSnapshot)
	choices = call(true, args...)
	if len(choices) != 2 || choices[0].Name != "pool" || choices[0].Home != "/isolated/work" || choices[0].Route != "work-pool" || !choices[0].Gateway || choices[0].Model != "work-pool/claude-opus-5-5" || choices[1].Name != "reserve" || choices[1].Home != "/isolated/guest" || choices[1].Models["fable"] != "work-fallback/claude-fable-5-1" {
		t.Fatal(choices)
	}
	write(snapshot, "sensitive-malformed")
	call(false, args...)
	write(snapshot, roleSnapshot)
	near := filepath.Join(nested, ".ccenv")
	write(near, "work")
	call(false, args...)
	if err := os.Remove(near); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{{"--json"}, {"--require-selector", selector}, {"--require-selector", ".ccenv", "--json"}, {"--require-selector", selector, "--json", "--profile", "work"}} {
		call(false, flags...)
	}
	for _, bad := range []string{"work", `{"profile":"work","sensitive-field":"private@example.test"}`, strings.Replace(folder, "guest", "missing", 1), strings.Replace(folder, "work/claude-opus-4", "work/private@example.test", 1)} {
		write(selector, bad)
		call(false, args...)
	}
	write(selector, `{"profile":"work","launches":[{"name":"local","account":"work"}]}`)
	direct := call(true, args...)
	if len(direct) != 1 || direct[0].Gateway || direct[0].Model != "" || direct[0].Models == nil || len(direct[0].Models) != 0 {
		t.Fatal(direct)
	}
	write(config, strings.Replace(cfg, "{", `{"proxy_only":true,`, 1))
	call(false, args...)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("unexpected Claude invocation")
	}
}

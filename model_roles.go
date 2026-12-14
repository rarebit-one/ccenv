package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

type modelRoles map[string]string

// Read only the user's provisioned snapshot. The selector cannot specify a
// catalogue path, endpoint or authentication method.
func loadModelRoles() (modelRoles, error) {
	config, err := configPath()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(filepath.Dir(config), "model-roles.json")
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, fmt.Errorf("%s must be a user-owned regular file without group or other write access", path)
	}
	const limit = 16 << 10
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("%s exceeds 16 KiB", path)
	}
	roles, err := decodeModelRoles(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return roles, nil
}

// encoding/json normally accepts duplicate keys. Reject ambiguous snapshots
// and keep untrusted file contents out of diagnostics.
func uniqueObject(data []byte) map[string]json.RawMessage {
	d := json.NewDecoder(bytes.NewReader(data))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return nil
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		var value json.RawMessage
		if err != nil || !ok || fields[name] != nil || d.Decode(&value) != nil {
			return nil
		}
		fields[name] = value
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') {
		return nil
	}
	if _, err := d.Token(); err != io.EOF {
		return nil
	}
	return fields
}

var concreteModelID = regexp.MustCompile(`^claude-[a-z0-9]+(-[a-z0-9]+)*-[0-9]+([.-][0-9]+)*$`)

func decodeModelRoles(data []byte) (modelRoles, error) {
	fields := uniqueObject(data)
	var revision uint64
	if len(fields) != 3 || string(fields["version"]) != "1" || json.Unmarshal(fields["revision"], &revision) != nil || revision == 0 {
		return nil, errors.New("expected a version 1 model catalogue with a positive revision and roles")
	}
	raw := uniqueObject(fields["roles"])
	if len(raw) != len(proxyModelAliases) {
		return nil, errors.New("expected exactly opus, sonnet, haiku and fable roles")
	}
	roles := modelRoles{}
	for _, role := range proxyModelAliases {
		var id string
		if json.Unmarshal(raw[role], &id) != nil || !concreteModelID.MatchString(id) {
			return nil, fmt.Errorf("expected a concrete unprefixed Claude model ID for %s", role)
		}
		roles[role] = id
	}
	return roles, nil
}

// Work on the already validated route so a catalogue cannot repair or hide
// an invalid selector prefix. Keep unmatched startup pins intact.
func (roles modelRoles) apply(p proxyConfig, route string) (proxyConfig, error) {
	prefix := route + "/"
	startup := ""
	defaults := map[string]string{}
	for _, role := range proxyModelAliases {
		if p.DefaultModels[role] == p.Model && p.Model != "" {
			if startup != "" {
				return proxyConfig{}, errors.New("ambiguous startup model matches multiple default_models roles")
			}
			startup = role
		}
		defaults[role] = prefix + roles[role]
	}
	if startup != "" {
		p.Model = defaults[startup]
	}
	p.DefaultModels = defaults
	return p, nil
}

func poolRoute(route string) bool {
	return strings.HasSuffix(route, "-pool") || strings.HasSuffix(route, "-fallback")
}

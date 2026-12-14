package main

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"path/filepath"
	"strings"
	"unicode"
)

// Expose only menu metadata. launchPreview itself contains identity information.
type menuChoice struct {
	Name    string            `json:"name"`
	Home    string            `json:"home"`
	Route   string            `json:"route"`
	Model   string            `json:"model"`
	Models  map[string]string `json:"models"`
	Gateway bool              `json:"gateway"`
}

func previewCommand(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("preview", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	selector := fs.String("require-selector", "", "")
	asJSON := fs.Bool("json", false, "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *selector == "" || !*asJSON {
		return errors.New("usage: ccenv preview --require-selector <absolute-path> --json")
	}
	// Keep parser errors and their raw config fragments out of the launcher.
	c, err := loadConfig()
	if err != nil {
		return errors.New("cannot read ccenv configuration")
	}
	s, p, err := selected(c, "", *selector)
	if err != nil {
		return errors.New("cannot resolve the required selector and its profiles")
	}
	if c.ProxyOnly && s.Proxy == nil {
		return errors.New("proxy-only mode requires a folder proxy")
	}
	if len(s.Launches) == 0 {
		return errors.New("required selector has no named launches")
	}
	result := struct {
		Choices []menuChoice `json:"choices"`
	}{}
	for _, choice := range s.Launches {
		// The interactive menu additionally fetches pool membership. Stay offline.
		v, err := previewLaunch(c, s, p, choice)
		if err != nil {
			return errors.New("cannot resolve named launch or model roles")
		}
		if !filepath.IsAbs(v.ConfigHome) || strings.Contains(v.ConfigHome, "@") || strings.IndexFunc(v.ConfigHome, unicode.IsControl) >= 0 {
			return errors.New("unsafe config home for preview")
		}
		row := menuChoice{Name: choice.Name, Home: v.ConfigHome, Route: v.ProxyRoute, Model: v.ProxyModel, Models: map[string]string{}, Gateway: v.Gateway}
		validModel := func(model string) bool {
			id, ok := strings.CutPrefix(model, row.Route+"/")
			return row.Route != "" && ok && concreteModelID.MatchString(id)
		}
		if row.Model != "" && !validModel(row.Model) {
			return errors.New("expected route-prefixed concrete startup model")
		}
		for role, model := range v.ProxyModels {
			if model == "" {
				continue
			}
			if !validModel(model) {
				return errors.New("expected route-prefixed concrete default models")
			}
			row.Models[role] = model
		}
		result.Choices = append(result.Choices, row)
	}
	return json.NewEncoder(out).Encode(result)
}

package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Apply a guided edit to the same JSON representation used by the advanced editor.
func changeBinding(raw, app, key, value string, remove bool) (string, error) {
	app = strings.ToLower(strings.TrimSpace(app))
	if app == "" {
		return "", fmt.Errorf("アプリ名を入力してください")
	}
	var rules map[string]map[string]string
	if err := json.Unmarshal([]byte(raw), &rules); err != nil || rules == nil {
		return "", fmt.Errorf("アプリ別割り当てのJSONを確認してください")
	}
	// Canonicalize app names using the existing config validator.
	b, _ := json.Marshal(map[string]any{"app_bindings": rules})
	c, e := decodeConfig(b)
	if e != nil {
		return "", e
	}
	rules = c.AppBindings
	if remove {
		delete(rules[app], key)
		if len(rules[app]) == 0 {
			delete(rules, app)
		}
	} else {
		value = strings.ToLower(strings.TrimSpace(value))
		if _, e := parseKeys(value); e != nil {
			return "", e
		}
		if rules[app] == nil {
			rules[app] = map[string]string{}
		}
		rules[app][key] = value
	}
	b, _ = json.Marshal(map[string]any{"app_bindings": rules})
	if _, e = decodeConfig(b); e != nil {
		return "", e
	}
	out, e := json.MarshalIndent(rules, "", "  ")
	return string(out), e
}

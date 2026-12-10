package main

import (
	"encoding/json"
	"testing"
)

func TestChangeBinding(t *testing.T) {
	raw := `{"code.exe":{"top_center.up":"ctrl+tab"}}`
	result, err := changeBinding(raw, " MSEDGE.EXE ", "bottom_center.down", "WIN+V", false)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]map[string]string
	if err = json.Unmarshal([]byte(result), &m); err != nil {
		t.Fatal(err)
	}
	if m["msedge.exe"]["bottom_center.down"] != "win+v" || m["code.exe"]["top_center.up"] != "ctrl+tab" {
		t.Fatal(m)
	}
	result, err = changeBinding(result, "msedge.exe", "bottom_center.down", "", true)
	if err != nil {
		t.Fatal(err)
	}
	m = nil
	json.Unmarshal([]byte(result), &m)
	if _, ok := m["msedge.exe"]; ok || len(m) != 1 {
		t.Fatal(m)
	}
}
func TestChangeBindingInvalid(t *testing.T) {
	for _, args := range [][4]string{{`{}`, "", "top_center.up", "ctrl+tab"}, {`{}`, "code.exe", "unknown.up", "ctrl+tab"}, {`{}`, "code.exe", "top_center.up", "bad_key"}, {`null`, "code.exe", "top_center.up", "ctrl+tab"}, {`{`, "code.exe", "top_center.up", "ctrl+tab"}} {
		if _, err := changeBinding(args[0], args[1], args[2], args[3], false); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

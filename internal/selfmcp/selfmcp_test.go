package selfmcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestToolsGateWriteTools(t *testing.T) {
	readOnly := Tools(false)
	for _, tool := range readOnly {
		if tool.Write {
			t.Errorf("read-only tool list included write tool %q", tool.Name)
		}
	}
	full := Tools(true)
	if len(full) <= len(readOnly) {
		t.Fatalf("write tool list has %d tools, want more than %d", len(full), len(readOnly))
	}
	foundWrite := false
	for _, tool := range full {
		if tool.Name == "add_model" && tool.Write {
			foundWrite = true
		}
		if tool.InputSchema == nil {
			t.Errorf("tool %q has no input schema", tool.Name)
		}
	}
	if !foundWrite {
		t.Fatal("add_model write tool missing")
	}
}

func TestLookupAndResultHelpers(t *testing.T) {
	if _, ok := Lookup("get_status"); !ok {
		t.Fatal("get_status not found")
	}
	if _, ok := Lookup("nope"); ok {
		t.Fatal("unknown tool reported found")
	}
	raw := JSONResult(map[string]interface{}{"ok": true})
	var res CallResult
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("unmarshal JSONResult: %v", err)
	}
	if res.IsError || len(res.Content) != 1 || !strings.Contains(res.Content[0].Text, `"ok":true`) {
		t.Fatalf("unexpected JSONResult: %+v", res)
	}
	raw = ErrorResult("bad input")
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("unmarshal ErrorResult: %v", err)
	}
	if !res.IsError || len(res.Content) != 1 || res.Content[0].Text != "bad input" {
		t.Fatalf("unexpected ErrorResult: %+v", res)
	}
}

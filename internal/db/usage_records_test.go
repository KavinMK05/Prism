package db

import (
	"os"
	"testing"
	"time"

	"ollama-proxy/internal/platform"
)

func TestGetUsageRecordsFilters(t *testing.T) {
	Close()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)         // Windows
	t.Setenv("HOME", dir)            // macOS
	t.Setenv("XDG_CONFIG_HOME", dir) // Linux
	if err := os.MkdirAll(platform.ConfigDir(), 0755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	if err := Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer Close()

	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local)
	rows := []RequestStats{
		{Timestamp: base, Provider: "p1", Model: "m1", Client: "claude", InputTokens: 100, OutputTokens: 10, CachedInputTokens: 40},
		{Timestamp: base.Add(time.Minute), Provider: "p2", Model: "m2", InputTokens: 200, OutputTokens: 20},
		{Timestamp: base.Add(2 * time.Hour), Provider: "p1", Model: "m1", Client: "claude", InputTokens: 300, OutputTokens: 30},
	}
	for _, r := range rows {
		if err := RecordRequest(r); err != nil {
			t.Fatalf("RecordRequest: %v", err)
		}
	}

	all, err := GetUsageRecords(base.Add(-time.Minute).Unix(), base.Add(3*time.Hour).Unix(), "", "", "")
	if err != nil {
		t.Fatalf("GetUsageRecords(all): %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("len(all) = %d, want 3", len(all))
	}
	for _, r := range all {
		if r.Provider == "p2" && r.Client != "Unknown" {
			t.Fatalf("p2 client = %q, want Unknown", r.Client)
		}
	}

	got, err := GetUsageRecords(base.Add(-time.Minute).Unix(), base.Add(3*time.Hour).Unix(), "p1", "m1", "claude")
	if err != nil {
		t.Fatalf("GetUsageRecords(filtered): %v", err)
	}
	if len(got) != 2 || got[0].CachedInputTokens != 40 || got[0].InputTokens != 100 || got[1].InputTokens != 300 {
		t.Fatalf("filtered rows = %+v, want the two p1/m1 rows", got)
	}

	got, err = GetUsageRecords(base.Add(-time.Minute).Unix(), base.Add(3*time.Hour).Unix(), "", "", "Unknown")
	if err != nil {
		t.Fatalf("GetUsageRecords(client Unknown): %v", err)
	}
	if len(got) != 1 || got[0].Provider != "p2" {
		t.Fatalf("Unknown client rows = %+v, want p2 row", got)
	}
}

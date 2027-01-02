package service

import (
	"strings"
	"testing"

	"unmoji/internal/extract"
)

func TestSafetyWarning(t *testing.T) {
	if got := SafetyWarning(10, 100, 100); got != "" {
		t.Errorf("safe archive warned: %q", got)
	}
	if got := SafetyWarning(MaxEntries+1, 100, 100); !strings.Contains(got, "条目数") {
		t.Errorf("entry warning = %q", got)
	}
	if got := SafetyWarning(10, MaxTotalBytes+1, 1); !strings.Contains(got, "总大小") {
		t.Errorf("size warning = %q", got)
	}
	if got := SafetyWarning(10, 2000, 1); !strings.Contains(got, "压缩比") {
		t.Errorf("ratio warning = %q", got)
	}
}

func TestParseConflictPolicy(t *testing.T) {
	if ParseConflictPolicy("overwrite") != extract.Overwrite ||
		ParseConflictPolicy("skip") != extract.Skip ||
		ParseConflictPolicy("ask") != extract.Ask ||
		ParseConflictPolicy("rename") != extract.Rename {
		t.Fatal("conflict policy mapping is wrong")
	}
}

package app

import (
	"strings"
	"testing"

	"unmoji/internal/encoding"
	"unmoji/internal/extract"
)

func TestSetEntryEncoding(t *testing.T) {
	a := newLoadedApp(t)
	a.setEntryEncoding(1, encoding.Big5)
	if len(a.rows) < 2 || a.rows[1].Override != encoding.Big5 {
		t.Fatalf("rows[1] = %+v, want Big5 override", a.rows)
	}
	a.setEntryEncoding(1, "")
	if len(a.rows) < 2 || a.rows[1].Override != "" {
		t.Fatalf("rows[1] = %+v, want the global encoding", a.rows)
	}
}

func TestStartExtractBlocksOnSafety(t *testing.T) {
	a := newLoadedApp(t)
	a.destPath = t.TempDir()
	a.stats.Bytes = maxTotalBytes + 1
	a.startExtract()
	if a.extracting {
		t.Fatal("extraction started despite the safety warning")
	}
	if !a.showExtract {
		t.Fatal("extract modal closed despite the safety warning")
	}
	if !strings.Contains(a.loadErr, "安全") {
		t.Errorf("loadErr = %q", a.loadErr)
	}
}

func TestAnswerConflictApplyAll(t *testing.T) {
	a := New()
	ch := make(chan extract.Decision, 1)
	a.conflictCh = ch
	a.showConflict = true
	a.answerConflict(extract.DecisionSkip, true)
	if d := <-ch; d != extract.DecisionSkip {
		t.Errorf("decision = %v", d)
	}
	if !a.applyAll || a.applyAllPolicy != "skip" {
		t.Errorf("applyAll = %v, policy = %q", a.applyAll, a.applyAllPolicy)
	}
	if a.showConflict {
		t.Error("conflict modal still open")
	}
}

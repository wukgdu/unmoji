package app

import (
	"unmoji/internal/extract"
)

// resolveConflict pauses extraction until the user answers for path. When the
// user chose "apply to all", later conflicts use that decision immediately.
func (a *App) resolveConflict(path string) extract.Decision {
	if a.applyAll {
		return decisionFromPolicy(a.applyAllPolicy)
	}
	// A headless test has no UI to answer; keep it deterministic.
	if a.win == nil || a.ctx == nil {
		return extract.DecisionRename
	}
	ch := make(chan extract.Decision, 1)
	a.update(func() {
		a.conflictPath = path
		a.conflictCh = ch
		a.conflictApplyAll = false
		a.showConflict = true
	})
	select {
	case d := <-ch:
		return d
	case <-a.ctx.Done():
		return extract.DecisionCancel
	}
}

func (a *App) answerConflict(d extract.Decision, all bool) {
	if all && d != extract.DecisionCancel {
		a.applyAll = true
		a.applyAllPolicy = policyFromDecision(d)
	}
	a.showConflict = false
	if ch := a.conflictCh; ch != nil {
		a.conflictCh = nil
		ch <- d
	}
}

func (a *App) cancelExtract() {
	if a.cancel != nil {
		a.cancel()
	}
	if a.conflictCh != nil {
		a.answerConflict(extract.DecisionCancel, false)
	}
}

func decisionFromPolicy(s string) extract.Decision {
	switch s {
	case "overwrite":
		return extract.DecisionOverwrite
	case "skip":
		return extract.DecisionSkip
	case "rename":
		return extract.DecisionRename
	default:
		return extract.DecisionRename
	}
}

func policyFromDecision(d extract.Decision) string {
	switch d {
	case extract.DecisionOverwrite:
		return "overwrite"
	case extract.DecisionSkip:
		return "skip"
	default:
		return "rename"
	}
}

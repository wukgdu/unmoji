package extract

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveExistingAsk(t *testing.T) {
	dir := t.TempDir()
	full := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(full, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, renamed, err := resolveExisting(full, Ask, false, func(string) Decision { return DecisionSkip })
	if err != nil || got != "" || renamed {
		t.Errorf("skip = %q, %v, %v", got, renamed, err)
	}
	got, renamed, err = resolveExisting(full, Ask, false, func(string) Decision { return DecisionOverwrite })
	if err != nil || got != full || renamed {
		t.Errorf("overwrite = %q, %v, %v", got, renamed, err)
	}
	got, renamed, err = resolveExisting(full, Ask, false, func(string) Decision { return DecisionRename })
	if err != nil || got == full || !renamed {
		t.Errorf("rename = %q, %v, %v", got, renamed, err)
	}
	_, _, err = resolveExisting(full, Ask, false, func(string) Decision { return DecisionCancel })
	if !errors.Is(err, ErrConflictCanceled) {
		t.Errorf("cancel = %v, want ErrConflictCanceled", err)
	}
}

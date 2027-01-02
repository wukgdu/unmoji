package extract

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"unmoji/internal/archive"
	"unmoji/internal/encoding"
)

func TestExtractRejectsPreexistingSymlinkParent(t *testing.T) {
	outside := t.TempDir()
	path := buildZIP(t, []zipItem{{name: "link/evil.txt", body: "bad", mode: 0o644}})
	a, err := archive.Open(path, archive.ZIP)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rows, _ := Build(a.Entries(), Options{Source: encoding.GBK, Dest: encoding.UTF8})

	dest := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dest, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	rep := Run(context.Background(), a, rows, dest, Options{}, nil)
	if len(rep.Errors) == 0 {
		t.Fatalf("extraction reported no error: %+v", rep)
	}
	if _, err := os.Stat(filepath.Join(outside, "evil.txt")); !os.IsNotExist(err) {
		t.Fatalf("entry escaped destination: %v", err)
	}
}

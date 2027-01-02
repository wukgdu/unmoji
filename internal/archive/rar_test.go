package archive

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func openFixture(t *testing.T, name string, opts ...OpenOptions) (Archive, error) {
	t.Helper()
	path := filepath.Join("testdata", name)
	return Open(path, Detect(path), opts...)
}

func readAll(t *testing.T, a Archive, index int) ([]byte, error) {
	t.Helper()
	rc, err := a.Open(index)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func TestRARFixtures(t *testing.T) {
	t.Run("rar4 readonly", func(t *testing.T) {
		a, err := openFixture(t, "rar3-readonly-unix.rar")
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		ents := a.Entries()
		if len(ents) != 2 || ents[0].Name != "ro_dir/ro_file.txt" || ents[1].Name != "ro_dir" {
			t.Fatalf("entries = %+v", ents)
		}
		body, err := readAll(t, a, 0)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != "readonly\n" {
			t.Fatalf("body = %q", body)
		}
		if ents[0].Mode.Perm()&0o222 != 0 {
			t.Errorf("mode = %v, want read-only", ents[0].Mode)
		}
	})

	t.Run("rar5 symlink", func(t *testing.T) {
		a, err := openFixture(t, "rar5-symlink-unix.rar")
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		ents := a.Entries()
		if len(ents) != 3 {
			t.Fatalf("entries = %+v", ents)
		}
		if ents[0].LinkType != LinkSymlink || ents[0].LinkTarget != "data.txt" {
			t.Errorf("data_link = %+v", ents[0])
		}
		if ents[1].Name != "data.txt" || ents[1].LinkType != LinkNone {
			t.Errorf("second entry = %+v", ents[1])
		}
		if ents[2].LinkType != LinkSymlink || ents[2].LinkTarget != "../random123" {
			t.Errorf("random_link = %+v", ents[2])
		}
	})

	t.Run("rar5 encrypted content", func(t *testing.T) {
		a, err := openFixture(t, "rar5-psw.rar")
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		ents := a.Entries()
		if len(ents) == 0 || !ents[0].Encrypted {
			t.Fatalf("entries = %+v, want encrypted", ents)
		}
		if _, err := a.Open(0); !errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("Open without password = %v, want ErrPasswordRequired", err)
		}
		good, err := openFixture(t, "rar5-psw.rar", OpenOptions{Password: "password"})
		if err != nil {
			t.Fatal(err)
		}
		defer good.Close()
		body, err := readAll(t, good, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(body) != 2048 {
			t.Fatalf("body length = %d, want 2048", len(body))
		}
	})

	t.Run("rar5 encrypted header", func(t *testing.T) {
		if _, err := openFixture(t, "rar5-hpsw.rar"); !errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("Open without password = %v, want ErrPasswordRequired", err)
		}
		if _, err := openFixture(t, "rar5-hpsw.rar", OpenOptions{Password: "wrong"}); !errors.Is(err, ErrBadPassword) {
			t.Fatalf("Open with wrong password = %v, want ErrBadPassword", err)
		}
		a, err := openFixture(t, "rar5-hpsw.rar", OpenOptions{Password: "password"})
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		if len(a.Entries()) != 2 {
			t.Fatalf("entries = %+v", a.Entries())
		}
	})

	t.Run("corrupt rar", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "bad.rar")
		if err := os.WriteFile(path, []byte("Rar!\x1a\x07\x01\x00not really a rar"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(path, RAR); err == nil || errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("Open(corrupt) = %v, want a non-password error", err)
		}
	})
}

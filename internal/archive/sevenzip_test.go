package archive

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSevenZipFixtures(t *testing.T) {
	t.Run("plain", func(t *testing.T) {
		a, err := openFixture(t, "t0.7z")
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		ents := a.Entries()
		if len(ents) != 2 || ents[0].Name != "bar" || ents[1].Name != "foo" {
			t.Fatalf("entries = %+v", ents)
		}
		body, err := readAll(t, a, 0)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != "bar\n" {
			t.Fatalf("body = %q", body)
		}
	})

	t.Run("encrypted header", func(t *testing.T) {
		if _, err := openFixture(t, "t2.7z"); !errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("Open without password = %v, want ErrPasswordRequired", err)
		}
		if _, err := openFixture(t, "t2.7z", OpenOptions{Password: "wrong"}); !errors.Is(err, ErrBadPassword) {
			t.Fatalf("Open with wrong password = %v, want ErrBadPassword", err)
		}
		a, err := openFixture(t, "t2.7z", OpenOptions{Password: "password"})
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		if len(a.Entries()) != 2 {
			t.Fatalf("entries = %+v", a.Entries())
		}
		body, err := readAll(t, a, 0)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != "bar\n" {
			t.Fatalf("body = %q", body)
		}
	})

	t.Run("encrypted files with plain header", func(t *testing.T) {
		a, err := openFixture(t, "t4.7z")
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		if _, err := readAll(t, a, 0); !errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("read without password = %v, want ErrPasswordRequired", err)
		}
		wrong, err := openFixture(t, "t4.7z", OpenOptions{Password: "wrong"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := readAll(t, wrong, 0); !errors.Is(err, ErrBadPassword) {
			t.Fatalf("read with wrong password = %v, want ErrBadPassword", err)
		}
		good, err := openFixture(t, "t4.7z", OpenOptions{Password: "password"})
		if err != nil {
			t.Fatal(err)
		}
		defer good.Close()
		body, err := readAll(t, good, 0)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != "bar\n" {
			t.Fatalf("body = %q", body)
		}
	})

	t.Run("corrupt archive is not a password error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "bad.7z")
		if err := os.WriteFile(path, []byte("7z\xbc\xaf\x27\x1cnot really a 7z archive"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(path, SevenZ); err == nil || errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("Open(corrupt) = %v, want a non-password error", err)
		}
	})
}

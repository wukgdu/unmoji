package archive

import (
	"errors"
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
}

package archive

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/yeka/zip"
)

func makeEncryptedZIP(t *testing.T, password string, method zip.EncryptionMethod) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	ew, err := w.Encrypt("项目/报告.txt", password, method)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ew.Write([]byte("encrypted hello")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "encrypted.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEncryptedZIP(t *testing.T) {
	methods := []struct {
		name   string
		method zip.EncryptionMethod
	}{
		{"zipcrypto", zip.StandardEncryption},
		{"aes256", zip.AES256Encryption},
	}
	for _, tc := range methods {
		t.Run(tc.name, func(t *testing.T) {
			path := makeEncryptedZIP(t, "secret", tc.method)

			a, err := Open(path, ZIP)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			if _, ok := a.(*encryptedZIPArchive); !ok {
				t.Fatalf("encrypted ZIP opened as %T, want *encryptedZIPArchive", a)
			}
			if len(a.Entries()) != 1 || !a.Entries()[0].Encrypted {
				t.Fatalf("entries = %+v, want one encrypted entry", a.Entries())
			}
			if _, err := a.Open(0); !errors.Is(err, ErrPasswordRequired) {
				t.Errorf("Open without password = %v, want ErrPasswordRequired", err)
			}

			wrong, err := Open(path, ZIP, OpenOptions{Password: "wrong"})
			if err != nil {
				t.Fatal(err)
			}
			defer wrong.Close()
			if err := wrong.(PasswordVerifier).VerifyPassword(); !errors.Is(err, ErrBadPassword) {
				t.Errorf("VerifyPassword(wrong) = %v, want ErrBadPassword", err)
			}

			good, err := Open(path, ZIP, OpenOptions{Password: "secret"})
			if err != nil {
				t.Fatal(err)
			}
			defer good.Close()
			if err := good.(PasswordVerifier).VerifyPassword(); err != nil {
				t.Errorf("VerifyPassword(secret) = %v", err)
			}
			rc, err := good.Open(0)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			if string(body) != "encrypted hello" {
				t.Errorf("body = %q", body)
			}
		})
	}
}

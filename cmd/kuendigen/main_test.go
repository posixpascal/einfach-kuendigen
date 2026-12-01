package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func copyFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "mietvertrag.json"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "letter.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRenderThenMail(t *testing.T) {
	ctx := context.Background()
	path := copyFixture(t)
	dir := filepath.Dir(path)

	if err := run(ctx, []string{"mail", path, "-no-gpg"}); err == nil {
		t.Fatal("mail before render must fail")
	}
	if err := run(ctx, []string{"render", path}); err != nil {
		t.Fatalf("render: %v", err)
	}
	pdf, err := os.ReadFile(filepath.Join(dir, pdfName))
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("pdf not written: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, pdfName))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != filePerm {
		t.Errorf("pdf permissions = %o, want %o", perm, filePerm)
	}

	if err := run(ctx, []string{"docx", path}); err != nil {
		t.Fatalf("docx: %v", err)
	}
	if info, err := os.Stat(filepath.Join(dir, docxName)); err != nil || info.Mode().Perm() != filePerm {
		t.Fatalf("docx not written privately: %v", err)
	}

	if err := run(ctx, []string{"mail", "-no-gpg", path}); err != nil {
		t.Fatalf("mail: %v", err)
	}
	mailText, err := os.ReadFile(filepath.Join(dir, mailName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(mailText), "An: verwaltung@example.com") {
		t.Errorf("unexpected mail:\n%s", mailText)
	}
}

func TestRenderEmbedsExistingSignature(t *testing.T) {
	path := copyFixture(t)
	dir := filepath.Dir(path)
	if err := os.WriteFile(signaturePath(dir, 1), []byte("not a png"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"render", path}); err == nil {
		t.Fatal("broken signature file must surface as error")
	}
}

func TestRunErrors(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no command", nil, "kein Befehl"},
		{"unknown command", []string{"frobnicate"}, "unbekannter Befehl"},
		{"missing path", []string{"render"}, "letter.json fehlt"},
		{"missing file", []string{"render", "/nonexistent/letter.json"}, "open letter"},
		{"extra args", []string{"render", "../../testdata/mietvertrag.json", "other.json"}, "unerwartete Argumente"},
		{"bad gpg key", []string{"mail", "-key", "--output=/tmp/x", "../../testdata/mietvertrag.json"}, "ungültiger GPG-Schlüssel"},
		{"bad signer", []string{"sign", "-signer", "5", "../../testdata/mietvertrag.json"}, "-signer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := run(ctx, tt.args)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("want error containing %q, got %v", tt.want, err)
			}
		})
	}
}

func TestWritePrivateTightensExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writePrivate(path, []byte("data")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != filePerm {
		t.Errorf("perm = %o, want %o", perm, filePerm)
	}
}

func TestFirstNonEmpty(t *testing.T) {
	if got := firstNonEmpty("", "b", "c"); got != "b" {
		t.Errorf("got %q", got)
	}
	if got := firstNonEmpty("", ""); got != "" {
		t.Errorf("got %q", got)
	}
}

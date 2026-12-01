package letter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func validLetter() Letter {
	return Letter{
		Form:       Textform,
		Sender:     Sender{Name: "Max Mustermann", Street: "Musterstraße 12", ZIP: "12345", City: "Musterstadt"},
		Recipient:  Recipient{Address: []string{"Firma GmbH", "Weg 1", "12345 Ort"}},
		Date:       "2026-12-01",
		Subject:    "Kündigung",
		Salutation: "Sehr geehrte Damen und Herren,",
		Body:       []string{"hiermit kündige ich."},
		Closing:    "Mit freundlichen Grüßen",
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(Letter) Letter
		wantErr string
	}{
		{"valid", func(l Letter) Letter { return l }, ""},
		{"missing sender name", func(l Letter) Letter { l.Sender.Name = " "; return l }, "sender.name is required"},
		{"bad date", func(l Letter) Letter { l.Date = "01.12.2026"; return l }, "date must be YYYY-MM-DD"},
		{"missing form", func(l Letter) Letter { l.Form = ""; return l }, "form must be"},
		{"no recipient", func(l Letter) Letter { l.Recipient.Address = nil; return l }, "recipient.address"},
		{"too many recipient lines", func(l Letter) Letter {
			l.Recipient.Address = []string{"1", "2", "3", "4", "5", "6", "7"}
			return l
		}, "recipient.address"},
		{"empty body", func(l Letter) Letter { l.Body = []string{""}; return l }, "body needs"},
		{"four signers", func(l Letter) Letter { l.Signers = []string{"a", "b", "c", "d"}; return l }, ""},
		{"too many signers", func(l Letter) Letter { l.Signers = []string{"a", "b", "c", "d", "e"}; return l }, "signers"},
		{"too many notations", func(l Letter) Letter { l.Notation = []string{"a", "b", "c"}; return l }, "notation"},
		{"too many references", func(l Letter) Letter {
			l.References = make([]Reference, MaxReferences+1)
			for i := range l.References {
				l.References[i] = Reference{Label: "L", Value: "V"}
			}
			return l
		}, "references supported"},
		{"newline in address", func(l Letter) Letter {
			l.Recipient.Address = []string{"A\nB"}
			return l
		}, "recipient.address[0] must be a single line"},
		{"tab in signer", func(l Letter) Letter { l.Signers = []string{"Max\tM"}; return l }, "signers[0] must be a single line"},
		{"newline in email cc", func(l Letter) Letter { l.Email.CC = []string{"a@b.de\nBcc: x@y.de"}; return l }, "email.cc[0] must be a single line"},
		{"newline in email to", func(l Letter) Letter { l.Email.To = "a@b.de\r\nBcc: x@y.de"; return l }, "email.to must be a single line"},
		{"option as gpg key", func(l Letter) Letter { l.GPGKey = "--output=/tmp/x"; return l }, "gpg_key"},
		{"fingerprint gpg key", func(l Letter) Letter { l.GPGKey = "0xDEADBEEF01234567"; return l }, ""},
		{"email gpg key", func(l Letter) Letter { l.GPGKey = "max@example.org"; return l }, ""},
		{"incomplete reference", func(l Letter) Letter {
			l.References = []Reference{{Label: "Kundennummer"}}
			return l
		}, "references[0]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.mutate(validLetter()).Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("want error containing %q, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestValidateReportsAllErrors(t *testing.T) {
	err := Letter{}.Validate()
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{"sender.name", "subject", "closing", "recipient.address", "body"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "letter.json")
	if err := os.WriteFile(path, []byte(`{"sendr": {}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("want unknown field error, got %v", err)
	}
}

func TestLoadFixture(t *testing.T) {
	l, err := Load(filepath.Join("..", "..", "testdata", "mietvertrag.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := l.SignerNames(); len(got) != 2 {
		t.Errorf("want 2 signers, got %v", got)
	}
}

func TestHelpers(t *testing.T) {
	l := validLetter()
	if got := l.SignerNames(); len(got) != 1 || got[0] != "Max Mustermann" {
		t.Errorf("SignerNames default = %v", got)
	}
	if got, want := l.ReturnLine(), "Max Mustermann · Musterstraße 12 · 12345 Musterstadt"; got != want {
		t.Errorf("ReturnLine = %q, want %q", got, want)
	}
	if got, want := FormatDateLong(time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)), "1. März 2027"; got != want {
		t.Errorf("FormatDateLong = %q, want %q", got, want)
	}
	if got := l.ParsedDate(); got.Day() != 1 || got.Month() != time.December {
		t.Errorf("ParsedDate = %v", got)
	}
}

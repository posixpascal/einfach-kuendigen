// Package letter defines the input model for a cancellation letter and its validation.
package letter

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

// DateLayout is the ISO date format used in letter.json.
const DateLayout = "2006-01-02"

// Layout limits imposed by DIN 5008 Form B.
const (
	MaxRecipientLines = 6 // Anschriftzone holds six lines
	MaxNotationLines  = 2 // Zusatz- und Vermerkzone keeps one line for the return address
	MaxSigners        = 4 // two signature columns, up to two rows (e.g. four co-tenants)
	MaxReferences     = 7 // plus the date row, the Informationsblock must end above the Betreff
)

// gpgKeyPattern accepts a key ID / fingerprint or an e-mail address. Anything
// starting with "-" would be parsed as a gpg option.
var gpgKeyPattern = regexp.MustCompile(`^((0x)?[0-9A-Fa-f]{8,40}|[^\s@<>-][^\s@<>]*@[^\s@<>]+)$`)

// ValidGPGKey reports whether key is safe to pass to gpg.
func ValidGPGKey(key string) bool {
	return gpgKeyPattern.MatchString(key)
}

// Form is the legally required form of the cancellation.
type Form string

const (
	// Schriftform (§ 126 BGB): wet-ink signature, the original must reach the
	// recipient. Required e.g. for residential leases and employment contracts.
	Schriftform Form = "schriftform"
	// Textform (§ 126b BGB): any durable text such as e-mail or PDF suffices.
	Textform Form = "textform"
)

// Sender is the person (or household) issuing the cancellation.
type Sender struct {
	Name   string `json:"name"`
	Street string `json:"street"`
	ZIP    string `json:"zip"`
	City   string `json:"city"`
	Email  string `json:"email,omitempty"`
	Phone  string `json:"phone,omitempty"`
}

// Recipient is the addressee; Address holds the printed lines of the Anschriftzone.
type Recipient struct {
	Address []string `json:"address"`
	Email   string   `json:"email,omitempty"`
}

// Reference is one row of the Informationsblock, e.g. Kundennummer.
type Reference struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Email overrides the generated e-mail text with a short personal cover note.
// Empty fields fall back to the letter: salutation, recipient e-mail, body.
type Email struct {
	To         string   `json:"to,omitempty"`
	CC         []string `json:"cc,omitempty"`
	Salutation string   `json:"salutation,omitempty"`
	Body       []string `json:"body,omitempty"`
}

// Letter is the complete, self-contained description of one cancellation letter.
type Letter struct {
	Form       Form        `json:"form"`
	Sender     Sender      `json:"sender"`
	Recipient  Recipient   `json:"recipient"`
	Notation   []string    `json:"notation,omitempty"` // e.g. "Einschreiben Einwurf"
	References []Reference `json:"references,omitempty"`
	Date       string      `json:"date"`
	Subject    string      `json:"subject"`
	Salutation string      `json:"salutation"`
	Body       []string    `json:"body"`
	Closing    string      `json:"closing"`
	Signers    []string    `json:"signers,omitempty"` // defaults to sender name
	Enclosures []string    `json:"enclosures,omitempty"`
	GPGKey     string      `json:"gpg_key,omitempty"`
	Email      Email       `json:"email,omitzero"`
}

// Load reads and validates a letter from a JSON file. Unknown fields are rejected
// so typos in hand-written JSON surface immediately.
func Load(path string) (Letter, error) {
	f, err := os.Open(path)
	if err != nil {
		return Letter{}, fmt.Errorf("open letter: %w", err)
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	var l Letter
	if err := dec.Decode(&l); err != nil {
		return Letter{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := l.Validate(); err != nil {
		return Letter{}, fmt.Errorf("invalid %s: %w", path, err)
	}
	return l, nil
}

// Validate reports every problem at once so the caller can fix them in one pass.
func (l Letter) Validate() error {
	var errs []error
	required := map[string]string{
		"sender.name":   l.Sender.Name,
		"sender.street": l.Sender.Street,
		"sender.zip":    l.Sender.ZIP,
		"sender.city":   l.Sender.City,
		"subject":       l.Subject,
		"salutation":    l.Salutation,
		"closing":       l.Closing,
		"date":          l.Date,
	}
	for _, field := range slices.Sorted(maps.Keys(required)) {
		if strings.TrimSpace(required[field]) == "" {
			errs = append(errs, fmt.Errorf("%s is required", field))
		}
	}

	if l.Date != "" {
		if _, err := time.Parse(DateLayout, l.Date); err != nil {
			errs = append(errs, fmt.Errorf("date must be YYYY-MM-DD, got %q", l.Date))
		}
	}
	if l.Form != Schriftform && l.Form != Textform {
		errs = append(errs, fmt.Errorf("form must be %q or %q, got %q", Schriftform, Textform, l.Form))
	}
	if n := len(l.Recipient.Address); len(nonEmpty(l.Recipient.Address)) == 0 || n > MaxRecipientLines {
		errs = append(errs, fmt.Errorf("recipient.address needs 1-%d lines, got %d", MaxRecipientLines, n))
	}
	if len(l.Notation) > MaxNotationLines {
		errs = append(errs, fmt.Errorf("notation allows at most %d lines", MaxNotationLines))
	}
	if len(nonEmpty(l.Body)) == 0 {
		errs = append(errs, errors.New("body needs at least one paragraph"))
	}
	if len(l.References) > MaxReferences {
		errs = append(errs, fmt.Errorf("at most %d references supported", MaxReferences))
	}
	if l.GPGKey != "" && !ValidGPGKey(l.GPGKey) {
		errs = append(errs, fmt.Errorf("gpg_key must be a key ID, fingerprint or e-mail address"))
	}
	errs = append(errs, l.singleLineErrors()...)
	if len(l.Signers) > MaxSigners {
		errs = append(errs, fmt.Errorf("at most %d signers supported", MaxSigners))
	}
	for i, r := range l.References {
		if strings.TrimSpace(r.Label) == "" || strings.TrimSpace(r.Value) == "" {
			errs = append(errs, fmt.Errorf("references[%d] needs label and value", i))
		}
	}
	return errors.Join(errs...)
}

// singleLineErrors rejects control characters in fields that are drawn as a
// single line; a "\n" there would silently merge or bypass line limits.
func (l Letter) singleLineErrors() []error {
	fields := map[string]string{
		"sender.name": l.Sender.Name, "sender.street": l.Sender.Street, "sender.zip": l.Sender.ZIP,
		"sender.city": l.Sender.City, "sender.email": l.Sender.Email, "sender.phone": l.Sender.Phone,
		"recipient.email": l.Recipient.Email, "salutation": l.Salutation, "closing": l.Closing,
		"subject": l.Subject, "gpg_key": l.GPGKey,
		"email.to": l.Email.To, "email.salutation": l.Email.Salutation,
	}
	add := func(prefix string, values []string) {
		for i, v := range values {
			fields[fmt.Sprintf("%s[%d]", prefix, i)] = v
		}
	}
	add("recipient.address", l.Recipient.Address)
	add("notation", l.Notation)
	add("signers", l.Signers)
	add("enclosures", l.Enclosures)
	add("email.cc", l.Email.CC)
	for i, r := range l.References {
		fields[fmt.Sprintf("references[%d].label", i)] = r.Label
		fields[fmt.Sprintf("references[%d].value", i)] = r.Value
	}

	var errs []error
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if strings.ContainsAny(fields[name], "\n\r\t") {
			errs = append(errs, fmt.Errorf("%s must be a single line", name))
		}
	}
	return errs
}

// ParsedDate returns the letter date. Call only on a validated letter.
func (l Letter) ParsedDate() time.Time {
	t, _ := time.Parse(DateLayout, l.Date)
	return t
}

// SignerNames returns the printed names below the signature lines.
func (l Letter) SignerNames() []string {
	if len(l.Signers) > 0 {
		return append([]string(nil), l.Signers...)
	}
	return []string{l.Sender.Name}
}

// ReturnLine is the Rücksendeangabe shown above the recipient address.
func (l Letter) ReturnLine() string {
	return fmt.Sprintf("%s · %s · %s %s", l.Sender.Name, l.Sender.Street, l.Sender.ZIP, l.Sender.City)
}

var germanMonths = [...]string{
	"Januar", "Februar", "März", "April", "Mai", "Juni",
	"Juli", "August", "September", "Oktober", "November", "Dezember",
}

// FormatDateLong renders a date as "1. Dezember 2026".
func FormatDateLong(t time.Time) string {
	return fmt.Sprintf("%d. %s %d", t.Day(), germanMonths[t.Month()-1], t.Year())
}

func nonEmpty(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, s := range lines {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

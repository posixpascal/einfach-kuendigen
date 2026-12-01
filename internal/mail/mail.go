// Package mail composes the copy-paste e-mail for a cancellation and signs it
// with OpenPGP via the local gpg installation.
package mail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"unicode/utf8"

	"github.com/posixpascal/einfach-kuendigen/internal/letter"
)

// Attachment is a file referenced from the e-mail body.
type Attachment struct {
	Name string
	Data []byte
}

// SHA256 returns the hex digest printed in the e-mail so the recipient can
// verify the attachment was not altered.
func (a Attachment) SHA256() string {
	sum := sha256.Sum256(a.Data)
	return hex.EncodeToString(sum[:])
}

// wrapColumn keeps lines short enough that mail clients do not re-wrap them,
// which would invalidate the clearsigned text.
const wrapColumn = 72

// wrapText hard-wraps each line at word boundaries; existing newlines stay.
func wrapText(text string, width int) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, wrapLine(line, width)...)
	}
	return strings.Join(out, "\n")
}

func wrapLine(line string, width int) []string {
	words := strings.Fields(line)
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	current := words[0]
	for _, w := range words[1:] {
		if utf8.RuneCountInString(current)+1+utf8.RuneCountInString(w) > width {
			lines = append(lines, current)
			current = w
			continue
		}
		current += " " + w
	}
	return append(lines, current)
}

// Draft is the e-mail proposal. Body is what gets pasted (and clearsigned);
// To and Subject go into the mail client's header fields.
type Draft struct {
	To      string
	CC      []string
	Subject string
	Body    string
}

// Compose builds the e-mail from the letter: the cover note from l.Email if
// present, otherwise the letter wording, plus the sender block and the
// attachment fingerprint.
func Compose(l letter.Letter, att Attachment) Draft {
	body := l.Body
	if len(l.Email.Body) > 0 {
		body = l.Email.Body
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", firstNonEmpty(l.Email.Salutation, l.Salutation))
	for _, p := range body {
		fmt.Fprintf(&b, "%s\n\n", p)
	}
	fmt.Fprintf(&b, "%s\n\n", attachmentNote(l))
	fmt.Fprintf(&b, "%s\n\n", l.Closing)
	fmt.Fprintf(&b, "%s\n", strings.Join(l.SignerNames(), ", "))
	fmt.Fprintf(&b, "%s\n%s %s\n", l.Sender.Street, l.Sender.ZIP, l.Sender.City)
	for _, contact := range []string{l.Sender.Phone, l.Sender.Email} {
		if contact != "" {
			fmt.Fprintf(&b, "%s\n", contact)
		}
	}
	fmt.Fprintf(&b, "\nAnlage: %s\nSHA-256: %s\n", att.Name, att.SHA256())

	to := firstNonEmpty(l.Email.To, l.Recipient.Email, "<E-Mail-Adresse des Empfängers>")
	return Draft{To: to, CC: l.Email.CC, Subject: l.Subject, Body: wrapText(b.String(), wrapColumn)}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// attachmentNote explains the PDF. For Schriftform the e-mail is only an
// advance copy; the legally relevant document is the signed original.
func attachmentNote(l letter.Letter) string {
	date := letter.FormatDateLong(l.ParsedDate())
	my, My := "meiner", "Meine"
	if len(l.SignerNames()) > 1 {
		my, My = "unserer", "Unsere"
	}
	if l.Form == letter.Schriftform {
		return fmt.Sprintf("Diese E-Mail ist eine Vorabinformation. Das eigenhändig unterschriebene Original "+
			"%s Kündigung vom %s erhalten Sie zusätzlich auf dem Postweg; eine Kopie liegt als PDF bei.", my, date)
	}
	return fmt.Sprintf("%s Kündigung vom %s liegt dieser E-Mail zusätzlich als PDF bei.", My, date)
}

// Text renders the draft with header hints for display and email.txt.
func (d Draft) Text() string {
	return d.Header() + "\n" + d.Body
}

// Header lists the fields to fill into the mail client.
func (d Draft) Header() string {
	h := fmt.Sprintf("An: %s\n", d.To)
	if len(d.CC) > 0 {
		h += fmt.Sprintf("CC: %s\n", strings.Join(d.CC, ", "))
	}
	return h + fmt.Sprintf("Betreff: %s\n", d.Subject)
}

// GPG signs data with the gpg binary. Home overrides GNUPGHOME (used in tests).
type GPG struct {
	Binary string
	Key    string // --local-user; empty uses gpg's default key
	Home   string
}

// ClearSign returns an ASCII-armoured clearsigned copy of text, suitable for
// pasting into a mail body.
func (g GPG) ClearSign(ctx context.Context, text string) (string, error) {
	out, err := g.run(ctx, []byte(text), "--clearsign")
	if err != nil {
		return "", fmt.Errorf("clearsign e-mail: %w", err)
	}
	return string(out), nil
}

// DetachSign returns an ASCII-armoured detached signature over data.
func (g GPG) DetachSign(ctx context.Context, data []byte) ([]byte, error) {
	out, err := g.run(ctx, data, "--detach-sign")
	if err != nil {
		return nil, fmt.Errorf("detach-sign attachment: %w", err)
	}
	return out, nil
}

// HasSecretKey reports whether gpg has a usable secret key for g.Key (or any
// key when g.Key is empty). gpg exits 0 on an empty keyring, so the output is
// checked for a "sec" record. A missing gpg binary is returned as an error.
func (g GPG) HasSecretKey(ctx context.Context) (bool, error) {
	args := g.baseArgs("--with-colons", "--list-secret-keys")
	if g.Key != "" {
		args = append(args, "--", g.Key)
	}
	out, err := exec.CommandContext(ctx, g.binary(), args...).Output()
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		return false, nil // gpg reports an unknown key with a non-zero exit
	case err != nil:
		return false, fmt.Errorf("run %s: %w", g.binary(), err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "sec:") {
			return true, nil
		}
	}
	return false, nil
}

func (g GPG) run(ctx context.Context, stdin []byte, mode string) ([]byte, error) {
	args := g.baseArgs("--armor", mode)
	if g.Key != "" {
		args = append(args, "--local-user", g.Key)
	}
	cmd := exec.CommandContext(ctx, g.binary(), args...)
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s: %w: %s", g.binary(), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func (g GPG) baseArgs(extra ...string) []string {
	args := []string{"--batch", "--yes", "--quiet"}
	if g.Home != "" {
		args = append(args, "--homedir", g.Home)
	}
	return append(args, extra...)
}

func (g GPG) binary() string {
	if g.Binary != "" {
		return g.Binary
	}
	return "gpg"
}

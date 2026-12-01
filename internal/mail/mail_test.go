package mail

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/posixpascal/einfach-kuendigen/internal/letter"
)

func fixture(t *testing.T) letter.Letter {
	t.Helper()
	l, err := letter.Load(filepath.Join("..", "..", "testdata", "mietvertrag.json"))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestCompose(t *testing.T) {
	l := fixture(t)
	att := Attachment{Name: "kuendigung.pdf", Data: []byte("pdf")}
	d := Compose(l, att)

	if d.To != "verwaltung@example.com" || d.Subject != l.Subject {
		t.Errorf("headers = %q / %q", d.To, d.Subject)
	}
	for _, want := range []string{
		"Sehr geehrte Frau Schmidt,",
		"fristgerecht zum 28. Februar 2027",
		"Max Mustermann, Erika Mustermann",
		"12345 Musterstadt",
		"Das eigenhändig unterschriebene Original",
		"Anlage: kuendigung.pdf",
		"SHA-256: " + att.SHA256(),
	} {
		if !strings.Contains(normalize(d.Body), want) {
			t.Errorf("body misses %q", want)
		}
	}
	if strings.Contains(d.Body, "Betreff:") {
		t.Error("body must not contain header hints; it is what gets signed")
	}
	if !strings.HasPrefix(d.Text(), "An: verwaltung@example.com\nBetreff: ") {
		t.Errorf("Text() header wrong: %q", d.Text()[:40])
	}
}

func TestComposeUsesCoverNote(t *testing.T) {
	l := fixture(t)
	l.Email = letter.Email{
		To:         "vermieter@example.com",
		CC:         []string{"mitvermieter@example.com"},
		Salutation: "Sehr geehrter Herr Beispiel,",
		Body:       []string{"wie telefonisch angekündigt, erhalten Sie anbei meine Kündigung."},
	}
	d := Compose(l, Attachment{Name: "kuendigung.pdf"})
	body := normalize(d.Body)
	for _, want := range []string{"Sehr geehrter Herr Beispiel,", "wie telefonisch angekündigt", "Das eigenhändig unterschriebene Original", "Anlage: kuendigung.pdf"} {
		if !strings.Contains(body, want) {
			t.Errorf("body misses %q", want)
		}
	}
	if strings.Contains(body, "hiermit kündige ich") || strings.Contains(body, "Frau Schmidt") {
		t.Error("cover note must replace the letter wording and salutation")
	}
	if want := "An: vermieter@example.com\nCC: mitvermieter@example.com\nBetreff: "; !strings.HasPrefix(d.Text(), want) {
		t.Errorf("header = %q", d.Header())
	}
}

// normalize collapses the hard wrapping so assertions can match phrases.
func normalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func TestComposeTextform(t *testing.T) {
	l := fixture(t)
	l.Form = letter.Textform
	d := Compose(l, Attachment{})
	if body := normalize(d.Body); strings.Contains(body, "Original") || !strings.Contains(body, "liegt dieser E-Mail zusätzlich als PDF bei") {
		t.Errorf("textform note wrong:\n%s", d.Body)
	}
}

func TestComposePlaceholderWithoutEmail(t *testing.T) {
	l := fixture(t)
	l.Recipient.Email = ""
	if d := Compose(l, Attachment{}); !strings.HasPrefix(d.To, "<") {
		t.Errorf("want placeholder, got %q", d.To)
	}
}

func TestComposeWrapsLines(t *testing.T) {
	d := Compose(fixture(t), Attachment{Name: "kuendigung.pdf"})
	for _, line := range strings.Split(d.Body, "\n") {
		if n := len([]rune(line)); n > wrapColumn && strings.Contains(line, " ") {
			t.Errorf("line has %d runes: %q", n, line)
		}
	}
}

func TestHasSecretKeyMissingBinary(t *testing.T) {
	_, err := GPG{Binary: "/nonexistent/gpg"}.HasSecretKey(context.Background())
	if err == nil {
		t.Fatal("want error for missing binary")
	}
}

func TestSHA256(t *testing.T) {
	// echo -n abc | shasum -a 256
	want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := (Attachment{Data: []byte("abc")}).SHA256(); got != want {
		t.Errorf("got %s", got)
	}
}

// TestGPGRoundTrip signs with a throwaway key in a temporary keyring and
// verifies both signatures with gpg itself.
func TestGPGRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("gpg"); err != nil {
		t.Skip("gpg not installed")
	}
	// gpg-agent sockets must fit into sun_path; t.TempDir() can be too long on macOS.
	home, err := os.MkdirTemp("/tmp", "gpgtest")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = exec.Command("gpgconf", "--homedir", home, "--kill", "gpg-agent").Run()
		_ = os.RemoveAll(home)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if ok, err := (GPG{Home: home}).HasSecretKey(ctx); ok || err != nil {
		t.Fatal("empty keyring must not report a secret key")
	}

	gen := exec.CommandContext(ctx, "gpg", "--homedir", home, "--batch", "--passphrase", "",
		"--quick-gen-key", "Test <test@example.org>", "ed25519", "sign", "never")
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("generate key: %v\n%s", err, out)
	}

	g := GPG{Home: home, Key: "test@example.org"}
	for _, probe := range []GPG{g, {Home: home}} {
		if ok, err := probe.HasSecretKey(ctx); !ok || err != nil {
			t.Fatalf("expected secret key for %q: %v", probe.Key, err)
		}
	}
	if ok, _ := (GPG{Home: home, Key: "nobody@example.org"}).HasSecretKey(ctx); ok {
		t.Fatal("unexpected secret key for unknown user")
	}
	if ok, _ := (GPG{Home: home, Key: "--homedir=/nonexistent"}).HasSecretKey(ctx); ok {
		t.Fatal("option-like key must be treated as a user ID")
	}

	signed, err := g.ClearSign(ctx, "Sehr geehrte Damen und Herren,\nhiermit kündige ich.\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(signed, "BEGIN PGP SIGNED MESSAGE") || !strings.Contains(signed, "hiermit kündige ich.") {
		t.Fatalf("unexpected clearsign output:\n%s", signed)
	}
	verify(ctx, t, home, []byte(signed))

	data := []byte("%PDF-fake")
	sig, err := g.DetachSign(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	dataPath := filepath.Join(home, "doc.pdf")
	sigPath := dataPath + ".asc"
	if err := os.WriteFile(dataPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sigPath, sig, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, "gpg", "--homedir", home, "--verify", sigPath, dataPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("detached signature does not verify: %v\n%s", err, out)
	}
}

func verify(ctx context.Context, t *testing.T, home string, signed []byte) {
	t.Helper()
	cmd := exec.CommandContext(ctx, "gpg", "--homedir", home, "--verify")
	cmd.Stdin = strings.NewReader(string(signed))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("clearsigned text does not verify: %v\n%s", err, out)
	}
}

func TestAttachmentNotePlural(t *testing.T) {
	l := fixture(t)
	l.Signers = []string{"Anna Eins", "Bernd Zwei"}
	if got := attachmentNote(l); !strings.Contains(got, "unserer Kündigung") {
		t.Errorf("want plural, got %q", got)
	}
	l.Signers = []string{"Anna Eins"}
	if got := attachmentNote(l); !strings.Contains(got, "meiner Kündigung") {
		t.Errorf("want singular, got %q", got)
	}
}

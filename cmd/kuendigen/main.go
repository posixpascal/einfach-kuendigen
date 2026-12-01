// Command kuendigen renders, signs and mails cancellation letters described by
// a letter.json file. All outputs are written next to that file.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"github.com/posixpascal/einfach-kuendigen/internal/docx"
	"github.com/posixpascal/einfach-kuendigen/internal/letter"
	"github.com/posixpascal/einfach-kuendigen/internal/mail"
	"github.com/posixpascal/einfach-kuendigen/internal/render"
	"github.com/posixpascal/einfach-kuendigen/internal/signui"
)

const (
	pdfName      = "kuendigung.pdf"
	docxName     = "kuendigung.docx"
	mailName     = "email.txt"
	mailSigName  = "email-body.asc"
	pdfSigSuffix = ".asc"
	filePerm     = 0o600
)

const usage = `kuendigen – Kündigungsschreiben nach DIN 5008 erzeugen

  kuendigen render <letter.json>                      PDF erzeugen (bettet vorhandene signature-N.png ein)
  kuendigen sign   <letter.json> [-signer N] [-timeout 10m] [-no-open]  Unterschrift im Browser zeichnen, PDF neu erzeugen
  kuendigen docx   <letter.json>                      Word-Datei erzeugen (gleiches Layout, bettet signature-N.png ein)
  kuendigen mail   <letter.json> [-no-gpg] [-key ID]  E-Mail-Text erzeugen und per OpenPGP signieren
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("kein Befehl angegeben")
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "render":
		return cmdRender(rest)
	case "sign":
		return cmdSign(ctx, rest)
	case "docx":
		return cmdDocx(rest)
	case "mail":
		return cmdMail(ctx, rest)
	default:
		fmt.Fprint(os.Stderr, usage)
		return fmt.Errorf("unbekannter Befehl %q", cmd)
	}
}

// parse handles flags placed before or after the letter path.
func parse(fs *flag.FlagSet, args []string) (string, error) {
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if fs.NArg() == 0 {
		return "", errors.New("Pfad zu letter.json fehlt")
	}
	path := fs.Arg(0)
	if err := fs.Parse(fs.Args()[1:]); err != nil {
		return "", err
	}
	if fs.NArg() > 0 {
		return "", fmt.Errorf("unerwartete Argumente: %v", fs.Args())
	}
	return path, nil
}

// writePrivate writes personal data with mode 0600, also when the file
// already existed with a broader mode.
func writePrivate(path string, data []byte) error {
	if err := os.WriteFile(path, data, filePerm); err != nil {
		return err
	}
	return os.Chmod(path, filePerm)
}

func cmdRender(args []string) error {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	path, err := parse(fs, args)
	if err != nil {
		return err
	}
	l, err := letter.Load(path)
	if err != nil {
		return err
	}
	out, err := renderPDF(l, filepath.Dir(path))
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

func cmdDocx(args []string) error {
	fs := flag.NewFlagSet("docx", flag.ContinueOnError)
	path, err := parse(fs, args)
	if err != nil {
		return err
	}
	l, err := letter.Load(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	sigs, err := loadSignatures(dir, len(l.SignerNames()))
	if err != nil {
		return err
	}
	data, err := docx.DOCX(l, sigs)
	if err != nil {
		return err
	}
	out := filepath.Join(dir, docxName)
	if err := writePrivate(out, data); err != nil {
		return fmt.Errorf("Word-Datei speichern: %w", err)
	}
	fmt.Println(out)
	return nil
}

func cmdSign(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)
	signer := fs.Int("signer", 1, "welcher Unterzeichner (1-basiert)")
	timeout := fs.Duration("timeout", 10*time.Minute, "maximale Wartezeit auf die Unterschrift")
	noOpen := fs.Bool("no-open", false, "Browser nicht öffnen, nur URL ausgeben")
	path, err := parse(fs, args)
	if err != nil {
		return err
	}
	l, err := letter.Load(path)
	if err != nil {
		return err
	}
	names := l.SignerNames()
	if *signer < 1 || *signer > len(names) {
		return fmt.Errorf("-signer muss zwischen 1 und %d liegen", len(names))
	}

	if l.Form == letter.Schriftform {
		fmt.Fprintln(os.Stderr, "Hinweis: Schriftform (§ 126 BGB) – eine gezeichnete Unterschrift im PDF genügt nicht.\n"+
			"Für die Zustellung das PDF ausdrucken und eigenhändig unterschreiben.")
	}
	req := signui.Request{Signer: names[*signer-1], Subject: l.Subject}
	open := openBrowser
	if *noOpen {
		open = printURL
	}
	png, err := signui.Capture(ctx, req, *timeout, open)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := writePrivate(signaturePath(dir, *signer), png); err != nil {
		return fmt.Errorf("Unterschrift speichern: %w", err)
	}
	out, err := renderPDF(l, dir)
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

func cmdMail(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("mail", flag.ContinueOnError)
	noGPG := fs.Bool("no-gpg", false, "nicht signieren")
	key := fs.String("key", "", "GPG-Schlüssel (überschreibt gpg_key aus letter.json)")
	path, err := parse(fs, args)
	if err != nil {
		return err
	}
	l, err := letter.Load(path)
	if err != nil {
		return err
	}
	gpg := mail.GPG{Key: firstNonEmpty(*key, l.GPGKey)}
	if gpg.Key != "" && !letter.ValidGPGKey(gpg.Key) {
		return fmt.Errorf("ungültiger GPG-Schlüssel %q: Key-ID, Fingerprint oder E-Mail erwartet", gpg.Key)
	}
	dir := filepath.Dir(path)
	pdfPath := filepath.Join(dir, pdfName)
	pdf, err := os.ReadFile(pdfPath)
	if err != nil {
		return fmt.Errorf("PDF fehlt, zuerst `kuendigen render` ausführen: %w", err)
	}

	draft := mail.Compose(l, mail.Attachment{Name: pdfName, Data: pdf})
	if err := writePrivate(filepath.Join(dir, mailName), []byte(draft.Text())); err != nil {
		return fmt.Errorf("E-Mail speichern: %w", err)
	}
	if *noGPG {
		fmt.Print(draft.Text())
		return nil
	}

	hasKey, err := gpg.HasSecretKey(ctx)
	if err != nil {
		return fmt.Errorf("gpg nicht verfügbar (mit -no-gpg unsigniert erzeugen): %w", err)
	}
	if !hasKey {
		return errors.New("kein GPG-Secret-Key gefunden. Anlegen mit:\n  gpg --quick-gen-key \"Name <mail@example.org>\" ed25519 sign 2y\noder mit -no-gpg unsigniert erzeugen")
	}
	signed, err := gpg.ClearSign(ctx, draft.Body)
	if err != nil {
		return err
	}
	sig, err := gpg.DetachSign(ctx, pdf)
	if err != nil {
		return err
	}
	if err := writePrivate(filepath.Join(dir, mailSigName), []byte(signed)); err != nil {
		return fmt.Errorf("signierte E-Mail speichern: %w", err)
	}
	if err := writePrivate(pdfPath+pdfSigSuffix, sig); err != nil {
		return fmt.Errorf("PDF-Signatur speichern: %w", err)
	}
	fmt.Printf("%s\n%s", draft.Header(), signed)
	return nil
}

// loadSignatures reads signature-N.png for each signer; missing files are nil.
func loadSignatures(dir string, n int) ([][]byte, error) {
	sigs := make([][]byte, n)
	for i := range sigs {
		data, err := os.ReadFile(signaturePath(dir, i+1))
		switch {
		case err == nil:
			sigs[i] = data
		case !errors.Is(err, os.ErrNotExist):
			return nil, fmt.Errorf("Unterschrift %d lesen: %w", i+1, err)
		}
	}
	return sigs, nil
}

func renderPDF(l letter.Letter, dir string) (string, error) {
	sigs, err := loadSignatures(dir, len(l.SignerNames()))
	if err != nil {
		return "", err
	}
	pdf, err := render.PDF(l, sigs)
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, pdfName)
	if err := writePrivate(out, pdf); err != nil {
		return "", fmt.Errorf("PDF speichern: %w", err)
	}
	return out, nil
}

func signaturePath(dir string, signer int) string {
	return filepath.Join(dir, fmt.Sprintf("signature-%d.png", signer))
}

func printURL(url string) error {
	fmt.Fprintln(os.Stderr, "Unterschriftenseite:", url)
	return nil
}

func openBrowser(url string) error {
	_ = printURL(url)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

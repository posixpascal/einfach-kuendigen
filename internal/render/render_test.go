package render

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/posixpascal/einfach-kuendigen/internal/letter"
)

func loadFixture(t *testing.T) letter.Letter {
	t.Helper()
	l, err := letter.Load(filepath.Join("..", "..", "testdata", "mietvertrag.json"))
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	return l
}

func TestPDFProducesA4Document(t *testing.T) {
	out, err := PDF(loadFixture(t), nil)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !bytes.HasPrefix(out, []byte("%PDF-")) {
		t.Fatal("output is not a PDF")
	}
	if !bytes.Contains(out, []byte("595.28 841.89")) {
		t.Error("page size is not A4")
	}
	if n := pageCount(out); n != 1 {
		t.Errorf("want 1 page, got %d", n)
	}
	writeDebug(t, "fixture.pdf", out)
}

// pageCount counts page objects; "/Type /Pages" is the page tree, not a page.
func pageCount(pdf []byte) int {
	return bytes.Count(pdf, []byte("/Type /Page")) - bytes.Count(pdf, []byte("/Type /Pages"))
}

func signaturePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 300, 100))
	for x := 20; x < 280; x++ {
		img.Set(x, 50+(x%30)-15, color.NRGBA{R: 27, G: 42, B: 107, A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPDFEmbedsSignature(t *testing.T) {
	l := loadFixture(t)
	plain, err := PDF(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := PDF(l, [][]byte{signaturePNG(t), nil})
	if err != nil {
		t.Fatalf("render with signature: %v", err)
	}
	if !bytes.Contains(signed, []byte("/Subtype /Image")) {
		t.Error("signature image missing")
	}
	if bytes.Contains(plain, []byte("/Subtype /Image")) {
		t.Error("unsigned letter must not contain images")
	}
	writeDebug(t, "signed.pdf", signed)
}

func TestPDFRejectsBrokenSignature(t *testing.T) {
	if _, err := PDF(loadFixture(t), [][]byte{[]byte("nope")}); err == nil {
		t.Fatal("want error for invalid PNG")
	}
}

func TestPDFPaginatesLongLetters(t *testing.T) {
	l := loadFixture(t)
	long := strings.Repeat("Dieser Absatz ist absichtlich lang, um den Seitenumbruch zu prüfen. ", 12)
	l.Body = append(append([]string(nil), l.Body...), long, long, long, long)
	l.Enclosures = []string{"Kopie des Mietvertrags", "Übergabeprotokoll"}
	out, err := PDF(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := pageCount(out); n < 2 {
		t.Fatalf("want at least 2 pages, got %d", n)
	}
	writeDebug(t, "long.pdf", out)
}

func TestPDFRejectsOverlongReference(t *testing.T) {
	l := loadFixture(t)
	l.References = []letter.Reference{{Label: "Vertrag", Value: strings.Repeat("X", 60)}}
	if _, err := PDF(l, nil); err == nil || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("want too long error, got %v", err)
	}
}

func TestPDFRejectsInvalidLetter(t *testing.T) {
	if _, err := PDF(letter.Letter{}, nil); err == nil {
		t.Fatal("want validation error")
	}
}

func writeDebug(t *testing.T, name string, data []byte) {
	t.Helper()
	if dir := os.Getenv("RENDER_OUT"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPDFRejectsLinesThatLeaveTheirZone(t *testing.T) {
	long := "Hausverwaltung Beispiel Immobilienverwaltungsgesellschaft mbH & Co. KG"
	tests := []struct {
		name   string
		mutate func(letter.Letter) letter.Letter
		want   string
	}{
		{"address", func(l letter.Letter) letter.Letter {
			l.Recipient.Address = []string{long}
			return l
		}, "address line"},
		{"return line", func(l letter.Letter) letter.Letter {
			l.Sender.Name = "Maximilian Alexander und Erika Josefine Mustermann-Schulze"
			return l
		}, "return line"},
		{"notation", func(l letter.Letter) letter.Letter {
			l.Notation = []string{long}
			return l
		}, "notation"},
		{"closing", func(l letter.Letter) letter.Letter {
			l.Closing = strings.Repeat("Mit freundlichen Grüßen ", 6)
			return l
		}, "closing"},
		{"signer", func(l letter.Letter) letter.Letter {
			l.Signers = []string{strings.Repeat("Mustermann", 6)}
			return l
		}, "signer name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := PDF(tt.mutate(loadFixture(t)), nil)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("want %q error, got %v", tt.want, err)
			}
		})
	}
}

func TestPDFRejectsHugeSignature(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 5000, 2000))); err != nil {
		t.Fatal(err)
	}
	if _, err := PDF(loadFixture(t), [][]byte{buf.Bytes()}); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("want too large error, got %v", err)
	}
}

func TestWrapSplitsOverlongWords(t *testing.T) {
	d, err := draw(loadFixture(t), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	url := "https://example.org/" + strings.Repeat("abcdefghij", 20)
	lines, err := d.wrap("Siehe "+url, "", bodySize, contentWidth)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) < 2 {
		t.Fatalf("want split, got %d lines", len(lines))
	}
	for _, line := range lines {
		w, err := d.measure(line, "", bodySize)
		if err != nil {
			t.Fatal(err)
		}
		if w > contentWidth {
			t.Errorf("line %q is %.1f mm wide", line, w)
		}
	}
	if got := strings.ReplaceAll(strings.Join(lines, ""), " ", ""); got != "Siehe"+url {
		t.Error("splitting lost characters")
	}
}

func TestPDFFourSignersInTwoRows(t *testing.T) {
	l := loadFixture(t)
	l.Signers = []string{"Anna Eins", "Bernd Zwei", "Clara Drei", "David Vier"}
	out, err := PDF(l, [][]byte{nil, nil, nil, signaturePNG(t)})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	writeDebug(t, "four-signers.pdf", out)
}

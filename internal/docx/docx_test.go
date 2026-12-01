package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"path/filepath"
	"strings"
	"testing"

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

func signaturePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	img.Set(10, 10, color.Black)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func unzip(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = b
	}
	return files
}

func wellFormed(t *testing.T, name string, data []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		if _, err := dec.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Fatalf("%s is not well-formed XML: %v", name, err)
		}
	}
}

func TestDOCXContainsLetter(t *testing.T) {
	l := fixture(t)
	l.Body = append(l.Body, "Sonderzeichen <&> bleiben erhalten")
	data, err := DOCX(l, [][]byte{signaturePNG(t), nil})
	if err != nil {
		t.Fatal(err)
	}
	files := unzip(t, data)
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "word/document.xml", "word/styles.xml",
		"word/_rels/document.xml.rels", "docProps/core.xml", "word/media/rIdSig1.png"} {
		content, ok := files[name]
		if !ok {
			t.Fatalf("missing %s", name)
		}
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
			wellFormed(t, name, content)
		}
	}
	if _, ok := files["word/media/rIdSig2.png"]; ok {
		t.Error("second signer has no signature, no image expected")
	}
	doc := string(files["word/document.xml"])
	for _, want := range []string{
		"Max Mustermann · Musterstraße 12 · 12345 Musterstadt",
		"Hausverwaltung Beispiel GmbH", "Einschreiben Einwurf",
		"1. Dezember 2026", "Sehr geehrte Frau Schmidt,",
		"fristgerecht zum 28. Februar 2027", "Erika Mustermann",
		"Sonderzeichen &lt;&amp;&gt; bleiben erhalten",
		`r:embed="rIdSig1"`, `<w:pgSz w:w="11906" w:h="16838"/>`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("document.xml misses %q", want)
		}
	}
}

func TestDOCXIsDeterministic(t *testing.T) {
	a, err := DOCX(fixture(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := DOCX(fixture(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Error("same input must give identical bytes")
	}
}

func TestDOCXRejects(t *testing.T) {
	tests := []struct {
		name string
		l    func(letter.Letter) letter.Letter
		sigs [][]byte
	}{
		{"invalid letter", func(l letter.Letter) letter.Letter { l.Subject = ""; return l }, nil},
		{"broken signature", func(l letter.Letter) letter.Letter { return l }, [][]byte{[]byte("no png")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := DOCX(tt.l(fixture(t)), tt.sigs); err == nil {
				t.Fatal("want error")
			}
		})
	}
}

func TestDOCXFourSigners(t *testing.T) {
	l, err := letter.Load(filepath.Join("..", "..", "testdata", "mietvertrag.json"))
	if err != nil {
		t.Fatal(err)
	}
	l.Signers = []string{"Anna Eins", "Bernd Zwei", "Clara Drei", "David Vier"}
	out, err := DOCX(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("word/document.xml")) {
		t.Fatal("missing document part")
	}
}

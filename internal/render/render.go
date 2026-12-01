// Package render turns a letter into a DIN 5008 Form B compliant A4 PDF.
package render

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	_ "image/png" // register PNG decoder for signature images
	"strings"

	"github.com/signintech/gopdf"

	"github.com/posixpascal/einfach-kuendigen/internal/letter"
)

//go:embed fonts/LiberationSans-Regular.ttf
var fontRegular []byte

//go:embed fonts/LiberationSans-Bold.ttf
var fontBold []byte

// PDF renders the letter. signatures[i] is an optional PNG for signer i; nil
// leaves room for a handwritten signature.
func PDF(l letter.Letter, signatures [][]byte) ([]byte, error) {
	if err := l.Validate(); err != nil {
		return nil, fmt.Errorf("validate letter: %w", err)
	}
	// First pass counts pages so every page can say "Seite x von y".
	first, err := draw(l, signatures, 0)
	if err != nil {
		return nil, err
	}
	if first.page == 1 {
		return first.bytes()
	}
	second, err := draw(l, signatures, first.page)
	if err != nil {
		return nil, err
	}
	return second.bytes()
}

type doc struct {
	pdf   *gopdf.GoPdf
	y     float64 // current baseline
	page  int
	total int
}

func draw(l letter.Letter, signatures [][]byte, totalPages int) (*doc, error) {
	pdf := &gopdf.GoPdf{}
	// gopdf's built-in A4 is rounded to 595 × 842 pt; give the exact size in mm.
	pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: pageWidth, H: pageHeight}, Unit: gopdf.UnitMM})
	pdf.SetInfo(gopdf.PdfInfo{
		Title:        l.Subject,
		Author:       l.Sender.Name,
		Subject:      l.Subject,
		Creator:      "einfach-kuendigen",
		Producer:     "einfach-kuendigen",
		CreationDate: l.ParsedDate(),
	})
	if err := pdf.AddTTFFontData(fontFamily, fontRegular); err != nil {
		return nil, fmt.Errorf("load regular font: %w", err)
	}
	if err := pdf.AddTTFFontDataWithOption(fontFamily, fontBold, gopdf.TtfOption{Style: gopdf.Bold}); err != nil {
		return nil, fmt.Errorf("load bold font: %w", err)
	}

	d := &doc{pdf: pdf, total: totalPages}
	d.newPage()

	steps := []func() error{
		func() error { return d.header(l.Sender) },
		func() error { return d.addressField(l) },
		func() error { return d.infoBlock(l) },
		func() error { return d.body(l) },
		func() error { return d.signatures(l.SignerNames(), signatures) },
		func() error { return d.enclosures(l.Enclosures) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	if err := d.pageNumber(); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *doc) bytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := d.pdf.Write(&buf); err != nil {
		return nil, fmt.Errorf("write pdf: %w", err)
	}
	return buf.Bytes(), nil
}

func (d *doc) newPage() {
	d.pdf.AddPage()
	d.page++
	d.y = continuationTop
	d.marks()
}

// breakIfNeeded starts a new page when `need` millimetres would overflow.
func (d *doc) breakIfNeeded(need float64) error {
	if d.y+need <= bottomLimit {
		return nil
	}
	if err := d.pageNumber(); err != nil {
		return err
	}
	d.newPage()
	return nil
}

func (d *doc) marks() {
	d.pdf.SetStrokeColor(colorMarks.r, colorMarks.g, colorMarks.b)
	d.pdf.SetLineWidth(0.2)
	d.pdf.Line(markX1, foldMarkTop, markX2, foldMarkTop)
	d.pdf.Line(markX1, punchMark, punchMarkX2, punchMark)
	d.pdf.Line(markX1, foldMarkBottom, markX2, foldMarkBottom)
}

func (d *doc) header(s letter.Sender) error {
	if err := d.textRight(s.Name, contentRight, headerNameBaseline, "B", nameSize, colorText); err != nil {
		return err
	}
	lines := []string{s.Street, s.ZIP + " " + s.City}
	if contact := joinNonEmpty(" · ", s.Phone, s.Email); contact != "" {
		lines = append(lines, contact)
	}
	for i, line := range lines {
		y := headerLineBaseline + float64(i)*infoLine
		if err := d.textRight(line, contentRight, y, "", headerSize, colorMuted); err != nil {
			return err
		}
	}
	return nil
}

func (d *doc) addressField(l letter.Letter) error {
	// Zusatz- und Vermerkzone is filled bottom-up: return line last, notations above.
	returnBaseline := addressZoneTop - 1.5
	if err := d.fit("return line", l.ReturnLine(), "", smallSize, addressTextWidth); err != nil {
		return err
	}
	if err := d.text(l.ReturnLine(), addressTextX, returnBaseline, "", smallSize, colorMuted); err != nil {
		return err
	}
	for i, n := range l.Notation {
		if err := d.fit("notation", n, "B", infoLabelSize, addressTextWidth); err != nil {
			return err
		}
		y := returnBaseline - float64(len(l.Notation)-i)*(smallLine+0.8)
		if err := d.text(n, addressTextX, y, "B", infoLabelSize, colorText); err != nil {
			return err
		}
	}
	for i, line := range l.Recipient.Address {
		if err := d.fit("address line", line, "", bodySize, addressTextWidth); err != nil {
			return err
		}
		y := addressZoneTop + ascent + 0.5 + float64(i)*lineHeight
		if err := d.text(line, addressTextX, y, "", bodySize, colorText); err != nil {
			return err
		}
	}
	return nil
}

func (d *doc) infoBlock(l letter.Letter) error {
	rows := append(append([]letter.Reference(nil), l.References...),
		letter.Reference{Label: "Datum", Value: letter.FormatDateLong(l.ParsedDate())})

	labelWidth := 0.0
	for _, r := range rows {
		w, err := d.measure(r.Label, "", infoLabelSize)
		if err != nil {
			return err
		}
		labelWidth = max(labelWidth, w)
	}
	valueX := infoX + labelWidth + infoGap

	for i, r := range rows {
		y := infoTop + ascent + float64(i)*infoLine
		if err := d.text(r.Label, infoX, y, "", infoLabelSize, colorMuted); err != nil {
			return err
		}
		w, err := d.measure(r.Value, "", infoValueSize)
		if err != nil {
			return err
		}
		if valueX+w > contentRight {
			return fmt.Errorf("reference %q is too long for the information block", r.Label)
		}
		if err := d.text(r.Value, valueX, y, "", infoValueSize, colorText); err != nil {
			return err
		}
	}
	return nil
}

func (d *doc) body(l letter.Letter) error {
	d.y = subjectTop + ascent
	if err := d.paragraph(l.Subject, "B"); err != nil {
		return err
	}
	d.y += 2 * lineHeight
	if err := d.paragraph(l.Salutation, ""); err != nil {
		return err
	}
	for _, p := range l.Body {
		d.y += lineHeight
		if err := d.paragraph(p, ""); err != nil {
			return err
		}
	}
	// Keep closing and signatures together; the closing must be a single line.
	if err := d.fit("closing", l.Closing, "", bodySize, contentWidth); err != nil {
		return err
	}
	d.y += lineHeight
	if err := d.breakIfNeeded(signatureHeight + 3*lineHeight); err != nil {
		return err
	}
	return d.paragraph(l.Closing, "")
}

// paragraph writes wrapped text; a "\n" forces a line break. The cursor ends
// one line below the last written line.
func (d *doc) paragraph(text, style string) error {
	for _, hard := range strings.Split(text, "\n") {
		lines, err := d.wrap(hard, style, bodySize, contentWidth)
		if err != nil {
			return err
		}
		for _, line := range lines {
			if err := d.breakIfNeeded(0); err != nil {
				return err
			}
			if err := d.text(line, marginLeft, d.y, style, bodySize, colorText); err != nil {
				return err
			}
			d.y += lineHeight
		}
	}
	return nil
}

func (d *doc) signatures(names []string, images [][]byte) error {
	for row := 0; row*signersPerRow < len(names); row++ {
		if row > 0 {
			d.y += lineHeight
			if err := d.breakIfNeeded(signatureHeight + lineHeight); err != nil {
				return err
			}
		}
		lineY := d.y + signatureHeight - lineHeight
		for col := 0; col < signersPerRow && row*signersPerRow+col < len(names); col++ {
			i := row*signersPerRow + col
			name := names[i]
			if err := d.fit("signer name", name, "", headerSize, signatureWidth); err != nil {
				return err
			}
			x := marginLeft + float64(col)*signatureColumn
			if i < len(images) && images[i] != nil {
				if err := d.signatureImage(images[i], x, lineY); err != nil {
					return fmt.Errorf("signature %d: %w", i+1, err)
				}
			}
			d.pdf.SetStrokeColor(colorMuted.r, colorMuted.g, colorMuted.b)
			d.pdf.SetLineWidth(0.2)
			d.pdf.Line(x, lineY, x+signatureWidth, lineY)
			if err := d.text(name, x, lineY+ascent+1, "", headerSize, colorText); err != nil {
				return err
			}
		}
		d.y = lineY + ascent + 1 + lineHeight
	}
	return nil
}

// signatureImage fits the PNG into the box above the signature line, bottom-aligned.
func (d *doc) signatureImage(png []byte, x, lineY float64) error {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(png))
	if err != nil {
		return fmt.Errorf("decode png: %w", err)
	}
	if cfg.Width == 0 || cfg.Height == 0 {
		return fmt.Errorf("empty image")
	}
	if cfg.Width*cfg.Height > MaxSignaturePixels {
		return fmt.Errorf("image too large: %dx%d", cfg.Width, cfg.Height)
	}
	boxH := signatureHeight - 2
	scale := min(signatureWidth/float64(cfg.Width), boxH/float64(cfg.Height))
	w, h := float64(cfg.Width)*scale, float64(cfg.Height)*scale

	holder, err := gopdf.ImageHolderByBytes(png)
	if err != nil {
		return fmt.Errorf("load png: %w", err)
	}
	// The signature slightly overlaps the line, like ink on paper.
	return d.pdf.ImageByHolder(holder, x, lineY-h+1, &gopdf.Rect{W: w, H: h})
}

func (d *doc) enclosures(items []string) error {
	if len(items) == 0 {
		return nil
	}
	d.y += lineHeight
	label := "Anlage"
	if len(items) > 1 {
		label = "Anlagen"
	}
	if err := d.paragraph(label, "B"); err != nil {
		return err
	}
	for _, item := range items {
		if err := d.paragraph(item, ""); err != nil {
			return err
		}
	}
	return nil
}

func (d *doc) pageNumber() error {
	if d.total <= 1 {
		return nil
	}
	label := fmt.Sprintf("Seite %d von %d", d.page, d.total)
	return d.textRight(label, contentRight, pageNumberBottom, "", infoLabelSize, colorMuted)
}

func joinNonEmpty(sep string, parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}

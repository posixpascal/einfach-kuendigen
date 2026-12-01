// Package docx renders a letter as an editable Word document that mirrors the
// DIN 5008 Form B layout of the PDF: sender header, address field with return
// line, Informationsblock, body and signature lines.
package docx

import (
	"bytes"
	"fmt"
	"image/png"
	"strings"

	"github.com/posixpascal/einfach-kuendigen/internal/letter"
)

// Layout in millimetres, matching internal/render where Word allows it.
const (
	pageTop       = 14.0
	marginLeft    = 25.0
	marginRight   = 20.0
	marginBottom  = 20.0
	contentWidth  = 210.0 - marginLeft - marginRight
	addressTop    = 45.0 // Anschriftfeld
	addressWidth  = 80.0
	infoX         = 125.0 // Informationsblock
	infoOffset    = 5.0   // starts at 50 mm
	infoLabelTab  = 15.0
	notationZone  = 17.7
	returnLineH   = 3.2
	notationLineH = 4.0
	lineHeight    = 4.5
	headerNameH   = 6.0
	headerLineH   = 4.0
	infoLineH     = 4.2
	signatureH    = 18.0
	signatureW    = 65.0
	signerColumn  = 85.0
	grey          = "666666"
)

// DOCX returns the Word document for l. signatures[i] is the PNG for signer
// i+1 or nil for an empty signature line.
func DOCX(l letter.Letter, signatures [][]byte) ([]byte, error) {
	if err := l.Validate(); err != nil {
		return nil, err
	}
	b := &builder{}
	b.header(l.Sender)
	b.fields(l)
	b.body(l)
	if err := b.signatures(l.SignerNames(), signatures); err != nil {
		return nil, err
	}
	b.enclosures(l.Enclosures)
	return b.pack(l)
}

type media struct {
	id   string
	data []byte
}

type builder struct {
	doc    strings.Builder
	images []media
}

// twips converts millimetres to twentieths of a point.
func twips(mm float64) int { return int(mm*56.6929 + 0.5) }

// emu converts millimetres to English Metric Units used by DrawingML.
func emu(mm float64) int { return int(mm * 36000) }

func esc(s string) string {
	var buf bytes.Buffer
	_ = xmlEscape(&buf, s)
	return buf.String()
}

type runStyle struct {
	size  float64
	bold  bool
	color string
}

func run(text string, st runStyle) string {
	var rpr strings.Builder
	if st.bold {
		rpr.WriteString("<w:b/>")
	}
	if st.color != "" {
		fmt.Fprintf(&rpr, `<w:color w:val="%s"/>`, st.color)
	}
	fmt.Fprintf(&rpr, `<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, int(st.size*2), int(st.size*2))
	var out strings.Builder
	for i, line := range strings.Split(text, "\n") {
		out.WriteString("<w:r><w:rPr>" + rpr.String() + "</w:rPr>")
		if i > 0 {
			out.WriteString("<w:br/>")
		}
		for j, part := range strings.Split(line, "\t") {
			if j > 0 {
				out.WriteString("<w:tab/>")
			}
			fmt.Fprintf(&out, `<w:t xml:space="preserve">%s</w:t>`, esc(part))
		}
		out.WriteString("</w:r>")
	}
	return out.String()
}

type paraStyle struct {
	line, before, after float64 // mm; line is exact line height
	right               bool
	tab                 float64 // left tab stop in mm, 0 = none
	rightIndent         float64
	bottomBorder        bool
}

// para writes a paragraph; pPr children follow the schema order
// (pBdr, tabs, spacing, ind, jc).
func para(ps paraStyle, runs ...string) string {
	var p strings.Builder
	p.WriteString("<w:p><w:pPr>")
	if ps.bottomBorder {
		p.WriteString(`<w:pBdr><w:bottom w:val="single" w:sz="4" w:space="1" w:color="000000"/></w:pBdr>`)
	}
	if ps.tab > 0 {
		fmt.Fprintf(&p, `<w:tabs><w:tab w:val="left" w:pos="%d"/></w:tabs>`, twips(ps.tab))
	}
	fmt.Fprintf(&p, `<w:spacing w:before="%d" w:after="%d"`, twips(ps.before), twips(ps.after))
	if ps.line > 0 {
		fmt.Fprintf(&p, ` w:line="%d" w:lineRule="exact"`, twips(ps.line))
	}
	p.WriteString("/>")
	if ps.rightIndent > 0 {
		fmt.Fprintf(&p, `<w:ind w:right="%d"/>`, twips(ps.rightIndent))
	}
	if ps.right {
		p.WriteString(`<w:jc w:val="right"/>`)
	}
	p.WriteString("</w:pPr>" + strings.Join(runs, "") + "</w:p>")
	return p.String()
}

// table writes a borderless fixed-layout table with one row.
func table(widths []float64, cells ...string) string {
	var t strings.Builder
	total := 0.0
	for _, w := range widths {
		total += w
	}
	fmt.Fprintf(&t, `<w:tbl><w:tblPr><w:tblW w:w="%d" w:type="dxa"/><w:tblLayout w:type="fixed"/>`+
		`<w:tblCellMar><w:top w:w="0" w:type="dxa"/><w:left w:w="0" w:type="dxa"/>`+
		`<w:bottom w:w="0" w:type="dxa"/><w:right w:w="0" w:type="dxa"/></w:tblCellMar></w:tblPr><w:tblGrid>`, twips(total))
	for _, w := range widths {
		fmt.Fprintf(&t, `<w:gridCol w:w="%d"/>`, twips(w))
	}
	t.WriteString("</w:tblGrid><w:tr>")
	for i, c := range cells {
		if c == "" {
			c = para(paraStyle{line: 1})
		}
		fmt.Fprintf(&t, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/></w:tcPr>%s</w:tc>`, twips(widths[i]), c)
	}
	t.WriteString("</w:tr></w:tbl>")
	return t.String()
}

func (b *builder) header(s letter.Sender) {
	contact := joinNonEmpty(" · ", s.Phone, s.Email)
	b.doc.WriteString(para(paraStyle{line: headerNameH, right: true}, run(s.Name, runStyle{size: 13, bold: true})))
	height := headerNameH
	for _, line := range []string{s.Street, s.ZIP + " " + s.City, contact} {
		if line == "" {
			continue
		}
		b.doc.WriteString(para(paraStyle{line: headerLineH, right: true}, run(line, runStyle{size: 9, color: grey})))
		height += headerLineH
	}
	// 1 mm spacer paragraph whose spacing pushes the address field to 45 mm.
	b.doc.WriteString(para(paraStyle{line: 1, before: addressTop - pageTop - height - 1}))
}

func (b *builder) fields(l letter.Letter) {
	var addr strings.Builder
	zoneTop := notationZone - returnLineH - notationLineH*float64(len(l.Notation))
	for i, n := range l.Notation {
		addr.WriteString(para(paraStyle{line: notationLineH, before: zoneTop * boolf(i == 0)}, run(n, runStyle{size: 9})))
	}
	addr.WriteString(para(paraStyle{line: returnLineH, before: zoneTop * boolf(len(l.Notation) == 0)},
		run(l.ReturnLine(), runStyle{size: 7, color: grey})))
	for _, a := range l.Recipient.Address {
		addr.WriteString(para(paraStyle{line: lineHeight}, run(a, runStyle{size: 11})))
	}

	rows := append(append([]letter.Reference(nil), l.References...),
		letter.Reference{Label: "Datum", Value: letter.FormatDateLong(l.ParsedDate())})
	var info strings.Builder
	for i, r := range rows {
		info.WriteString(para(paraStyle{line: infoLineH, before: infoOffset * boolf(i == 0), tab: infoLabelTab},
			run(r.Label, runStyle{size: 8, color: grey}), run("\t"+r.Value, runStyle{size: 9.5})))
	}
	gap := infoX - marginLeft - addressWidth
	b.doc.WriteString(table([]float64{addressWidth, gap, contentWidth - addressWidth - gap}, addr.String(), "", info.String()))
}

func (b *builder) body(l letter.Letter) {
	text := func(s string, after float64, st runStyle) {
		b.doc.WriteString(para(paraStyle{line: lineHeight, after: after}, run(s, st)))
	}
	normal := runStyle{size: 11}
	b.doc.WriteString(para(paraStyle{line: lineHeight, before: 8, after: 9}, run(l.Subject, runStyle{size: 11, bold: true})))
	text(l.Salutation, lineHeight, normal)
	for _, p := range l.Body {
		text(p, lineHeight, normal)
	}
	text(l.Closing, 0, normal)
}

func (b *builder) signatures(names []string, pngs [][]byte) error {
	cells := make([]string, len(names))
	for i, name := range names {
		var sig []byte
		if i < len(pngs) {
			sig = pngs[i]
		}
		line, err := b.signatureLine(i+1, sig)
		if err != nil {
			return err
		}
		cells[i] = line + para(paraStyle{line: headerLineH, before: 1}, run(name, runStyle{size: 9}))
	}
	widths := []float64{signerColumn, contentWidth - signerColumn}
	for start := 0; start < len(cells); start += len(widths) {
		row := cells[start:min(start+len(widths), len(cells))]
		if len(row) == 1 {
			row = append(row, "")
		}
		if start > 0 {
			b.doc.WriteString(para(paraStyle{line: lineHeight}))
		}
		b.doc.WriteString(table(widths, row...))
	}
	return nil
}

// signatureLine draws the signature image (if any) on a ruled line.
func (b *builder) signatureLine(n int, sig []byte) (string, error) {
	ps := paraStyle{bottomBorder: true, rightIndent: signerColumn - signatureW}
	if sig == nil {
		ps.line, ps.before = lineHeight, signatureH-lineHeight
		return para(ps), nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(sig))
	if err != nil {
		return "", fmt.Errorf("Unterschrift %d ist kein PNG: %w", n, err)
	}
	if cfg.Width == 0 || cfg.Height == 0 {
		return "", fmt.Errorf("Unterschrift %d ist leer", n)
	}
	scale := min(signatureH/float64(cfg.Height), signatureW/float64(cfg.Width))
	w, h := float64(cfg.Width)*scale, float64(cfg.Height)*scale
	id := fmt.Sprintf("rIdSig%d", n)
	b.images = append(b.images, media{id: id, data: sig})
	ps.before = 2
	return para(ps, drawing(id, n, emu(w), emu(h))), nil
}

func drawing(relID string, n, cx, cy int) string {
	return fmt.Sprintf(`<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0">`+
		`<wp:extent cx="%[3]d" cy="%[4]d"/><wp:docPr id="%[2]d" name="Unterschrift %[2]d"/>`+
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">`+
		`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:nvPicPr><pic:cNvPr id="%[2]d" name="signature-%[2]d.png"/><pic:cNvPicPr/></pic:nvPicPr>`+
		`<pic:blipFill><a:blip r:embed="%[1]s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%[3]d" cy="%[4]d"/></a:xfrm>`+
		`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic>`+
		`</wp:inline></w:drawing></w:r>`, relID, n, cx, cy)
}

func (b *builder) enclosures(items []string) {
	if len(items) == 0 {
		return
	}
	b.doc.WriteString(para(paraStyle{line: lineHeight, before: lineHeight}, run("Anlagen", runStyle{size: 11, bold: true})))
	for _, e := range items {
		b.doc.WriteString(para(paraStyle{line: lineHeight}, run(e, runStyle{size: 11})))
	}
}

func boolf(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

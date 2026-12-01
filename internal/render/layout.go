package render

// DIN 5008 Form B geometry. All values in millimetres, measured from the
// top-left corner of an A4 sheet (210 × 297 mm).
const (
	pageWidth  = 210.0
	pageHeight = 297.0

	marginLeft   = 25.0
	marginRight  = 20.0
	contentRight = pageWidth - marginRight
	contentWidth = contentRight - marginLeft

	// Briefkopf (0–45 mm): sender block, right-aligned.
	headerNameBaseline = 20.0
	headerLineBaseline = 25.5

	// Anschriftfeld: 85 × 45 mm at 20 mm from the left, 45 mm from the top.
	// Text is inset 5 mm so it aligns with the body at 25 mm.
	addressFieldTop    = 45.0
	addressTextX       = 25.0
	addressTextWidth   = 80.0 // field ends at 105 mm (DL window)
	notationZoneHeight = 17.7 // Zusatz- und Vermerkzone
	addressZoneTop     = addressFieldTop + notationZoneHeight
	addressZoneHeight  = 27.3 // Anschriftzone, six lines
	addressFieldBottom = addressZoneTop + addressZoneHeight

	// Informationsblock: 50 mm from the top, 125 mm from the left.
	infoTop = 50.0
	infoX   = 125.0
	infoGap = 3.0

	// Betreff starts two blank lines below the Anschriftfeld.
	subjectTop = addressFieldBottom + 2*lineHeight

	// Falz- und Lochmarken for Form B.
	foldMarkTop    = 105.0
	foldMarkBottom = 210.0
	punchMark      = 148.5
	markX1         = 4.0
	markX2         = 9.0
	punchMarkX2    = 11.0

	bottomLimit      = 272.0 // last body baseline before a page break
	continuationTop  = 25.0  // first baseline on follow-up pages
	pageNumberBottom = 287.0

	// Typography.
	bodySize      = 11.0
	lineHeight    = 4.5 // baseline-to-baseline for 11 pt
	ascent        = 3.0 // cap height offset from line top to first baseline
	headerSize    = 9.0
	nameSize      = 13.0
	smallSize     = 7.0
	smallLine     = 3.2
	infoLabelSize = 8.0
	infoValueSize = 9.5
	infoLine      = 4.2

	// Signatures.
	signatureHeight = 18.0 // free space between closing and signature line
	signatureWidth  = 65.0
	signatureColumn = 85.0 // horizontal offset of the second signer
	signersPerRow   = 2

	// MaxSignaturePixels bounds decoded signature images (decompression bombs).
	MaxSignaturePixels = 4096 * 2048
)

const fontFamily = "sans"

// Colours as RGB.
var (
	colorText  = rgb{0, 0, 0}
	colorMuted = rgb{100, 100, 100}
	colorMarks = rgb{160, 160, 160}
)

type rgb struct{ r, g, b uint8 }

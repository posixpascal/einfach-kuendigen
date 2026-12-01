package render

import (
	"fmt"
	"strings"
)

func (d *doc) setFont(style string, size float64) error {
	if err := d.pdf.SetFont(fontFamily, style, size); err != nil {
		return fmt.Errorf("set font %q %.1fpt: %w", style, size, err)
	}
	return nil
}

// text draws s with its baseline at y.
func (d *doc) text(s string, x, y float64, style string, size float64, c rgb) error {
	if err := d.setFont(style, size); err != nil {
		return err
	}
	d.pdf.SetTextColor(c.r, c.g, c.b)
	d.pdf.SetXY(x, y)
	if err := d.pdf.Text(s); err != nil {
		return fmt.Errorf("draw text %q: %w", s, err)
	}
	return nil
}

// textRight draws s so that it ends at x.
func (d *doc) textRight(s string, x, y float64, style string, size float64, c rgb) error {
	w, err := d.measure(s, style, size)
	if err != nil {
		return err
	}
	return d.text(s, x-w, y, style, size, c)
}

func (d *doc) measure(s, style string, size float64) (float64, error) {
	if err := d.setFont(style, size); err != nil {
		return 0, err
	}
	w, err := d.pdf.MeasureTextWidth(s)
	if err != nil {
		return 0, fmt.Errorf("measure %q: %w", s, err)
	}
	return w, nil
}

// fit returns an error when s does not fit into width; used for zones that
// must not wrap (address field, return line, signature names).
func (d *doc) fit(what, s, style string, size, width float64) error {
	w, err := d.measure(s, style, size)
	if err != nil {
		return err
	}
	if w > width {
		return fmt.Errorf("%s %q is too long (%.0f mm, max %.0f mm)", what, s, w, width)
	}
	return nil
}

// wrap breaks text into lines no wider than width. Words wider than a full
// line (URLs, IBANs without spaces) are split by character.
func (d *doc) wrap(text, style string, size, width float64) ([]string, error) {
	var words []string
	for _, word := range strings.Fields(text) {
		parts, err := d.splitWord(word, style, size, width)
		if err != nil {
			return nil, err
		}
		words = append(words, parts...)
	}
	if len(words) == 0 {
		return []string{""}, nil
	}
	var lines []string
	current := words[0]
	for _, word := range words[1:] {
		candidate := current + " " + word
		w, err := d.measure(candidate, style, size)
		if err != nil {
			return nil, err
		}
		if w <= width {
			current = candidate
			continue
		}
		lines = append(lines, current)
		current = word
	}
	return append(lines, current), nil
}

// splitWord hard-splits a single word into chunks that each fit into width.
func (d *doc) splitWord(word, style string, size, width float64) ([]string, error) {
	w, err := d.measure(word, style, size)
	if err != nil || w <= width {
		return []string{word}, err
	}
	var parts []string
	var current []rune
	for _, r := range word {
		candidate := string(append(current, r))
		cw, err := d.measure(candidate, style, size)
		if err != nil {
			return nil, err
		}
		if cw > width && len(current) > 0 {
			parts = append(parts, string(current))
			current = []rune{r}
			continue
		}
		current = []rune(candidate)
	}
	return append(parts, string(current)), nil
}

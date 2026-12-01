// Package signui serves a one-shot local web page where the user draws a
// signature. The page posts a PNG back, which is trimmed and returned.
package signui

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"image"
	"image/draw"
	"image/png"
	"io"
	"net"
	"net/http"
	"time"
)

const (
	maxUploadBytes = 4 << 20
	trimPadding    = 12 // px kept around the drawn strokes
	alphaThreshold = 8  // pixels more transparent than this count as empty
	// maxPixels rejects decompression bombs before decoding; the canvas
	// produces roughly 1500 × 520 px at device pixel ratio 2.
	maxPixels = 4096 * 2048
)

//go:embed web/sign.html
var webFS embed.FS

var page = template.Must(template.ParseFS(webFS, "web/sign.html"))

// Request describes what the signing page shows.
type Request struct {
	Signer  string
	Subject string
}

// Capture starts a server on 127.0.0.1, hands the URL to open and blocks until
// a signature arrives, ctx is cancelled or the timeout passes.
func Capture(ctx context.Context, req Request, timeout time.Duration, open func(url string) error) ([]byte, error) {
	token, err := randomToken()
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}

	result := make(chan []byte, 1)
	srv := &http.Server{
		Handler:           requireHost(ln.Addr().String(), newHandler(token, req, result)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	url := fmt.Sprintf("http://%s/%s/", ln.Addr(), token)
	if err := open(url); err != nil {
		return nil, fmt.Errorf("open browser for %s: %w", url, err)
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	select {
	case sig := <-result:
		return sig, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("no signature received: %w", ctx.Err())
	}
}

// requireHost rejects requests whose Host header is not the listener address
// (defence against DNS rebinding in addition to the secret token).
func requireHost(host string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "invalid host", http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// newHandler routes only under the secret token so other local pages or
// processes cannot guess the endpoint.
func newHandler(token string, req Request, result chan<- []byte) http.Handler {
	mux := http.NewServeMux()
	base := "/" + token + "/"

	mux.HandleFunc("GET "+base+"{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; "+
			"style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if err := page.Execute(w, req); err != nil {
			http.Error(w, "template error", http.StatusInternalServerError)
		}
	})

	mux.HandleFunc("POST "+base+"signature", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "image/png" {
			http.Error(w, "expected image/png", http.StatusUnsupportedMediaType)
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUploadBytes))
		if err != nil {
			http.Error(w, "upload too large or unreadable", http.StatusRequestEntityTooLarge)
			return
		}
		trimmed, err := Trim(raw)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		select {
		case result <- trimmed:
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "signature already received", http.StatusConflict)
		}
	})
	return mux
}

// ErrEmptySignature is returned when the canvas contains no strokes.
var ErrEmptySignature = errors.New("signature is empty")

// Trim decodes a PNG, crops it to the drawn strokes plus padding and re-encodes it.
func Trim(raw []byte) ([]byte, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode png: %w", err)
	}
	if cfg.Width*cfg.Height > maxPixels {
		return nil, fmt.Errorf("image too large: %dx%d", cfg.Width, cfg.Height)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode png: %w", err)
	}
	box, ok := inkBounds(img)
	if !ok {
		return nil, ErrEmptySignature
	}
	box = box.Inset(-trimPadding).Intersect(img.Bounds())

	cropped := image.NewNRGBA(image.Rect(0, 0, box.Dx(), box.Dy()))
	draw.Draw(cropped, cropped.Bounds(), img, box.Min, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, cropped); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return buf.Bytes(), nil
}

func inkBounds(img image.Image) (image.Rectangle, bool) {
	b := img.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a>>8 <= alphaThreshold {
				continue
			}
			minX, minY = min(minX, x), min(minY, y)
			maxX, maxY = max(maxX, x), max(maxY, y)
		}
	}
	if maxX < minX {
		return image.Rectangle{}, false
	}
	return image.Rect(minX, minY, maxX+1, maxY+1), true
}

func randomToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

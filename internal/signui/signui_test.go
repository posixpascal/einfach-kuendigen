package signui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func strokePNG(t *testing.T, w, h int, stroke image.Rectangle) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := stroke.Min.Y; y < stroke.Max.Y; y++ {
		for x := stroke.Min.X; x < stroke.Max.X; x++ {
			img.Set(x, y, color.NRGBA{R: 27, G: 42, B: 107, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTrim(t *testing.T) {
	out, err := Trim(strokePNG(t, 400, 200, image.Rect(100, 80, 150, 90)))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 50+2*trimPadding || cfg.Height != 10+2*trimPadding {
		t.Errorf("trimmed size = %dx%d", cfg.Width, cfg.Height)
	}
}

func TestTrimClampsPaddingToImage(t *testing.T) {
	out, err := Trim(strokePNG(t, 40, 20, image.Rect(0, 0, 40, 20)))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := png.DecodeConfig(bytes.NewReader(out))
	if cfg.Width != 40 || cfg.Height != 20 {
		t.Errorf("size = %dx%d", cfg.Width, cfg.Height)
	}
}

func TestTrimErrors(t *testing.T) {
	if _, err := Trim(strokePNG(t, 50, 50, image.Rectangle{})); !errors.Is(err, ErrEmptySignature) {
		t.Errorf("want ErrEmptySignature, got %v", err)
	}
	if _, err := Trim([]byte("not a png")); err == nil {
		t.Error("want decode error")
	}
	// A huge but blank image compresses to a few KB; it must be rejected
	// from its header alone.
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 5000, 2000))); err != nil {
		t.Fatal(err)
	}
	if _, err := Trim(buf.Bytes()); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("want too large error, got %v", err)
	}
}

func TestHandler(t *testing.T) {
	result := make(chan []byte, 1)
	h := newHandler("tok", Request{Signer: "Max <Mustermann>", Subject: "Kündigung"}, result)
	sig := strokePNG(t, 100, 50, image.Rect(10, 10, 60, 30))

	tests := []struct {
		name, method, path, ctype string
		body                      []byte
		want                      int
	}{
		{"page", http.MethodGet, "/tok/", "", nil, http.StatusOK},
		{"wrong token", http.MethodGet, "/other/", "", nil, http.StatusNotFound},
		{"wrong type", http.MethodPost, "/tok/signature", "text/plain", sig, http.StatusUnsupportedMediaType},
		{"empty canvas", http.MethodPost, "/tok/signature", "image/png", strokePNG(t, 10, 10, image.Rectangle{}), http.StatusBadRequest},
		{"too large", http.MethodPost, "/tok/signature", "image/png", make([]byte, maxUploadBytes+1), http.StatusRequestEntityTooLarge},
		{"ok", http.MethodPost, "/tok/signature", "image/png", sig, http.StatusNoContent},
		{"duplicate", http.MethodPost, "/tok/signature", "image/png", sig, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, bytes.NewReader(tt.body))
			if tt.ctype != "" {
				req.Header.Set("Content-Type", tt.ctype)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.want, rec.Body.String())
			}
			if tt.name == "page" {
				body := rec.Body.String()
				if !strings.Contains(body, "Max &lt;Mustermann&gt;") {
					t.Error("signer name not escaped in page")
				}
				if rec.Header().Get("Content-Security-Policy") == "" {
					t.Error("missing CSP header")
				}
			}
		})
	}
	if len(result) != 1 {
		t.Fatalf("want exactly one signature delivered, got %d", len(result))
	}
}

func TestRequireHost(t *testing.T) {
	h := requireHost("127.0.0.1:1234", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	for host, want := range map[string]int{"127.0.0.1:1234": http.StatusOK, "evil.example:1234": http.StatusMisdirectedRequest} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("host %s: status %d, want %d", host, rec.Code, want)
		}
	}
}

func TestCaptureEndToEnd(t *testing.T) {
	sig := strokePNG(t, 100, 50, image.Rect(10, 10, 60, 30))
	open := func(url string) error {
		go func() {
			resp, err := http.Post(url+"signature", "image/png", bytes.NewReader(sig))
			if err == nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}
		}()
		return nil
	}
	got, err := Capture(context.Background(), Request{Signer: "Max"}, 5*time.Second, open)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(got)); err != nil {
		t.Fatalf("result is not a PNG: %v", err)
	}
}

func TestCaptureTimeout(t *testing.T) {
	_, err := Capture(context.Background(), Request{}, 50*time.Millisecond, func(string) error { return nil })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline exceeded, got %v", err)
	}
}

func TestCaptureOpenFailure(t *testing.T) {
	_, err := Capture(context.Background(), Request{}, time.Second, func(string) error { return errors.New("no browser") })
	if err == nil || !strings.Contains(err.Error(), "no browser") {
		t.Fatalf("want open error, got %v", err)
	}
}

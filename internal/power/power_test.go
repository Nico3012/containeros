package power

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nico3012/containeros/internal/mount"
)

func TestPowerAndSetupHandlers(t *testing.T) {
	gotPower := make(chan Action, 1)
	var gotChoice SetupChoice

	srv := NewServer(
		"containeros",
		"192.168.1.212",
		func() []mount.BlockDevice {
			return []mount.BlockDevice{{Path: "/dev/nvme0n1", Size: "512.0 GB", Model: "Samsung"}}
		},
		func(c SetupChoice) error {
			gotChoice = c
			return nil
		},
		func(a Action) {
			gotPower <- a
		},
	)
	h := srv.Handler()

	// 1. GET / in setup phase shows detected device, Cache-Control: no-store, no clickable chips, and localStorage
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", cc)
	}
	body := rec.Body.String()
	for _, want := range []string{"/dev/nvme0n1", "Speicher-Konfiguration", "localStorage", "Reboot", "Power Off"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in HTML", want)
		}
	}
	for _, forbidden := range []string{"pickDev(", "placeholder="} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("HTML should not contain %q", forbidden)
		}
	}

	// 2. POST /api/setup with format mode succeeds
	recSetup := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/setup", bytes.NewBufferString(`{"mode":"format","device":"/dev/nvme0n1"}`))
	h.ServeHTTP(recSetup, req)
	if recSetup.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for /api/setup, got %d: %s", recSetup.Code, recSetup.Body.String())
	}
	if gotChoice.Mode != ModeFormat || gotChoice.Device != "/dev/nvme0n1" {
		t.Fatalf("unexpected setup choice: %+v", gotChoice)
	}

	// 3. GET /api/reboot must be rejected (POST only)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/reboot", nil))
	if rec2.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET /api/reboot, got %d", rec2.Code)
	}

	// 4. POST /api/reboot triggers ActionReboot
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, httptest.NewRequest(http.MethodPost, "/api/reboot", nil))
	if rec3.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for POST /api/reboot, got %d", rec3.Code)
	}
	if act := <-gotPower; act != ActionReboot {
		t.Fatalf("expected ActionReboot, got %q", act)
	}
}

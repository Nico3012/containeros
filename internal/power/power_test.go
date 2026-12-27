package power

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPowerHandlers(t *testing.T) {
	gotCh := make(chan Action, 1)
	srv := NewServer("containeros", "192.168.1.212", func(a Action) {
		gotCh <- a
	})
	h := srv.Handler()

	// GET / returns HTML page with Reboot & Power Off buttons
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Reboot") || !strings.Contains(rec.Body.String(), "Power Off") {
		t.Fatalf("missing buttons in HTML:\n%s", rec.Body.String())
	}

	// GET /api/reboot must be rejected (POST only)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/reboot", nil))
	if rec2.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET /api/reboot, got %d", rec2.Code)
	}

	// POST /api/reboot triggers ActionReboot
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, httptest.NewRequest(http.MethodPost, "/api/reboot", nil))
	if rec3.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for POST /api/reboot, got %d", rec3.Code)
	}
	if act := <-gotCh; act != ActionReboot {
		t.Fatalf("expected ActionReboot, got %q", act)
	}
}

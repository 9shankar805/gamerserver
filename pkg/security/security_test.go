package security

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeviceBanAndAdminKey(t *testing.T) {
	t.Setenv("ADMIN_API_KEY", "secret-test-key")
	dir := t.TempDir()
	g := NewGuard(dir)

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	h := g.Middleware(okHandler)

	// 1. Admin endpoint without key -> 401
	req := httptest.NewRequest(http.MethodGet, "/api/admin/stats", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without admin key, got %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected nosniff security header")
	}

	// 2. Admin endpoint with valid key -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/admin/stats", nil)
	req.Header.Set("X-Admin-Key", "secret-test-key")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid admin key, got %d", rec.Code)
	}

	// 3. Ban device -> 403 on client API
	g.Ban("dev-123", "", "Cheating", "Admin")
	req = httptest.NewRequest(http.MethodGet, "/api/payment-config", nil)
	req.Header.Set("X-Device-Id", "dev-123")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for banned device, got %d", rec.Code)
	}

	// 4. Unban device -> 200 on client API
	if !g.Unban("", "dev-123", "") {
		t.Fatalf("expected Unban to return true")
	}
	req = httptest.NewRequest(http.MethodGet, "/api/payment-config", nil)
	req.Header.Set("X-Device-Id", "dev-123")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 after unban, got %d", rec.Code)
	}
}

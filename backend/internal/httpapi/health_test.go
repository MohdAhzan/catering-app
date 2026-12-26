package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthNeverNeedsTheDatabase(t *testing.T) {
	e, _ := setup(t)
	check := func(method, path string, code int) {
		t.Helper()
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		if w.Code != code {
			t.Errorf("%s %s: got %d, want %d", method, path, w.Code, code)
		}
		if b := w.Body.String(); strings.Contains(b, "sql") || strings.Contains(b, "postgres") || strings.Contains(b, "closed") {
			t.Errorf("%s leaks details: %s", path, b)
		}
	}
	for _, m := range []string{"GET", "HEAD"} {
		check(m, "/health", 200)
		check(m, "/ready", 200)
	}
	d, err := e.s.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	check("GET", "/health", 200)
	check("GET", "/ready", 503)
}

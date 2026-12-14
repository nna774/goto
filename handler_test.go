package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func serve(method, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	newHandler().ServeHTTP(w, httptest.NewRequest(method, target, nil))
	return w
}

func TestHSTSIsSetOnce(t *testing.T) {
	w := serve(http.MethodGet, "/")
	if got := w.Result().Header.Values("Strict-Transport-Security"); len(got) != 1 {
		t.Errorf("Strict-Transport-Security = %q, want exactly one", got)
	}
}

func TestHSTSIsSetOnServeMuxRedirect(t *testing.T) {
	w := serve(http.MethodGet, "/a/../b")
	if w.Code != http.StatusMovedPermanently {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusMovedPermanently)
	}
	if w.Header().Get("Strict-Transport-Security") == "" {
		t.Error("Strict-Transport-Security is missing")
	}
}

func TestRejectsUnsafeMethods(t *testing.T) {
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions} {
		w := serve(m, "/foo")
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: status = %d, want %d", m, w.Code, http.StatusMethodNotAllowed)
		}
		if got := w.Header().Get("Allow"); got != "GET, HEAD" {
			t.Errorf("%s: Allow = %q, want %q", m, got, "GET, HEAD")
		}
	}
}

func TestAllowsHead(t *testing.T) {
	if w := serve(http.MethodHead, "/"); w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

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

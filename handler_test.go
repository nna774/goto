package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guregu/dynamo"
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

func stubGetItem(t *testing.T, f func(ctx context.Context, key string) (*item, error)) {
	t.Helper()
	orig := getItem
	getItem = f
	t.Cleanup(func() { getItem = orig })
}

func TestGetItemReceivesRequestContext(t *testing.T) {
	type ctxKey struct{}
	var got any
	stubGetItem(t, func(ctx context.Context, key string) (*item, error) {
		got = ctx.Value(ctxKey{})
		return nil, dynamo.ErrNotFound
	})
	req := httptest.NewRequest(http.MethodGet, "/foo", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, "marker"))
	newHandler().ServeHTTP(httptest.NewRecorder(), req)
	if got != "marker" {
		t.Errorf("context value = %v, want %q", got, "marker")
	}
}

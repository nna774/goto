package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestTooLongKey(t *testing.T) {
	stubGetItem(t, func(ctx context.Context, key string) (*item, error) {
		t.Errorf("getItem called with a key of %d bytes", len(key))
		return nil, dynamo.ErrNotFound
	})
	w := serve(http.MethodGet, "/"+strings.Repeat("a", maxKeyLen))
	if w.Code != http.StatusRequestURITooLong {
		t.Errorf("status = %d, want %d", w.Code, http.StatusRequestURITooLong)
	}
}

func TestLongestKeyIsLookedUp(t *testing.T) {
	called := false
	stubGetItem(t, func(ctx context.Context, key string) (*item, error) {
		called = true
		return nil, dynamo.ErrNotFound
	})
	serve(http.MethodGet, "/"+strings.Repeat("a", maxKeyLen-1)+"+")
	if !called {
		t.Error("getItem was not called")
	}
}

func TestRedirect(t *testing.T) {
	tests := []struct {
		name         string
		item         item
		wantStatus   int
		wantLocation string
	}{
		{"default status", item{To: "https://example.com/x?y=1"}, http.StatusTemporaryRedirect, "https://example.com/x?y=1"},
		{"permanent", item{To: "http://example.com/", Status: http.StatusMovedPermanently}, http.StatusMovedPermanently, "http://example.com/"},
		{"308", item{To: "https://example.com/", Status: http.StatusPermanentRedirect}, http.StatusPermanentRedirect, "https://example.com/"},
		{"non-redirect status", item{To: "https://example.com/", Status: http.StatusOK}, http.StatusTemporaryRedirect, "https://example.com/"},
		{"300 is not a redirect", item{To: "https://example.com/", Status: http.StatusMultipleChoices}, http.StatusTemporaryRedirect, "https://example.com/"},
		{"304 is not a redirect", item{To: "https://example.com/", Status: http.StatusNotModified}, http.StatusTemporaryRedirect, "https://example.com/"},
		{"javascript scheme", item{To: "javascript:alert(1)"}, http.StatusInternalServerError, ""},
		{"relative", item{To: "/foo"}, http.StatusInternalServerError, ""},
		{"scheme-relative", item{To: "//example.com/"}, http.StatusInternalServerError, ""},
		{"no host", item{To: "https:///foo"}, http.StatusInternalServerError, ""},
		{"CRLF", item{To: "https://example.com/\r\nSet-Cookie: a=b"}, http.StatusInternalServerError, ""},
		{"tab", item{To: "https://example.com/\tx"}, http.StatusInternalServerError, ""},
		{"empty", item{}, http.StatusInternalServerError, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stubGetItem(t, func(ctx context.Context, key string) (*item, error) {
				i := tt.item
				return &i, nil
			})
			w := serve(http.MethodGet, "/foo")
			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			if got := w.Header().Get("Location"); got != tt.wantLocation {
				t.Errorf("Location = %q, want %q", got, tt.wantLocation)
			}
		})
	}
}

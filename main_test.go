package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guregu/dynamo"
)

func TestReturnIndexErrorNotFound(t *testing.T) {
	w := httptest.NewRecorder()
	returnIndexError(w, dynamo.ErrNotFound, "/foo/bar")

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
	body := w.Body.String()
	if !strings.Contains(body, "<a href='/foo'>/foo</a>") {
		t.Errorf("body does not contain link to parent: %q", body)
	}
}

func TestReturnIndexErrorEscapesKey(t *testing.T) {
	w := httptest.NewRecorder()
	returnIndexError(w, dynamo.ErrNotFound, "/x' onmouseover='alert(1)<script>alert(1)</script>/y")

	body := w.Body.String()
	for _, raw := range []string{"<script>", "' onmouseover='"} {
		if strings.Contains(body, raw) {
			t.Errorf("body contains unescaped %q: %q", raw, body)
		}
	}
	if !strings.Contains(body, "&lt;script&gt;") || !strings.Contains(body, "&#39; onmouseover=&#39;") {
		t.Errorf("body does not contain escaped key: %q", body)
	}
}

func TestReturnIndexErrorHidesErrorMessage(t *testing.T) {
	w := httptest.NewRecorder()
	returnIndexError(w, errors.New("secret internal detail"), "/foo")

	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
	if strings.Contains(w.Body.String(), "secret internal detail") {
		t.Errorf("body leaks error message: %q", w.Body.String())
	}
}

func TestReturnIndexErrorTopLevelKeyHasNoLink(t *testing.T) {
	w := httptest.NewRecorder()
	returnIndexError(w, dynamo.ErrNotFound, "/foo")

	if strings.Contains(w.Body.String(), "<a ") {
		t.Errorf("body contains link for top-level key: %q", w.Body.String())
	}
}

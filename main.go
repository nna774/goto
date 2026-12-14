package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/akrylysov/algnhsa"
	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/guregu/dynamo"
)

// HSTSMaxAge is max-age of HSTS
const HSTSMaxAge = 6 * 30 * 24 * 3600

var Endpoint = os.Getenv("DYNAMODB_ENDPOINT")
var TableName = os.Getenv("DYNAMODB_TABLE_NAME")

// getTimeout stays well under the 30s Lambda timeout so a slow read still gets an error page.
const getTimeout = 5 * time.Second

// maxKeyLen is the DynamoDB partition key size limit.
const maxKeyLen = 2048

// getItem is replaced in tests.
var getItem = get

type item struct {
	ID     string `json:"id" dynamo:"id"`
	Status int    `json:"status,omitempty" dynamo:"status"`
	To     string `json:"to" dynamo:"to"`
}

func (item item) toJSON() []byte {
	b, _ := json.Marshal(item) // never fails, so ignore error
	return b
}

func table() (*dynamo.Table, error) {
	cfg := aws.NewConfig()
	if Endpoint != "" {
		cfg = cfg.WithEndpoint(Endpoint)
	}
	s, err := session.NewSession()
	if err != nil {
		return nil, err
	}
	db := dynamo.New(s, cfg)
	t := db.Table(TableName)
	return &t, nil
}

func get(ctx context.Context, key string) (*item, error) {
	t, err := table()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, getTimeout)
	defer cancel()
	var item item
	err = t.Get("id", key).OneWithContext(ctx, &item)
	return &item, err
}

func withHSTS(h http.Handler) http.Handler {
	v := fmt.Sprintf("max-age=%d", HSTSMaxAge)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Strict-Transport-Security", v)
		h.ServeHTTP(w, r)
	})
}

func validRedirectStatus(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

func validLocation(location string) bool {
	if strings.IndexFunc(location, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return false
	}
	u, err := url.Parse(location)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func redirect(w http.ResponseWriter, key string, item *item) {
	if !validLocation(item.To) {
		log.Printf("invalid destination for %q: %q", key, item.To)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	status := item.Status
	if !validRedirectStatus(status) {
		status = http.StatusTemporaryRedirect
	}
	w.Header().Set("Location", item.To)
	w.WriteHeader(status)
}

// isSchemeRelative reports whether browsers resolve path as a link to another host. They treat a backslash like a slash.
func isSchemeRelative(path string) bool {
	return len(path) >= 2 && (path[1] == '/' || path[1] == '\\')
}

func returnIndexError(w http.ResponseWriter, err error, key string) {
	log.Printf("get %q: %v", key, err)
	w.Header().Add("Content-Type", "text/html; charset=utf-8")
	if err == dynamo.ErrNotFound {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("<!doctype html><title>no such key</title>\n"))
	} else {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("<!doctype html><title>something went wrong</title>\n"))
	}
	if i := strings.LastIndex(key, "/"); i > 0 && !isSchemeRelative(key[:i]) { // keyはURIのpathなので、必ず/から始まるが、それを除いて/を含んでいるもの。
		prefixKey := html.EscapeString(key[:i])
		w.Write([]byte(fmt.Sprintf("maybe here?: <a href='%s'>%s</a>", prefixKey, prefixKey))) // そこへのリンクを出しておく。
	}
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		w.Write([]byte("helo"))
		return
	}
	key := r.URL.Path
	expand := false
	if strings.HasSuffix(key, "+") {
		expand = true
		key = key[:len(key)-1]
	}
	if len(key) > maxKeyLen {
		http.Error(w, http.StatusText(http.StatusRequestURITooLong), http.StatusRequestURITooLong)
		return
	}
	item, err := getItem(r.Context(), key)
	if err != nil {
		returnIndexError(w, err, key)
		return
	}
	if expand {
		w.Header().Add("Content-Type", "application/json")
		w.Write(item.toJSON())
		return
	}
	redirect(w, key, item)
}

// The default 307 makes clients resend a POST body to the destination, so only safe methods are served.
func allowGetHead(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", indexHandler)
	return withHSTS(allowGetHead(mux))
}

func main() {
	algnhsa.ListenAndServe(newHandler(), &algnhsa.Options{RequestType: algnhsa.RequestTypeAPIGateway})
}

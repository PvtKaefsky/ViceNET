package main

import (
	"errors"
	"net/http"
	"net/url"
)

// callbackIsLocal reports whether addr is an http address whose host is exactly 127.0.0.1 or localhost.
func callbackIsLocal(addr string) bool {
	u, err := url.Parse(addr)
	return err == nil && u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost")
}

// callbackRedirect is a CheckRedirect that keeps a request to an address on this PC on this PC. A request the user
// pointed at another host is redirected as usual, up to ten times.
func callbackRedirect(r *http.Request, via []*http.Request) error {
	if len(via) >= 10 || callbackIsLocal(via[0].URL.String()) && !callbackIsLocal(r.URL.String()) {
		return errors.New("callback redirect refused")
	}
	return nil
}

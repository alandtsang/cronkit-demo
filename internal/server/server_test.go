package server

import (
	"github.com/alandtsang/cronkit/management"
	"net/http/httptest"
	"testing"
)

func TestAuth(t *testing.T) {
	a := Authenticate(Credentials{"admin": "secret"})
	r := httptest.NewRequest("GET", "/", nil)
	if _, e := a(r); e == nil {
		t.Fatal("anonymous")
	}
	r.SetBasicAuth("admin", "wrong")
	if _, e := a(r); e == nil {
		t.Fatal("wrong password")
	}
	r.SetBasicAuth("admin", "secret")
	p, e := a(r)
	if e != nil || p.Role != management.Admin {
		t.Fatal(p, e)
	}
}
func TestOrigin(t *testing.T) {
	v := VerifyOrigin("http://localhost:8080")
	r := httptest.NewRequest("POST", "/", nil)
	p := management.Principal{}
	if v(r, p) {
		t.Fatal("missing origin")
	}
	r.Header.Set("Origin", "http://evil.test")
	if v(r, p) {
		t.Fatal("foreign origin")
	}
	r.Header.Set("Origin", "http://localhost:8080")
	if !v(r, p) {
		t.Fatal("trusted origin")
	}
}

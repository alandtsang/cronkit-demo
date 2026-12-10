package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"github.com/alandtsang/cronkit"
	"github.com/alandtsang/cronkit/management"
	auditmysql "github.com/alandtsang/cronkit/management/mysql"
	"net/http"
)

type Credentials map[string]string

func Authenticate(c Credentials) management.Authenticate {
	return func(r *http.Request) (management.Principal, error) {
		user, password, ok := r.BasicAuth()
		expected, exists := c[user]
		a, b := sha256.Sum256([]byte(password)), sha256.Sum256([]byte(expected))
		if !ok || !exists || expected == "" || subtle.ConstantTimeCompare(a[:], b[:]) != 1 {
			return management.Principal{}, errors.New("unauthorized")
		}
		return management.Principal{ID: user, Role: management.Role(user)}, nil
	}
}
func VerifyOrigin(origin string) func(*http.Request, management.Principal) bool {
	return func(r *http.Request, _ management.Principal) bool {
		v := r.Header.Values("Origin")
		return origin != "" && len(v) == 1 && v[0] == origin
	}
}
func New(m *cronkit.DurableManager, db *sql.DB, ns, origin string, c Credentials) (http.Handler, error) {
	auth := Authenticate(c)
	audit, err := auditmysql.NewAudit(db, ns)
	if err != nil {
		return nil, err
	}
	backend, err := management.DurableBackend(m)
	if err != nil {
		return nil, err
	}
	h, err := management.NewWebHandler(backend, management.Options{Authenticate: auth, VerifyMutation: VerifyOrigin(origin), Audit: audit, AuditReader: audit})
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })
	mux.Handle("/cron/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := auth(r); err != nil {
			w.Header().Set("WWW-Authenticate", `Basic realm="CronKit Demo"`)
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "unauthorized", 401)
			return
		}
		http.StripPrefix("/cron", h).ServeHTTP(w, r)
	}))
	return mux, nil
}

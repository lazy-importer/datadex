// Package handlers implements the HTTP routes.
package handlers

import (
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"datadex/internal/i18n"
	"datadex/internal/models"
)

// Server carries everything handlers need.
type Server struct {
	Templates    *template.Template
	FallbackPath string
	SVC          Service
}

// Service is the handler-facing slice of internal/services.Services.
// Kept as an interface so tests can plug an in-memory catalog.
type Service interface {
	Snapshot(ctx interface{ Done() <-chan struct{} }, fallbackPath string) ([]models.Game, error)
}

// ---------- middleware (B7 / M7) ----------

// securityHeaders sets baseline hardening headers on every response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src https: data:; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; script-src 'self'")
		next.ServeHTTP(w, r)
	})
}

// statusWriter captures the response code for the access log.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (sw *statusWriter) WriteHeader(code int) {
	sw.status = code
	sw.ResponseWriter.WriteHeader(code)
}

// requestLogger logs method, path, status, and duration (Bonus B7/M7).
// A panic in a handler is logged with its stack and answered with a
// plain 500 instead of dropping the connection.
func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if rec := recover(); rec != nil {
				sw.status = http.StatusInternalServerError
				log.Printf("panic in %s %s: %v\n%s", r.Method, r.URL.RequestURI(), rec, debug.Stack())
				http.Error(sw, "Internal Server Error", http.StatusInternalServerError)
			}
			log.Printf("%s %s -> %d (%v)", r.Method, r.URL.RequestURI(), sw.status, time.Since(start))
		}()
		next.ServeHTTP(sw, r)
	})
}

// Middleware chains security headers, then logging.
func (s *Server) Middleware(next http.Handler) http.Handler {
	return requestLogger(securityHeaders(next))
}

// ---------- shared render helpers ----------

type baseData struct {
	Lang  i18n.Dict
	LangQ string // "fr" or "en"  carried in every internal link
	Title string
	Path  string
	Data  any
}

// T translates a key: used in templates as {{.T "key"}}. Data methods are
// callable from html/template, maps are not.
func (b baseData) T(key string) string { return b.Lang[key] }

// lang resolves ?lang= (B8) with English default.
func lang(r *http.Request) i18n.Dict {
	return i18n.Pick(r.URL.Query().Get("lang"))
}

// langQ returns the query fragment appended to internal links.
func langQ(r *http.Request) string {
	if strings.HasPrefix(strings.ToLower(r.URL.Query().Get("lang")), "fr") {
		return "lang=fr"
	}
	return "lang=en"
}

func (s *Server) render(w http.ResponseWriter, status int, page string, data baseData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := s.Templates.ExecuteTemplate(w, page, data); err != nil {
		log.Printf("template %s: %v", page, err)
	}
}

// errPage renders a friendly error with the right status.
func (s *Server) errPage(w http.ResponseWriter, r *http.Request, status int) {
	d := i18n.Pick(r.URL.Query().Get("lang"))
	titles := map[int]string{
		http.StatusBadRequest:     d["bad_request"],
		http.StatusNotFound:       d["not_found"],
		http.StatusBadGateway:     d["api_error"],
		http.StatusGatewayTimeout: d["api_timeout"],
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	msg := titles[status]
	if msg == "" {
		msg = http.StatusText(status)
	}
	_ = s.Templates.ExecuteTemplate(w, "err", baseData{
		Lang: d, LangQ: langQ(r), Title: http.StatusText(status), Path: "/", Data: msg,
	})
}

// LoadTemplates parses all templates once at startup.
func LoadTemplates(dir string) (*template.Template, error) {
	return template.ParseGlob(filepath.Join(dir, "**", "*.tmpl"))
}

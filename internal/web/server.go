package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"

	"muralwitness/internal/application"
)

//go:embed static/*
var assets embed.FS

type Server struct {
	app    *application.Service
	mux    *http.ServeMux
	static http.Handler
}

func New(app *application.Service) *Server {
	sub, _ := fs.Sub(assets, "static")
	s := &Server{app: app, mux: http.NewServeMux(), static: http.FileServer(http.FS(sub))}
	s.routes()
	return s
}
func (s *Server) routes() {
	s.mux.HandleFunc("GET /", s.HandleIndex)
	s.mux.HandleFunc("GET /app.css", s.HandleStatic)
	s.mux.HandleFunc("GET /app.js", s.HandleStatic)
	s.mux.HandleFunc("GET /api/cases", s.HandleListCases)
	s.mux.HandleFunc("POST /api/cases", s.HandleCreateCase)
	s.mux.HandleFunc("GET /api/cases/{caseID}", s.HandleGetCase)
	s.mux.HandleFunc("GET /api/cases/{caseID}/integrity", s.HandleCaseIntegrity)
	s.mux.HandleFunc("GET /api/cases/{caseID}/review", s.HandleReviewDossier)
	s.mux.HandleFunc("POST /api/cases/{caseID}/{action}", s.HandleCaseAction)
	s.mux.HandleFunc("GET /api/cases/{caseID}/archive", s.HandleDownloadArchive)
}
func (s *Server) Handler() http.Handler { return security(s.mux) }
func (s *Server) HandleIndex(w http.ResponseWriter, r *http.Request) {
	body, err := assets.ReadFile("static/index.html")
	if err != nil {
		http.Error(w, "工作台资源不可用", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
func (s *Server) HandleStatic(w http.ResponseWriter, r *http.Request) { s.static.ServeHTTP(w, r) }
func security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodPost {
			origin := r.Header.Get("Origin")
			if origin != "" && !sameOrigin(origin, r.Host) {
				writeProblem(w, http.StatusForbidden, "cross_origin", "拒绝跨源写操作", nil)
				return
			}
			if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				writeProblem(w, http.StatusUnsupportedMediaType, "content_type", "写请求必须使用 application/json", nil)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
func sameOrigin(origin, host string) bool {
	return origin == "http://"+host || origin == "https://"+host
}

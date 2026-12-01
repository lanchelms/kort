package app

import (
	"crypto/sha256"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

var _ = mime.AddExtensionType(".force", "force-init-mime")

type Router struct {
	mux *chi.Mux
	svc *Service
}

func (r Router) Mux() *chi.Mux {
	return r.mux
}

func NewRouter(svc *Service) *Router {
	r := chi.NewRouter()

	// Compress all routes
	r.Use(
		middleware.Compress(5),
	)

	// Authenticated / logged routes
	r.Group(func(r chi.Router) {
		r.Use(
			middleware.Logger,
			svc.auth,
		)

		r.Route("/poly", func(r chi.Router) {
			r.Get("/{polyId}", svc.getPoly)
			r.Post("/", svc.newPoly)
			r.Delete("/{polyId}", svc.deletePoly)
		})

		r.Route("/user", func(r chi.Router) {
			r.Get("/{userId}", svc.getUser)
		})

		r.Route("/users", func(r chi.Router) {
			r.Get("/", svc.getUsers)
		})

		r.Route("/point", func(r chi.Router) {
			r.Put("/{polyId}/{offset}", svc.updatePoint)
			r.Delete("/{polyId}/{offset}", svc.deletePoint)
		})

		r.Route("/points", func(r chi.Router) {
			r.Put("/{polyId}", svc.addPoints)
			r.Patch("/{polyId}/biome", svc.updatePointsBiome)
		})

		r.Route("/ping", func(r chi.Router) {
			r.Put("/", svc.pingPoint)
		})
	})

	// Unauthenticated routes
	r.Group(func(r chi.Router) {
		r.Use(
			middleware.Logger,
		)

		r.Route("/polys", func(r chi.Router) {
			r.Get("/", svc.getPolys)
		})
	})

	// Event stream. Auth not yet supported
	r.Mount("/events", svc.events)

	// File server
	r.With(middleware.SetHeader("Cache-Control", "no-cache")).Mount("/", staticHandler(http.Dir("static")))

	return &Router{mux: r, svc: svc}
}

func staticHandler(root http.FileSystem) http.Handler {
	fallback := http.FileServer(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/index.html") {
			fallback.ServeHTTP(w, r)
			return
		}
		name := r.URL.Path
		if strings.HasSuffix(name, "/") {
			name += "index.html"
		}
		f, err := root.Open(name)
		if err != nil {
			fallback.ServeHTTP(w, r)
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil || fi.IsDir() {
			fallback.ServeHTTP(w, r)
			return
		}
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("ETag", fmt.Sprintf(`W/"%x"`, h.Sum(nil)[:16]))
		http.ServeContent(w, r, fi.Name(), time.Time{}, f)
	})
}

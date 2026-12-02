package app

import (
	"mime"
	"net/http"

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

	// Keep OAuth callback URLs out of the request logger.
	r.Group(func(r chi.Router) {
		r.Use(middleware.SetHeader("Cache-Control", "no-store"))

		r.Get("/auth/session", svc.sessionStatus)
		if svc.discord != nil {
			r.Get("/auth/discord/login", svc.discord.login)
			r.Get(callbackPath, svc.discordCallback)
			r.Post("/auth/logout", svc.discord.logout)
		}
	})

	// Authenticated / logged routes
	r.Group(func(r chi.Router) {
		r.Use(
			middleware.Logger,
			middleware.SetHeader("Cache-Control", "no-store"),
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
	r.Mount("/", http.FileServer(http.Dir("static")))

	return &Router{mux: r, svc: svc}
}

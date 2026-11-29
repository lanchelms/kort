package app

import "github.com/go-chi/chi/v5"

func newAdminRouter(svc *adminService) *chi.Mux {
	router := chi.NewRouter()
	router.Post("/add-user", svc.addUser)
	router.Post("/edit-permissions", svc.editPermissions)
	return router
}

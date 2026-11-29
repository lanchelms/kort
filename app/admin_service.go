package app

import (
	"encoding/json"
	"errors"
	"net/http"
)

type adminService struct {
	store *Store
}

type addUserRequest struct {
	Name  string `json:"name"`
	Token string `json:"token"`
}

type editPermissionsRequest struct {
	ID     string        `json:"id"`
	Rights []AccessRight `json:"rights"`
}

func (s *adminService) addUser(w http.ResponseWriter, r *http.Request) {
	var req addUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" || req.Token == "" {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	u, err := createUser(s.store, req.Name, req.Token)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(u)
}

func (s *adminService) editPermissions(w http.ResponseWriter, r *http.Request) {
	var req editPermissionsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	for _, right := range req.Rights {
		switch right {
		case Create, Read, Update, Delete:
		default:
			http.Error(w, "invalid access right", http.StatusBadRequest)
			return
		}
	}
	if err := setUserRights(s.store, req.ID, req.Rights); err != nil {
		if errors.Is(err, ErrNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

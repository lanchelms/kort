package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"
)

type AdminServer struct {
	srv *http.Server
	ln  net.Listener
}

func adminSocketPath(dbPath string) string {
	return dbPath + ".sock"
}

type addUserRequest struct {
	Name  string `json:"name"`
	Token string `json:"token"`
}

type editPermissionsRequest struct {
	ID     string        `json:"id"`
	Rights []AccessRight `json:"rights"`
}

func isValidRight(r AccessRight) bool {
	switch r {
	case Create, Read, Update, Delete:
		return true
	default:
		return false
	}
}

func StartAdminServer(dbPath string, store *Store) (*AdminServer, error) {
	sockPath := adminSocketPath(dbPath)
	if fi, err := os.Lstat(sockPath); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("admin socket path %q exists and is not a socket", sockPath)
		}
		if err := os.Remove(sockPath); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(sockPath, 0o600); err != nil {
		ln.Close()
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/add-user", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req addUserRequest
		if err := json.NewDecoder(r.Body).
			Decode(&req); err != nil || req.Name == "" ||
			req.Token == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		u, err := createUser(store, req.Name, req.Token)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(u)
	})

	mux.HandleFunc("/edit-permissions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req editPermissionsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		for _, right := range req.Rights {
			if !isValidRight(right) {
				http.Error(w, "invalid access right", http.StatusBadRequest)
				return
			}
		}
		if err := setUserRights(store, req.ID, req.Rights); err != nil {
			if errors.Is(err, ErrNotFound) {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	srv := &http.Server{Handler: mux}
	go func() {
		if err := srv.Serve(
			ln,
		); err != nil && !errors.Is(err, http.ErrServerClosed) &&
			!errors.Is(err, net.ErrClosed) {
			log.Printf("admin socket error: %v", err)
		}
	}()

	return &AdminServer{srv: srv, ln: ln}, nil
}

func (a *AdminServer) Close() error {
	err := a.srv.Close()
	_ = a.ln.Close()
	return err
}

func isSocketUnavailable(err error) bool {
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	if runtime.GOOS == "windows" {
		// Winsock returns WSAECONNREFUSED (10061), which does not match syscall.ECONNREFUSED on Windows.
		const wsaeconnrefused = syscall.Errno(10061)
		return errors.Is(err, wsaeconnrefused)
	}
	return false
}

func callAdminSocket(dbPath, endpoint string, reqBody, respBody any) (bool, error) {
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return true, err
	}

	sockPath := adminSocketPath(dbPath)
	var dialErr error
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", sockPath)
			dialErr = err
			return conn, err
		},
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{Transport: transport, Timeout: 10 * time.Second}
	resp, err := client.Post("http://unix"+endpoint, "application/json", bytes.NewReader(payload))
	if err != nil {
		if dialErr != nil && isSocketUnavailable(dialErr) {
			return false, nil
		}
		return true, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		text := strings.TrimSpace(string(msg))
		if text == "" {
			text = resp.Status
		}
		return true, errors.New(text)
	}

	if respBody != nil {
		if err := json.NewDecoder(resp.Body).Decode(respBody); err != nil {
			return true, err
		}
	}

	return true, nil
}

func addUser(dbPath, name, token string) (*User, error) {
	var u User
	handled, err := callAdminSocket(
		dbPath,
		"/add-user",
		addUserRequest{Name: name, Token: token},
		&u,
	)
	if handled {
		if err != nil {
			return nil, err
		}
		return &u, nil
	}

	store := NewStore(dbPath, "users", "polys")
	defer store.Cleanup()

	return createUser(store, name, token)
}

func editPermissions(dbPath, id string, rights []AccessRight) error {
	handled, err := callAdminSocket(
		dbPath,
		"/edit-permissions",
		editPermissionsRequest{ID: id, Rights: rights},
		nil,
	)
	if handled {
		return err
	}

	store := NewStore(dbPath, "users", "polys")
	defer store.Cleanup()

	return setUserRights(store, id, rights)
}

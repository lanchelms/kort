package app

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
)

type AdminServer struct {
	srv *http.Server
	ln  net.Listener
}

func adminSocketPath(dbPath string) string {
	return dbPath + ".sock"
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

	svc := &adminService{store: store}
	srv := &http.Server{Handler: newAdminRouter(svc)}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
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

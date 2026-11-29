package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"
)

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

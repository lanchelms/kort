package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestLogin(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "test.db"), "users", "polys")
	defer store.Cleanup()

	user := &User{Name: "äijä"}
	if err := user.SetToken("salasana-ö"); err != nil {
		t.Fatalf("SetToken: %v", err)
	}
	user, err := store.Users().New(user)
	if err != nil {
		t.Fatalf("Users().New: %v", err)
	}

	mux := NewRouter(NewService(store)).Mux()

	doLogin := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	t.Run("valid credentials return working bearer token", func(t *testing.T) {
		rec := doLogin(`{"username":"äijä","password":"salasana-ö"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}

		var resp LoginResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if resp.Token == "" {
			t.Fatal("expected non-empty token")
		}

		req := httptest.NewRequest(http.MethodGet, "/users", nil)
		req.Header.Set("Authorization", "Bearer "+resp.Token)
		authRec := httptest.NewRecorder()
		mux.ServeHTTP(authRec, req)
		if authRec.Code != http.StatusOK {
			t.Fatalf("expected /users 200 with returned token, got %d: %s", authRec.Code, authRec.Body.String())
		}

		decoded, err := DecodeBearer("Bearer " + resp.Token)
		if err != nil {
			t.Fatalf("DecodeBearer: %v", err)
		}
		if decoded.UserID != user.UserID {
			t.Fatalf("expected user ID %q, got %q", user.UserID, decoded.UserID)
		}
	})

	for _, tc := range []struct {
		name string
		body string
		code int
	}{
		{"wrong password", `{"username":"äijä","password":"wrong"}`, http.StatusUnauthorized},
		{"unknown user", `{"username":"nobody","password":"salasana-ö"}`, http.StatusUnauthorized},
		{"empty credentials", `{"username":"","password":""}`, http.StatusUnauthorized},
		{"invalid json", `{`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := doLogin(tc.body)
			if rec.Code != tc.code {
				t.Fatalf("expected %d, got %d: %s", tc.code, rec.Code, rec.Body.String())
			}
		})
	}
}

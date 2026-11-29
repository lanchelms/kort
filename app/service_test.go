package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestUpdatePoint(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "test.db"), "users", "polys")
	defer store.Cleanup()

	newUser := func(name, pass string, rights ...AccessRight) (*User, string) {
		u := &User{Name: name, Rights: rights}
		if err := u.SetToken(pass); err != nil {
			t.Fatalf("SetToken: %v", err)
		}
		u, err := store.Users().New(u)
		if err != nil {
			t.Fatalf("Users().New: %v", err)
		}
		return u, NewBearer(u.UserID, pass)
	}

	owner, ownerAuth := newUser("owner", "secret")
	other, otherAuth := newUser("other", "secret")
	_ = other
	_, editorAuth := newUser("editor", "secret", Update)

	poly, err := store.Polys().New(NewPoly(NewPolyData{
		Kind: Outline,
		Points: Points{
			NewPoint(10, 20, "old", "meadows"),
			NewPoint(30, 40, "second", "ocean"),
		},
	}, owner.UserID))
	if err != nil {
		t.Fatalf("Polys().New: %v", err)
	}

	mux := NewRouter(NewService(store)).Mux()

	doPut := func(path, auth, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, path, bytes.NewBufferString(body))
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	t.Run("owner updates label, coordinates, and biome", func(t *testing.T) {
		rec := doPut("/point/"+poly.PolyID+"/0", ownerAuth, `{"x":"-150","y":"250","label":"base","biome":"forest"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}

		var got Point
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		want := Point{X: -150, Y: 250, Label: "base", Biome: BlackForest}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}

		stored, err := store.Polys().Get(poly.PolyID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if stored.Points[0] != want {
			t.Fatalf("stored point 0 = %+v, want %+v", stored.Points[0], want)
		}
		if stored.Points[1].Label != "second" {
			t.Fatalf("point 1 unexpectedly changed: %+v", stored.Points[1])
		}
	})

	t.Run("owner clears label and biome", func(t *testing.T) {
		rec := doPut("/point/"+poly.PolyID+"/0", ownerAuth, `{"x":"-150","y":"250","label":"","biome":""}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		stored, err := store.Polys().Get(poly.PolyID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if stored.Points[0].Label != "" || stored.Points[0].Biome != "" {
			t.Fatalf("expected cleared label and biome, got %+v", stored.Points[0])
		}
	})

	t.Run("user with Update right can edit another user's point", func(t *testing.T) {
		rec := doPut("/point/"+poly.PolyID+"/1", editorAuth, `{"x":"35","y":"45","label":"dock","biome":"swamp"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	for _, tc := range []struct {
		name string
		path string
		auth string
		body string
		code int
	}{
		{"unauthenticated", "/point/" + poly.PolyID + "/0", "", `{"x":"1","y":"2"}`, http.StatusUnauthorized},
		{"other user without update right", "/point/" + poly.PolyID + "/0", otherAuth, `{"x":"1","y":"2"}`, http.StatusForbidden},
		{"negative offset", "/point/" + poly.PolyID + "/-1", ownerAuth, `{"x":"1","y":"2"}`, http.StatusNotFound},
		{"out of bounds offset", "/point/" + poly.PolyID + "/99", ownerAuth, `{"x":"1","y":"2"}`, http.StatusNotFound},
		{"missing poly", "/point/999/0", ownerAuth, `{"x":"1","y":"2"}`, http.StatusNotFound},
		{"non-numeric offset", "/point/" + poly.PolyID + "/abc", ownerAuth, `{"x":"1","y":"2"}`, http.StatusBadRequest},
		{"invalid biome", "/point/" + poly.PolyID + "/0", ownerAuth, `{"x":"1","y":"2","biome":"lava"}`, http.StatusBadRequest},
		{"invalid json", "/point/" + poly.PolyID + "/0", ownerAuth, `{`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := doPut(tc.path, tc.auth, tc.body)
			if rec.Code != tc.code {
				t.Fatalf("expected %d, got %d: %s", tc.code, rec.Code, rec.Body.String())
			}
		})
	}
}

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

	t.Run("concurrent edits to different points persist", func(t *testing.T) {
		start := make(chan struct{})
		results := make(chan *httptest.ResponseRecorder, 2)
		go func() {
			<-start
			results <- doPut("/point/"+poly.PolyID+"/0", ownerAuth, `{"x":"10","y":"20","label":"first edit"}`)
		}()
		go func() {
			<-start
			results <- doPut("/point/"+poly.PolyID+"/1", ownerAuth, `{"x":"30","y":"40","label":"second edit"}`)
		}()
		close(start)

		for range 2 {
			rec := <-results
			if rec.Code != http.StatusOK {
				t.Errorf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
		}

		stored, err := store.Polys().Get(poly.PolyID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if stored.Points[0].Label != "first edit" || stored.Points[1].Label != "second edit" {
			t.Fatalf("expected both edits to persist, got %+v", stored.Points)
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

func TestUpdatePointsBiome(t *testing.T) {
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
	_, otherAuth := newUser("other", "secret")
	_, editorAuth := newUser("editor", "secret", Update)

	poly, err := store.Polys().New(NewPoly(NewPolyData{
		Kind: Outline,
		Points: Points{
			NewPoint(10, 20, "first", "meadows"),
			NewPoint(30, 40, "second", "ocean"),
			NewPoint(50, 60, "third", "swamp"),
		},
	}, owner.UserID))
	if err != nil {
		t.Fatalf("Polys().New: %v", err)
	}

	mux := NewRouter(NewService(store)).Mux()

	doPatch := func(path, auth, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, path, bytes.NewBufferString(body))
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	t.Run("owner updates biome of selected points without altering others", func(t *testing.T) {
		rec := doPatch("/points/"+poly.PolyID+"/biome", ownerAuth, `{"offsets":[0,2],"biome":"forest"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}

		var got Points
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if len(got) != 3 {
			t.Fatalf("expected 3 points, got %d", len(got))
		}
		if got[0] != (Point{X: 10, Y: 20, Label: "first", Biome: BlackForest}) ||
			got[1] != (Point{X: 30, Y: 40, Label: "second", Biome: Ocean}) ||
			got[2] != (Point{X: 50, Y: 60, Label: "third", Biome: BlackForest}) {
			t.Fatalf("unexpected points: %+v", got)
		}

		stored, err := store.Polys().Get(poly.PolyID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if stored.Points[0].Biome != BlackForest || stored.Points[1].Biome != Ocean || stored.Points[2].Biome != BlackForest {
			t.Fatalf("unexpected stored points: %+v", stored.Points)
		}
	})

	t.Run("editor clears biome on selected points", func(t *testing.T) {
		rec := doPatch("/points/"+poly.PolyID+"/biome", editorAuth, `{"offsets":[0,1],"biome":""}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		stored, err := store.Polys().Get(poly.PolyID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if stored.Points[0].Biome != "" || stored.Points[1].Biome != "" || stored.Points[2].Biome != BlackForest {
			t.Fatalf("unexpected stored points: %+v", stored.Points)
		}
	})

	t.Run("invalid offset in batch leaves poly unchanged", func(t *testing.T) {
		rec := doPatch("/points/"+poly.PolyID+"/biome", ownerAuth, `{"offsets":[0,99],"biome":"plains"}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
		stored, err := store.Polys().Get(poly.PolyID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if stored.Points[0].Biome != "" {
			t.Fatalf("point 0 mutated despite invalid offset: %+v", stored.Points[0])
		}
	})

	for _, tc := range []struct {
		name string
		path string
		auth string
		body string
		code int
	}{
		{"unauthenticated", "/points/" + poly.PolyID + "/biome", "", `{"offsets":[0],"biome":"meadows"}`, http.StatusUnauthorized},
		{"other user without update right", "/points/" + poly.PolyID + "/biome", otherAuth, `{"offsets":[0],"biome":"meadows"}`, http.StatusForbidden},
		{"empty offsets", "/points/" + poly.PolyID + "/biome", ownerAuth, `{"offsets":[],"biome":"meadows"}`, http.StatusBadRequest},
		{"negative offset", "/points/" + poly.PolyID + "/biome", ownerAuth, `{"offsets":[-1],"biome":"meadows"}`, http.StatusNotFound},
		{"missing poly", "/points/999/biome", ownerAuth, `{"offsets":[0],"biome":"meadows"}`, http.StatusNotFound},
		{"invalid biome", "/points/" + poly.PolyID + "/biome", ownerAuth, `{"offsets":[0],"biome":"lava"}`, http.StatusBadRequest},
		{"invalid json", "/points/" + poly.PolyID + "/biome", ownerAuth, `{`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := doPatch(tc.path, tc.auth, tc.body)
			if rec.Code != tc.code {
				t.Fatalf("expected %d, got %d: %s", tc.code, rec.Code, rec.Body.String())
			}
		})
	}
}

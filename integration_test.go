package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bmhatfield/kort/app"
	"github.com/stretchr/testify/require"
)

func TestKortIntegration(t *testing.T) {
	initial := app.Points{
		{X: 10, Y: -20, Label: "shore", Biome: app.Ocean},
		{X: 30, Y: 40, Label: "camp", Biome: app.Ocean},
		{X: -50, Y: 60, Label: "dock", Biome: app.Ocean},
	}

	t.Run("create and view a polygon", func(t *testing.T) {
		kort := startTestKort(t)

		t.Run("add users through the admin CLI", func(t *testing.T) {
			mapperID, mapperAuth := kort.addUser(t, "mapper")
			ownerID, ownerAuth := kort.addUser(t, "owner")
			if mapperID == ownerID {
				t.Fatalf("both users were assigned ID %q", mapperID)
			}
			defaultRights := []app.AccessRight{app.Create, app.Read}
			mapper := kort.readUser(t, mapperID, mapperAuth, "mapper", defaultRights)
			owner := kort.readUser(t, ownerID, ownerAuth, "owner", defaultRights)

			var listed []app.User
			kort.request(t, http.MethodGet, "/users", mapperAuth, nil, http.StatusOK, &listed)
			if len(listed) != 2 {
				t.Fatalf("user list = %+v, want exactly two users", listed)
			}
			usersByID := make(map[string]app.User, len(listed))
			for _, user := range listed {
				usersByID[user.UserID] = user
			}
			require.Equal(t, map[string]app.User{
				mapperID: mapper,
				ownerID:  owner,
			}, usersByID, "users returned by the list")
		})

		t.Run("read a newly created polygon by ID and in the public list", func(t *testing.T) {
			id, auth := kort.addUser(t, "cartographer")
			polyID := kort.createPoly(t, auth, initial)
			poly := kort.readPoly(t, polyID, auth, id, initial)
			var listed []app.Poly
			kort.request(t, http.MethodGet, "/polys", "", nil, http.StatusOK, &listed)
			require.Equal(t, []app.Poly{poly}, listed, "public polygon list")
		})
	})

	t.Run("edit and delete a polygon", func(t *testing.T) {
		kort := startTestKort(t)
		id, auth := kort.addUser(t, "mapper")

		t.Run("append points", func(t *testing.T) {
			polyID := kort.createPoly(t, auth, initial[:2])
			kort.request(t, http.MethodPut, "/points/"+polyID, auth, initial[2:], http.StatusOK, nil)
			kort.readPoly(t, polyID, auth, id, initial)
		})

		t.Run("edit a point", func(t *testing.T) {
			polyID := kort.createPoly(t, auth, initial)
			edited := app.Point{X: -55, Y: 65, Label: "pier", Biome: app.Ocean}
			var got app.Point
			kort.request(t, http.MethodPut, "/point/"+polyID+"/2", auth, edited, http.StatusOK, &got)
			require.Equal(t, edited, got, "point update response")
			kort.readPoly(t, polyID, auth, id, app.Points{initial[0], initial[1], edited})
		})

		t.Run("change selected point biomes", func(t *testing.T) {
			polyID := kort.createPoly(t, auth, initial)
			change := app.UpdateBiomeRequest{Offsets: []int{0, 2}, Biome: app.BlackForest}
			want := slices.Clone(initial)
			want[0].Biome = app.BlackForest
			want[2].Biome = app.BlackForest
			var got app.Points
			kort.request(t, http.MethodPatch, "/points/"+polyID+"/biome", auth, change, http.StatusOK, &got)
			require.Equal(t, want, got, "biome update response")
			kort.readPoly(t, polyID, auth, id, want)
		})

		t.Run("remove a point", func(t *testing.T) {
			polyID := kort.createPoly(t, auth, initial)
			kort.request(t, http.MethodDelete, "/point/"+polyID+"/1", auth, nil, http.StatusOK, nil)
			kort.readPoly(t, polyID, auth, id, app.Points{initial[0], initial[2]})
		})

		t.Run("delete a polygon", func(t *testing.T) {
			polyID := kort.createPoly(t, auth, initial)
			otherID := kort.createPoly(t, auth, initial)
			kort.request(t, http.MethodDelete, "/poly/"+polyID, auth, nil, http.StatusOK, nil)
			var listed []app.Poly
			kort.request(t, http.MethodGet, "/polys", "", nil, http.StatusOK, &listed)
			if slices.ContainsFunc(listed, func(p app.Poly) bool { return p.PolyID == polyID }) {
				t.Fatalf("deleted polygon %q is still in the public list", polyID)
			}
			if !slices.ContainsFunc(listed, func(p app.Poly) bool { return p.PolyID == otherID }) {
				t.Fatalf("public list is missing polygon %q", otherID)
			}
		})
	})

	t.Run("grant permission to edit another user's polygon", func(t *testing.T) {
		kort := startTestKort(t)
		mapperID, mapperAuth := kort.addUser(t, "mapper")
		ownerID, ownerAuth := kort.addUser(t, "owner")
		polyID := kort.createPoly(t, ownerAuth, initial)
		path := "/point/" + polyID + "/0"
		edited := app.Point{X: 15, Y: -25, Label: "landing", Biome: app.Ocean}

		t.Run("deny the edit with default permissions", func(t *testing.T) {
			kort.request(t, http.MethodPut, path, mapperAuth, edited, http.StatusForbidden, nil)
			kort.readPoly(t, polyID, ownerAuth, ownerID, initial)
		})

		t.Run("allow the same edit after granting update rights", func(t *testing.T) {
			kort.runCLI(t, "edit-permissions", "--id", mapperID, "--update")
			kort.readUser(t, mapperID, mapperAuth, "mapper", []app.AccessRight{app.Create, app.Read, app.Update})
			var got app.Point
			kort.request(t, http.MethodPut, path, mapperAuth, edited, http.StatusOK, &got)
			require.Equal(t, edited, got, "point update response")
			kort.readPoly(t, polyID, ownerAuth, ownerID, app.Points{edited, initial[1], initial[2]})
		})
	})
}

type kortFixture struct {
	db     string
	url    string
	client *http.Client
}

func startTestKort(t *testing.T) kortFixture {
	t.Helper()
	// Use a short dir name so the admin Unix socket stays within macOS's 104-byte sun_path limit.
	dir, err := os.MkdirTemp("", "kort-*")
	if err != nil {
		t.Fatalf("create temp dir for Kort: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	db := filepath.Join(dir, "kort.db")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for Kort HTTP server: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- serveKort(ctx, listener, db) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("serve Kort: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Kort did not stop after cancellation")
		}
	})

	kort := kortFixture{
		db:     db,
		url:    "http://" + listener.Addr().String(),
		client: &http.Client{Timeout: 5 * time.Second},
	}
	kort.request(t, http.MethodGet, "/polys", "", nil, http.StatusOK, nil)
	admin, err := net.DialTimeout("unix", db+".sock", time.Second)
	if err != nil {
		t.Fatalf("connect to Kort admin socket: %v", err)
	}
	_ = admin.Close()

	return kort
}

func (k kortFixture) createPoly(t *testing.T, auth string, points app.Points) string {
	t.Helper()
	var created app.Identifier
	k.request(t, http.MethodPost, "/poly", auth, app.NewPolyData{Kind: app.Outline, Points: points}, http.StatusOK, &created)
	if created.ID == "" {
		t.Fatal("create polygon returned an empty ID")
	}
	return created.ID
}
func (k kortFixture) readPoly(t *testing.T, id, auth, owner string, points app.Points) app.Poly {
	t.Helper()
	var got app.Poly
	k.request(t, http.MethodGet, "/poly/"+id, auth, nil, http.StatusOK, &got)
	if got.PolyID != id || got.UserID != owner || got.Kind != app.Outline || got.Created.IsZero() {
		t.Fatalf("unexpected polygon metadata for polygon %q owned by %q: %+v", id, owner, got)
	}
	require.Equal(t, []app.Point(points), got.Points, "polygon points")
	return got
}
func (k kortFixture) readUser(t *testing.T, id, auth, name string, rights []app.AccessRight) app.User {
	t.Helper()
	var got app.User
	k.request(t, http.MethodGet, "/user/"+id, auth, nil, http.StatusOK, &got)
	if got.UserID != id || got.Name != name {
		t.Fatalf("user = %+v, want ID %q and name %q", got, id, name)
	}
	require.Equal(t, rights, got.Rights, "user rights")
	return got
}

func (k kortFixture) addUser(t *testing.T, name string) (id, auth string) {
	t.Helper()
	output := k.runCLI(t, "add-user", "--name", name, "--token", "integration-token-"+name)
	_, quoted, ok := strings.Cut(strings.TrimSpace(output), " - bearer: ")
	if !ok {
		t.Fatalf("missing bearer in add-user output %q", output)
	}
	auth, err := strconv.Unquote(quoted)
	if err != nil {
		t.Fatalf("unquote add-user bearer: %v", err)
	}
	bearer, err := app.DecodeBearer(auth)
	if err != nil || bearer.UserID == "" {
		t.Fatalf("invalid bearer in add-user output %q: %v", output, err)
	}
	return bearer.UserID, auth
}

func (k kortFixture) runCLI(t *testing.T, args ...string) string {
	t.Helper()
	var output bytes.Buffer
	command := newKortApp()
	command.Writer = &output
	command.ErrWriter = &output
	if err := command.Run(append([]string{"kort", "--db", k.db}, args...)); err != nil {
		t.Fatalf("kort %s: %v\n%s", args[0], err, output.String())
	}
	return output.String()
}

func (k kortFixture) request(t *testing.T, method, path, auth string, body any, status int, result any) {
	t.Helper()
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encode %s %s: %v", method, path, err)
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, k.url+path, payload)
	if err != nil {
		t.Fatalf("build %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := k.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s response: %v", method, path, err)
	}
	if resp.StatusCode != status {
		t.Fatalf("%s %s returned %d, want %d: %s", method, path, resp.StatusCode, status, data)
	}
	if result != nil {
		if err := json.Unmarshal(data, result); err != nil {
			t.Fatalf("decode %s %s response: %v (%s)", method, path, err, data)
		}
	}
}

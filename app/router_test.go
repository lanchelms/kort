package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestStaticHandlerCaching(t *testing.T) {
	dir := t.TempDir()
	staticDir := filepath.Join(dir, "static")
	require.NoError(t, os.MkdirAll(staticDir, 0700))

	t.Chdir(dir)
	store := NewStore(filepath.Join(dir, "test.db"), "users", "polys")
	defer store.Cleanup()
	handler := NewRouter(NewService(store)).Mux()

	nixTime := time.Unix(1, 0).UTC()
	for _, asset := range []struct {
		name string
		url  string
		v1   string
		v2   string
	}{
		{"index.html", "/?v=1", "<html>v1</html>", "<html>v2</html>"},
		{"app.js", "/app.js", "console.log(1)", "console.log(2)"},
	} {
		t.Run(asset.name, func(t *testing.T) {
			assetPath := filepath.Join(staticDir, asset.name)
			require.NoError(t, os.WriteFile(assetPath, []byte(asset.v1), 0600))

			require.NoError(t, os.Chtimes(assetPath, nixTime, nixTime))

			// Old epoch-1 If-Modified-Since without If-None-Match gets a fresh 200 with ETag and no Last-Modified.
			req := httptest.NewRequest(http.MethodGet, asset.url, nil)
			req.Header.Set("If-Modified-Since", nixTime.Format(http.TimeFormat))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)
			require.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
			require.Empty(t, rec.Header().Get("Last-Modified"))
			etagV1 := rec.Header().Get("ETag")
			require.NotEmpty(t, etagV1)
			require.Equal(t, asset.v1, rec.Body.String())

			// Matching If-None-Match returns 304 without body.
			req = httptest.NewRequest(http.MethodGet, asset.url, nil)
			req.Header.Set("If-None-Match", etagV1)
			rec = httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusNotModified, rec.Code)
			require.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
			require.Equal(t, etagV1, rec.Header().Get("ETag"))
			require.Empty(t, rec.Body.String())

			// Updating file content with the same epoch-1 mtime changes ETag and returns 200.
			require.NoError(t, os.WriteFile(assetPath, []byte(asset.v2), 0600))
			require.NoError(t, os.Chtimes(assetPath, nixTime, nixTime))

			req = httptest.NewRequest(http.MethodGet, asset.url, nil)
			req.Header.Set("If-None-Match", etagV1)
			rec = httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)
			require.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
			require.NotEqual(t, etagV1, rec.Header().Get("ETag"))
			require.Equal(t, asset.v2, rec.Body.String())
		})
	}

	// /index.html keeps http.FileServer's canonical redirect to ./.
	req := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusMovedPermanently, rec.Code)
	require.Equal(t, "./", rec.Header().Get("Location"))

	// Directories without an index still use the file server's redirect and listing.
	require.NoError(t, os.Mkdir(filepath.Join(staticDir, "assets"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(staticDir, "assets", "main.js"), []byte("void 0"), 0600))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets", nil))
	require.Equal(t, http.StatusMovedPermanently, rec.Code)
	require.Equal(t, "assets/", rec.Header().Get("Location"))

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
	require.Contains(t, rec.Body.String(), "main.js")

	// Missing files still return 404.
	req = httptest.NewRequest(http.MethodGet, "/missing.js", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code)

	// Non-static routes do not inherit the static Cache-Control middleware.
	req = httptest.NewRequest(http.MethodGet, "/polys", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Empty(t, rec.Header().Get("Cache-Control"))
}

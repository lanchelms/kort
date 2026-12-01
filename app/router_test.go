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

	indexPath := filepath.Join(staticDir, "index.html")
	require.NoError(t, os.WriteFile(indexPath, []byte("<html>v1</html>"), 0600))

	nixTime := time.Unix(1, 0).UTC()
	require.NoError(t, os.Chtimes(indexPath, nixTime, nixTime))

	t.Chdir(dir)
	store := NewStore(filepath.Join(dir, "test.db"), "users", "polys")
	defer store.Cleanup()
	handler := NewRouter(NewService(store)).Mux()

	// Old epoch-1 If-Modified-Since without If-None-Match gets a fresh 200 with ETag and no Last-Modified.
	req := httptest.NewRequest(http.MethodGet, "/?v=1", nil)
	req.Header.Set("If-Modified-Since", nixTime.Format(http.TimeFormat))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
	require.Empty(t, rec.Header().Get("Last-Modified"))
	etagV1 := rec.Header().Get("ETag")
	require.NotEmpty(t, etagV1)
	require.Equal(t, "<html>v1</html>", rec.Body.String())

	// Matching If-None-Match returns 304 without body.
	req = httptest.NewRequest(http.MethodGet, "/?v=1", nil)
	req.Header.Set("If-None-Match", etagV1)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotModified, rec.Code)
	require.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
	require.Equal(t, etagV1, rec.Header().Get("ETag"))
	require.Empty(t, rec.Body.String())

	// Updating file content with the same epoch-1 mtime changes ETag and returns 200.
	require.NoError(t, os.WriteFile(indexPath, []byte("<html>v2</html>"), 0600))
	require.NoError(t, os.Chtimes(indexPath, nixTime, nixTime))

	req = httptest.NewRequest(http.MethodGet, "/?v=1", nil)
	req.Header.Set("If-None-Match", etagV1)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
	require.NotEqual(t, etagV1, rec.Header().Get("ETag"))
	require.Equal(t, "<html>v2</html>", rec.Body.String())

	// /index.html keeps http.FileServer's canonical redirect to ./.
	req = httptest.NewRequest(http.MethodGet, "/index.html", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusMovedPermanently, rec.Code)
	require.Equal(t, "./", rec.Header().Get("Location"))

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

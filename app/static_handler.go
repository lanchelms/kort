package app

import (
	"crypto/sha256"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
)

var _ = mime.AddExtensionType(".force", "force-init-mime")

func staticHandler(root http.FileSystem) http.Handler {
	fallback := http.FileServer(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/index.html") {
			fallback.ServeHTTP(w, r)
			return
		}
		name := r.URL.Path
		if strings.HasSuffix(name, "/") {
			name += "index.html"
		}
		f, err := root.Open(name)
		if err != nil {
			fallback.ServeHTTP(w, r)
			return
		}
		defer f.Close()

		info, err := f.Stat()
		if err != nil || info.IsDir() {
			fallback.ServeHTTP(w, r)
			return
		}
		tag, err := contentETag(f)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("ETag", tag)
		http.ServeContent(w, r, info.Name(), time.Time{}, f)
	})
}

// contentETag hashes the file and rewinds it for serving.
func contentETag(content io.ReadSeeker) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, content); err != nil {
		return "", err
	}
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return fmt.Sprintf(`W/"%x"`, hash.Sum(nil)[:16]), nil
}

package app

import (
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestAdminSocket(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "p.db")
	sockPath := adminSocketPath(dbPath)

	t.Run("live server", func(t *testing.T) {
		store := NewStore(dbPath, "users", "polys")
		defer store.Cleanup()

		admin, err := StartAdminServer(dbPath, store)
		if err != nil {
			t.Fatalf("StartAdminServer: %v", err)
		}

		fi, err := os.Stat(sockPath)
		if err != nil {
			t.Fatalf("stat socket: %v", err)
		}
		if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
			t.Fatalf("expected socket mode 0600, got %o", fi.Mode().Perm())
		}

		u, err := addUser(dbPath, "live-user", "secret")
		if err != nil {
			t.Fatalf("addUser online: %v", err)
		}

		stored, err := store.Users().Get(u.UserID)
		if err != nil {
			t.Fatalf("store.Users().Get: %v", err)
		}
		if err := stored.VerifyToken("secret"); err != nil {
			t.Fatalf("VerifyToken: %v", err)
		}

		wantRights := []AccessRight{Create, Read, Update, Delete}
		if err := editPermissions(dbPath, u.UserID, wantRights); err != nil {
			t.Fatalf("editPermissions online: %v", err)
		}
		stored, err = store.Users().Get(u.UserID)
		if err != nil {
			t.Fatalf("store.Users().Get after edit: %v", err)
		}
		if !reflect.DeepEqual(stored.Rights, wantRights) {
			t.Fatalf("expected rights %v, got %v", wantRights, stored.Rights)
		}

		if err := editPermissions(dbPath, "999", wantRights); err == nil {
			t.Fatal("expected error for unknown user ID")
		}

		if err := admin.Close(); err != nil {
			t.Fatalf("admin.Close: %v", err)
		}
		if _, err := os.Stat(sockPath); !os.IsNotExist(err) {
			t.Fatalf("expected socket to be removed after Close, got err=%v", err)
		}
	})

	t.Run("offline and stale socket fallback", func(t *testing.T) {
		// Leave a stale socket on disk to simulate an unclean server exit.
		ln, err := net.Listen("unix", sockPath)
		if err != nil {
			t.Fatalf("create stale socket: %v", err)
		}
		ln.(*net.UnixListener).SetUnlinkOnClose(false)
		ln.Close()

		u, err := addUser(dbPath, "offline-user", "secret2")
		if err != nil {
			t.Fatalf("addUser offline with stale socket: %v", err)
		}
		if err := editPermissions(dbPath, u.UserID, []AccessRight{Read}); err != nil {
			t.Fatalf("editPermissions offline with stale socket: %v", err)
		}

		// Starting the server again should replace the stale socket cleanly.
		store := NewStore(dbPath, "users", "polys")
		defer store.Cleanup()

		admin, err := StartAdminServer(dbPath, store)
		if err != nil {
			t.Fatalf("StartAdminServer over stale socket: %v", err)
		}
		defer admin.Close()

		stored, err := store.Users().Get(u.UserID)
		if err != nil {
			t.Fatalf("store.Users().Get: %v", err)
		}
		if !reflect.DeepEqual(stored.Rights, []AccessRight{Read}) {
			t.Fatalf("expected rights [r], got %v", stored.Rights)
		}
	})
}

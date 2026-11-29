package app

import (
	"errors"
	"log"
	"time"

	bolt "go.etcd.io/bbolt"
	bolterrors "go.etcd.io/bbolt/errors"
)

var (
	ErrNotFound = errors.New("not found")
	ErrNoBucket = errors.New("no bucket")
)

func Key(k string) []byte {
	return []byte(k)
}

type Store struct {
	db *bolt.DB
}

func (s *Store) Cleanup() {
	s.db.Close()
}

func (s *Store) Users() *Object[*User] {
	return &Object[*User]{
		db:     s.db,
		bucket: "users",
	}
}

func (s *Store) Polys() *Object[*Poly] {
	return &Object[*Poly]{
		db:     s.db,
		bucket: "polys",
	}
}

func NewStore(path string, buckets ...string) *Store {
	db, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		if errors.Is(err, bolterrors.ErrTimeout) {
			log.Fatalf("%v: database %q is locked by another process; another kort server or tool may be holding the lock, or admin socket %q is unavailable", err, path, adminSocketPath(path))
		}
		log.Fatal(err)
	}

	if err := db.Update(func(tx *bolt.Tx) error {
		for i, name := range buckets {
			b, err := tx.CreateBucketIfNotExists(Key(name))
			if err != nil {
				return err
			}
			log.Printf("(%d/%d) %s: %d key-value pairs", i+1, len(buckets), name, b.Stats().KeyN)
		}
		return nil
	}); err != nil {
		log.Fatalf("unable to set up points DB: %v", err)
	}

	return &Store{db: db}
}

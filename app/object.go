package app

import (
	"errors"
	"strconv"

	"github.com/vmihailenco/msgpack/v5"
	bolt "go.etcd.io/bbolt"
)

// ErrDelete tells Object.Mutate to delete the object in the same transaction
// and return (zero, nil).
var ErrDelete = errors.New("delete")

type Identifiable[T any] interface {
	ID() string
	WithID(string) T
}

type Object[T Identifiable[T]] struct {
	db     *bolt.DB
	bucket string
}

func (o *Object[T]) New(obj T) (T, error) {
	if err := o.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(Key(o.bucket))
		if bucket == nil {
			return ErrNoBucket
		}

		seq, err := bucket.NextSequence()
		if err != nil {
			return err
		}

		obj = obj.WithID(strconv.Itoa(int(seq)))

		b, err := msgpack.Marshal(obj)
		if err != nil {
			return err
		}

		return bucket.Put(Key(obj.ID()), b)
	}); err != nil {
		return obj, err
	}

	return obj, nil
}

func (o *Object[T]) Replace(obj T) error {
	return o.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(Key(o.bucket))
		if bucket == nil {
			return ErrNoBucket
		}

		b, err := msgpack.Marshal(obj)
		if err != nil {
			return err
		}

		return bucket.Put(Key(obj.ID()), b)
	})
}

// Mutate reads, updates, and persists the object with id in one Bolt transaction.
// If mutate returns ErrDelete, the key is deleted and Mutate returns (zero, nil).
func (o *Object[T]) Mutate(id string, mutate func(T) (T, error)) (T, error) {
	var obj, zero T
	err := o.db.Update(func(tx *bolt.Tx) error {
		bucket, err := o.read(tx, id, &obj)
		if err != nil {
			return err
		}
		updated, err := mutate(obj)
		if errors.Is(err, ErrDelete) {
			obj = zero
			return bucket.Delete(Key(id))
		}
		if err != nil {
			return err
		}

		obj = updated
		b, err := msgpack.Marshal(obj)
		if err != nil {
			return err
		}
		return bucket.Put(Key(id), b)
	})
	if err != nil {
		return zero, err
	}
	return obj, nil
}

func (o *Object[T]) Get(id string) (T, error) {
	var obj T
	err := o.db.View(func(tx *bolt.Tx) error {
		_, err := o.read(tx, id, &obj)
		return err
	})
	return obj, err
}

func (o *Object[T]) read(tx *bolt.Tx, id string, obj *T) (*bolt.Bucket, error) {
	bucket := tx.Bucket(Key(o.bucket))
	if bucket == nil {
		return nil, ErrNoBucket
	}

	b := bucket.Get(Key(id))
	if b == nil {
		return nil, ErrNotFound
	}
	return bucket, msgpack.Unmarshal(b, obj)
}

func (o *Object[T]) List() ([]T, error) {
	out := make([]T, 0)
	if err := o.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(Key(o.bucket))
		if bucket == nil {
			return ErrNoBucket
		}

		return bucket.ForEach(func(k, v []byte) error {
			var obj T
			if err := msgpack.Unmarshal(v, &obj); err != nil {
				return err
			}

			out = append(out, obj)
			return nil
		})
	}); err != nil {
		return nil, err
	}

	return out, nil
}

func (o *Object[T]) Delete(id string) error {
	return o.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(Key(o.bucket))
		if bucket == nil {
			return ErrNoBucket
		}

		return bucket.Delete(Key(id))
	})
}

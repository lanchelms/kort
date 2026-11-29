package app

import (
	"errors"
	"strconv"

	"github.com/vmihailenco/msgpack/v5"
	bolt "go.etcd.io/bbolt"
)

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
		return o.write(tx, obj.ID(), obj)
	}); err != nil {
		return obj, err
	}

	return obj, nil
}

func (o *Object[T]) Replace(obj T) error {
	return o.db.Update(func(tx *bolt.Tx) error {
		return o.write(tx, obj.ID(), obj)
	})
}

func (o *Object[T]) Mutate(id string, mutate func(T) (T, error)) (T, error) {
	var obj T
	err := o.db.Update(func(tx *bolt.Tx) error {
		if err := o.read(tx, id, &obj); err != nil {
			return err
		}
		updated, err := mutate(obj)
		if err != nil {
			return err
		}

		obj = updated
		return o.write(tx, id, obj)
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return obj, nil
}

// Upsert updates an existing object or passes the zero value to merge if id is absent.
func (o *Object[T]) Upsert(id string, merge func(T) T) error {
	return o.db.Update(func(tx *bolt.Tx) error {
		var obj T
		if err := o.read(tx, id, &obj); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		return o.write(tx, id, merge(obj))
	})
}

func (o *Object[T]) write(tx *bolt.Tx, id string, obj T) error {
	bucket := tx.Bucket(Key(o.bucket))
	if bucket == nil {
		return ErrNoBucket
	}

	b, err := msgpack.Marshal(obj)
	if err != nil {
		return err
	}
	return bucket.Put(Key(id), b)
}

func (o *Object[T]) Get(id string) (T, error) {
	var obj T
	err := o.db.View(func(tx *bolt.Tx) error {
		return o.read(tx, id, &obj)
	})
	return obj, err
}

func (o *Object[T]) read(tx *bolt.Tx, id string, obj *T) error {
	bucket := tx.Bucket(Key(o.bucket))
	if bucket == nil {
		return ErrNoBucket
	}

	b := bucket.Get(Key(id))
	if b == nil {
		return ErrNotFound
	}
	return msgpack.Unmarshal(b, obj)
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

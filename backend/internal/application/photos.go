package application

import (
	"context"
	"io"
)

type Photos interface {
	Save(string, []byte) error
	Remove(string)
	Open(string) (io.ReadSeekCloser, error)
}

func (s Catalog) ChangePhoto(ctx context.Context, actor, id int64, version int, key *string, body []byte) error {
	action := "dish.photo.remove"
	if key != nil {
		if err := s.Files.Save(*key, body); err != nil {
			return err
		}
		action = "dish.photo.replace"
	}
	var previous string
	ready := false
	err := s.Store.InCatalog(ctx, func(tx CatalogTx) error {
		before, err := tx.Lock("dish", id, version)
		if err != nil {
			return err
		}
		previous = before["image_key"]
		if previous == "" && key == nil {
			return nil
		}
		if err = tx.Photo(id, key); err != nil {
			return err
		}
		err = tx.Audit(actor, action, "dish", id, before)
		ready = err == nil
		return err
	})
	// A lost COMMIT response can still mean the new file is live.
	if err != nil {
		if key != nil && !ready {
			s.Files.Remove(*key)
		}
		return err
	}
	if previous != "" {
		s.Files.Remove(previous)
	}
	return nil
}

type PhotoReader interface {
	PhotoVisible(context.Context, string, []byte) (bool, error)
}

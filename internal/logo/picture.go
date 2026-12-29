// SPDX-License-Identifier: Elastic-2.0

package logo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/file"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
)

const (
	// MaxPicture is the size of the largest picture a person can upload.
	MaxPicture = 1 << 20
	// maxPicturePixels is the longest side of one.
	maxPicturePixels = 2000
)

// pictureType checks a picture by its content and returns its type.
func pictureType(data []byte) (string, error) {
	contentType, _ := filestore.DetectType(data)
	var size func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	switch contentType {
	case filestore.TypePNG:
		size, decode = png.DecodeConfig, png.Decode
	case filestore.TypeJPEG:
		size, decode = jpeg.DecodeConfig, jpeg.Decode
	default:
		return "", fault.PictureUnsupported
	}
	// The size first: a small file can hold a picture that fills the memory.
	config, err := size(bytes.NewReader(data))
	if err != nil || config.Width > maxPicturePixels || config.Height > maxPicturePixels {
		return "", fault.PictureUnsupported
	}
	if _, err := decode(bytes.NewReader(data)); err != nil {
		return "", fault.PictureUnsupported
	}
	return contentType, nil
}

// lockOpen locks an account whose picture the person may upload: they manage it, and no bank
// connection reads it.
func lockOpen(ctx context.Context, q *sqlcgen.Queries, userID, accountID uuid.UUID) (sqlcgen.LockAccountRow, error) {
	row, err := account.LockManaged(ctx, q, userID, accountID)
	if err != nil {
		return row, err
	}
	return row, account.CheckNotConnected(ctx, q, userID, accountID)
}

// Upload stores a picture for an account in place of the one before it. read gives the content, and
// is called only when the account can take a picture, so that a body is not read for nothing.
func (s *Service) Upload(ctx context.Context, userID, accountID uuid.UUID, read func() ([]byte, error)) error {
	if err := db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		_, err := lockOpen(ctx, q, userID, accountID)
		return err
	}); err != nil {
		return err
	}
	data, contentType, err := s.readPicture(ctx, read)
	if err != nil {
		return err
	}
	return s.o.Files.Save(ctx, userID, data, func(q *sqlcgen.Queries, objectKey, keyID string) error {
		row, err := lockOpen(ctx, q, userID, accountID)
		if err != nil {
			return err
		}
		if _, err := q.DeleteAccountPicture(ctx, sqlcgen.DeleteAccountPictureParams{UserID: userID, AccountID: accountID}); err != nil {
			return fmt.Errorf("delete the old picture: %w", err)
		}
		if err := q.InsertAccountPicture(ctx, sqlcgen.InsertAccountPictureParams{
			ID: uuid.Must(uuid.NewV7()), SpaceID: row.SpaceID, AccountID: accountID, ObjectKey: objectKey, KeyID: keyID,
			ContentType: contentType, SizeBytes: int32(len(data)), //nolint:gosec // At most MaxPicture.
		}); err != nil {
			return fmt.Errorf("store the picture: %w", err)
		}
		return events.Announce(ctx, q, userID)
	})
}

// Picture reads the picture of an account that the person sees.
func (s *Service) Picture(ctx context.Context, userID, id uuid.UUID) (out file.Content, err error) {
	var row sqlcgen.GetAccountPictureRow
	err = db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) (err error) {
		row, err = q.GetAccountPicture(ctx, sqlcgen.GetAccountPictureParams{UserID: userID, ID: id})
		return err
	})
	if db.IsNoRows(err) {
		return out, fault.NotFound
	}
	if err != nil {
		return out, fmt.Errorf("find the picture: %w", err)
	}
	name := "picture.png"
	if row.ContentType == filestore.TypeJPEG {
		name = "picture.jpg"
	}
	return s.o.Files.Load(ctx, row.ObjectKey, row.KeyID, name, row.ContentType)
}

// RemovePicture deletes the picture of an account, also of a connected one: a picture stays when an
// account is connected later.
func (s *Service) RemovePicture(ctx context.Context, userID, accountID uuid.UUID) error {
	return db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := account.LockManaged(ctx, q, userID, accountID); err != nil {
			return err
		}
		n, err := q.DeleteAccountPicture(ctx, sqlcgen.DeleteAccountPictureParams{UserID: userID, AccountID: accountID})
		if err != nil {
			return fmt.Errorf("delete the picture: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return events.Announce(ctx, q, userID)
	})
}

func (s *Service) readPicture(ctx context.Context, read func() ([]byte, error)) ([]byte, string, error) {
	if s.o.Files.State(ctx) != filestore.Ready {
		return nil, "", fault.FileStorageUnavailable
	}
	data, err := read()
	if err != nil && !errors.Is(err, fault.TooLarge) {
		return nil, "", err
	}
	if err != nil || len(data) > MaxPicture {
		return nil, "", fault.PictureTooLarge
	}
	contentType, err := pictureType(data)
	if err != nil {
		return nil, "", err
	}
	return data, contentType, nil
}

func lockEntry(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) (uuid.UUID, error) {
	space, err := q.LockPictureEntry(ctx, id)
	if db.IsNoRows(err) {
		return uuid.Nil, fault.NotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("lock household entry: %w", err)
	}
	return space, nil
}

// UploadPerson replaces a household picture after checking membership again.
func (s *Service) UploadPerson(ctx context.Context, user, id uuid.UUID, read func() ([]byte, error)) error {
	if err := db.InUserTx(ctx, s.o.Pool, user, func(q *sqlcgen.Queries) error { _, err := lockEntry(ctx, q, id); return err }); err != nil {
		return err
	}
	data, kind, err := s.readPicture(ctx, read)
	if err != nil {
		return err
	}
	return s.o.Files.Save(ctx, user, data, func(q *sqlcgen.Queries, key, keyID string) error {
		space, err := lockEntry(ctx, q, id)
		if err != nil {
			return err
		}
		if _, err = q.DeletePersonPicture(ctx, sqlcgen.DeletePersonPictureParams{UserID: user, PersonID: id}); err != nil {
			return fmt.Errorf("replace picture: %w", err)
		}
		if err = q.InsertPersonPicture(ctx, sqlcgen.InsertPersonPictureParams{
			ID: uuid.Must(uuid.NewV7()), SpaceID: space, PersonID: id, ObjectKey: key, KeyID: keyID, ContentType: kind,
			SizeBytes: int32(len(data)), //nolint:gosec // readPicture limits data to MaxPicture.
		}); err != nil {
			return fmt.Errorf("save picture: %w", err)
		}
		return events.Announce(ctx, q, user)
	})
}

// PersonPicture reads a picture visible in the current household.
func (s *Service) PersonPicture(ctx context.Context, user, id uuid.UUID) (file.Content, error) {
	var row sqlcgen.GetPersonPictureRow
	err := db.InUserTx(ctx, s.o.Pool, user, func(q *sqlcgen.Queries) (err error) {
		row, err = q.GetPersonPicture(ctx, sqlcgen.GetPersonPictureParams{UserID: user, ID: id})
		return err
	})
	if db.IsNoRows(err) {
		return file.Content{}, fault.NotFound
	}
	if err != nil {
		return file.Content{}, fmt.Errorf("read picture: %w", err)
	}
	name := "picture.png"
	if row.ContentType == filestore.TypeJPEG {
		name = "picture.jpg"
	}
	return s.o.Files.Load(ctx, row.ObjectKey, row.KeyID, name, row.ContentType)
}

// RemovePersonPicture queues the stored object for deletion.
func (s *Service) RemovePersonPicture(ctx context.Context, user, id uuid.UUID) error {
	return db.InUserTx(ctx, s.o.Pool, user, func(q *sqlcgen.Queries) error {
		if _, err := lockEntry(ctx, q, id); err != nil {
			return err
		}
		n, err := q.DeletePersonPicture(ctx, sqlcgen.DeletePersonPictureParams{UserID: user, PersonID: id})
		if err != nil {
			return fmt.Errorf("delete picture: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return events.Announce(ctx, q, user)
	})
}

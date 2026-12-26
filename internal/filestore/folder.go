// SPDX-License-Identifier: Elastic-2.0

package filestore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
)

// partSuffix names the file of an upload that is not complete. It follows from the key, so that
// Delete removes what a broken upload left.
const partSuffix = ".part"

// Folder keeps objects in a folder, for development and tests.
type Folder struct{ dir string }

var _ Store = Folder{}

// NewFolder stores below dir, which exists.
func NewFolder(dir string) Folder { return Folder{dir: dir} }

// Check implements Store.
func (f Folder) Check(context.Context) (State, string) {
	info, err := os.Stat(f.dir)
	if err != nil || !info.IsDir() {
		return Unreachable, ""
	}
	return Ready, ""
}

func (f Folder) root() (*os.Root, error) {
	root, err := os.OpenRoot(f.dir)
	if err != nil {
		return nil, fmt.Errorf("open the file folder: %w", err)
	}
	return root, nil
}

// Put implements Store. It writes a temporary file, syncs it and links it to its name, which
// refuses a name that exists.
func (f Folder) Put(_ context.Context, key string, body []byte) error {
	root, err := f.root()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := root.MkdirAll(path.Dir(key), 0o700); err != nil {
		return fmt.Errorf("make the folder of the object: %w", err)
	}
	temp := key + partSuffix
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("make a temporary file: %w", err)
	}
	// Only the temporary name goes: the file keeps the name it was linked to.
	defer func() { _ = root.Remove(temp) }()
	_, err = file.Write(body)
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return fmt.Errorf("write the file: %w", err)
	}
	if err := root.Link(temp, key); err != nil {
		return fmt.Errorf("name the file: %w", err)
	}
	dir, err := root.Open(path.Dir(key))
	if err != nil {
		return fmt.Errorf("open the folder of the object: %w", err)
	}
	if err := errors.Join(dir.Sync(), dir.Close()); err != nil {
		return fmt.Errorf("sync the folder of the object: %w", err)
	}
	return nil
}

// Get implements Store.
func (f Folder) Get(_ context.Context, key string) ([]byte, error) {
	root, err := f.root()
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	file, err := root.Open(key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("open the file: %w", err)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxObject))
	if err != nil {
		return nil, fmt.Errorf("read the file: %w", err)
	}
	return data, nil
}

// Delete implements Store.
func (f Folder) Delete(_ context.Context, key string) error {
	root, err := f.root()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for _, name := range []string{key, key + partSuffix} {
		if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("delete the file: %w", err)
		}
	}
	return nil
}

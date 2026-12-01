package confab

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// File is an uploaded file once stored.
type File struct {
	Key, Name, ContentType string
	Size                   int64
}

// Files keeps uploads in a directory, each under a random key, and speaker
// photos in an S3-compatible bucket when one is configured. A photo's key
// starts with "p-", which is how Open and Delete know where it lives: the
// key is the only thing a record keeps (findings F62).
type Files struct {
	dir    string
	photos *S3
}

// WithPhotos keeps photos in s3 from now on. Photos already on disk stay
// readable.
func (f *Files) WithPhotos(c *S3) *Files { f.photos = c; return f }

// photoPrefix marks a key held by the photo store.
const photoPrefix = "p-"

// maxPhoto bounds what PutPhoto holds in memory: S3 wants the length first.
const maxPhoto = 4 << 20

// Opened is a stored file ready to serve: bytes you can seek in, and when it
// last changed.
type Opened interface {
	io.ReadSeekCloser
	ModTime() time.Time
}

func NewFiles(dir string) (*Files, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	return &Files{dir: dir}, nil
}

var keyPattern = regexp.MustCompile(`^(p-)?[0-9a-f]{32}$`)

// Put stores an upload and returns it with its new key.
func (f *Files) Put(h *multipart.FileHeader) (File, error) {
	src, err := h.Open()
	if err != nil {
		return File{}, err
	}
	defer src.Close()
	return f.PutReader(h.Filename, src)
}

// PutPhoto stores a speaker's photo: in the photo store when there is one,
// else as Put does.
func (f *Files) PutPhoto(ctx context.Context, h *multipart.FileHeader) (File, error) {
	if f.photos == nil {
		return f.Put(h)
	}
	src, err := h.Open()
	if err != nil {
		return File{}, err
	}
	defer src.Close()
	b, err := io.ReadAll(io.LimitReader(src, maxPhoto+1))
	if err != nil {
		return File{}, err
	}
	if len(b) > maxPhoto {
		return File{}, ErrPhotoTooLarge
	}
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	key := photoPrefix + hex.EncodeToString(raw)
	ct := http.DetectContentType(b)
	if err := f.photos.Put(ctx, key, ct, b); err != nil {
		return File{}, err
	}
	return File{Key: key, Name: filepath.Base(h.Filename), ContentType: ct, Size: int64(len(b))}, nil
}

// PutReader stores what src holds under name.
func (f *Files) PutReader(filename string, src io.Reader) (File, error) {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	key := hex.EncodeToString(b)
	dst, err := os.OpenFile(filepath.Join(f.dir, key), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return File{}, err
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(src, head)
	ct := http.DetectContentType(head[:n])
	size, err := io.Copy(dst, io.MultiReader(bytes.NewReader(head[:n]), src))
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst.Name())
		return File{}, err
	}
	return File{Key: key, Name: filepath.Base(filename), ContentType: ct, Size: size}, nil
}

// Open opens a stored file; ErrNotFound for a key that isn't one.
func (f *Files) Open(ctx context.Context, key string) (Opened, error) {
	if !keyPattern.MatchString(key) {
		return nil, ErrNotFound
	}
	if strings.HasPrefix(key, photoPrefix) {
		if f.photos == nil {
			return nil, ErrNotFound
		}
		b, mod, err := f.photos.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		return &memFile{Reader: bytes.NewReader(b), mod: mod}, nil
	}
	file, err := os.Open(filepath.Join(f.dir, key))
	if os.IsNotExist(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &diskFile{file}, nil
}

type diskFile struct{ *os.File }

func (d *diskFile) ModTime() time.Time {
	if st, err := d.Stat(); err == nil {
		return st.ModTime()
	}
	return time.Time{}
}

type memFile struct {
	*bytes.Reader
	mod time.Time
}

func (m *memFile) Close() error       { return nil }
func (m *memFile) ModTime() time.Time { return m.mod }

// Delete removes stored files; a missing one is no error.
func (f *Files) Delete(keys ...string) error {
	for _, k := range keys {
		if !keyPattern.MatchString(k) {
			return fmt.Errorf("files: bad key %q", k)
		}
		if strings.HasPrefix(k, photoPrefix) {
			if f.photos == nil {
				return fmt.Errorf("files: %q is in the photo store, which isn't configured", k)
			}
			if err := f.photos.Delete(context.Background(), k); err != nil {
				return err
			}
			continue
		}
		if err := os.Remove(filepath.Join(f.dir, k)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

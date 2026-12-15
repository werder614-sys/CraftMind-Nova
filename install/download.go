package install

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"
)

// Metadata and payloads share the same verification and atomic write path.
// Size 0 means the provider didn't supply the size.
type transfer struct {
	path, url, digest string
	size              int64
}

func (t transfer) validate() error {
	if err := safe(t.path); err != nil {
		return err
	}
	if t.size < 0 || t.size > maxFileSize || t.url == "" {
		return fmt.Errorf("invalid download metadata for %s", t.path)
	}
	if t.digest != "" {
		if _, err := hex.DecodeString(t.digest); err != nil || (len(t.digest) != 40 && len(t.digest) != 128) {
			return fmt.Errorf("invalid checksum for %s", t.path)
		}
	}
	return nil
}

const maxFileSize int64 = 2 << 30

func hasher(digest string) hash.Hash {
	switch len(digest) {
	case 40:
		return sha1.New() // Minecraft metadata specifies SHA-1.
	case 128:
		return sha512.New()
	default:
		return sha256.New()
	}
}

// A few Maven profiles supply only a URL. Remember a local integrity check
// tied to that URL and path. It is not a provider signature.
func (t transfer) receipt() string {
	return fmt.Sprintf("cache/checksums/%x.sha256", sha256.Sum256([]byte(t.path+"\x00"+t.url)))
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(b)
}

func (t transfer) cached(ctx context.Context, root *os.Root) (bool, error) {
	if err := checkPath(root, t.path); err != nil {
		return false, err
	}
	f, err := root.Open(t.path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return false, err
	}
	if !st.Mode().IsRegular() {
		return false, fmt.Errorf("expected a file at %s", t.path)
	}
	if st.Size() == 0 || st.Size() > maxFileSize || (t.size > 0 && st.Size() != t.size) {
		return false, nil
	}
	want := t.digest
	if want == "" {
		b, err := readSmall(root, t.receipt(), 64)
		if os.IsNotExist(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		want = string(b)
	}
	h := hasher(t.digest)
	if _, err = io.Copy(h, contextReader{ctx, f}); err != nil {
		return false, err
	}
	return strings.EqualFold(want, hex.EncodeToString(h.Sum(nil))), nil
}

type progressWriter func(int64)

func (w progressWriter) Write(b []byte) (int, error) {
	w(int64(len(b)))
	return len(b), nil
}

func (t transfer) fetch(ctx context.Context, root *os.Root, limit int64, sizeKnown, received func(int64)) error {
	resp, err := get(ctx, t.url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	size := t.size
	if resp.ContentLength > 0 {
		if size > 0 && resp.ContentLength != size {
			return fmt.Errorf("unexpected size for %s", t.path)
		}
		size = resp.ContentLength
	}
	if size > limit {
		return fmt.Errorf("file too large: %s", t.path)
	}
	if size > 0 {
		limit = size
		if t.size == 0 && sizeKnown != nil {
			sizeKnown(size)
		}
	}
	h := hasher(t.digest)
	err = atomicWrite(root, t.path, func(w io.Writer) error {
		out := io.MultiWriter(w, h)
		if received != nil {
			out = io.MultiWriter(out, progressWriter(received))
		}
		n, e := io.Copy(out, io.LimitReader(contextReader{ctx, resp.Body}, limit+1))
		if e != nil {
			return e
		}
		if n == 0 || n > limit || (size > 0 && n != size) || (t.digest != "" && !strings.EqualFold(t.digest, hex.EncodeToString(h.Sum(nil)))) {
			return fmt.Errorf("integrity failure: %s", t.path)
		}
		return ctx.Err()
	})
	if err == nil && t.digest == "" {
		err = writeBytes(root, t.receipt(), []byte(hex.EncodeToString(h.Sum(nil))))
	}
	return err
}

func (t transfer) ensure(ctx context.Context, root *os.Root, limit int64) error {
	if err := t.validate(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ok, err := t.cached(ctx, root)
	if ok || err != nil {
		return err
	}
	return t.fetch(ctx, root, limit, nil, nil)
}

// Download retains the v0.2.0 CLI contract for an explicitly supplied URL.
func Download(ctx context.Context, root, p, u, hash string, size int64) error {
	dir, err := openRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	return (transfer{p, u, hash, size}).ensure(ctx, dir, maxFileSize)
}

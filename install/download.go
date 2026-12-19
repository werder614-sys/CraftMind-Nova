package install

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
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
	// Only a provider-pinned whole-file digest can authenticate a reused prefix.
	var credited int64
	return retry(ctx, t.path, func() error {
		var done int64
		credit := func(n int64) {
			done += n
			if done > credited && received != nil {
				received(done - credited)
				credited = done
			}
		}
		if t.size > limit {
			return fmt.Errorf("file too large: %s", t.path)
		}
		partial := t.partial()
		var offset int64
		if t.digest != "" {
			if err := checkPath(root, partial); err != nil {
				return err
			}
			st, err := root.Lstat(partial)
			if err == nil && st.Mode().IsRegular() && st.Size() < limit && (t.size == 0 || st.Size() < t.size) {
				offset = st.Size()
			} else if err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		resp, err := openRequest(ctx, http.MethodGet, t.url, offset)
		if errors.Is(err, errRange) {
			return restart(root, partial)
		}
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusPartialContent {
			if t.size == 0 {
				_, raw, _ := strings.Cut(resp.Header.Get("Content-Range"), "/")
				total, e := strconv.ParseInt(raw, 10, 64)
				if e != nil || total <= offset || total > limit {
					return restart(root, partial)
				}
				t.size = total
				if sizeKnown != nil {
					sizeKnown(total)
				}
			}
			expected := fmt.Sprintf("bytes %d-%d/%d", offset, t.size-1, t.size)
			if resp.Header.Get("Content-Range") != expected || resp.ContentLength >= 0 && resp.ContentLength != t.size-offset || resp.Header.Get("Content-Encoding") != "" && resp.Header.Get("Content-Encoding") != "identity" {
				return restart(root, partial)
			}
			reportTransfer(ctx, t.path, 0, 0, offset)
		} else {
			offset = 0
			if resp.ContentLength > 0 {
				if t.size > 0 && resp.ContentLength != t.size {
					return fmt.Errorf("unexpected size for %s", t.path)
				}
				if resp.ContentLength > limit {
					return fmt.Errorf("file too large: %s", t.path)
				}
				if t.size == 0 {
					t.size = resp.ContentLength
					if sizeKnown != nil {
						sizeKnown(t.size)
					}
				}
			}
		}
		if t.size > 0 {
			limit = t.size
		}
		h := hasher(t.digest)
		var interrupted error
		err = atomicStage(root, t.path, func(w io.Writer) (string, error) {
			out := io.MultiWriter(w, h, progressWriter(credit))
			if offset > 0 {
				f, e := root.Open(partial)
				if e != nil {
					return "", e
				}
				_, e = io.CopyN(out, contextReader{ctx, f}, offset)
				f.Close()
				if e != nil {
					return "", e
				}
			}
			n, e := io.Copy(out, io.LimitReader(contextReader{ctx, resp.Body}, limit-offset+1))
			if done > limit {
				return "", fmt.Errorf("file too large: %s", t.path)
			}
			if e == nil && t.size > 0 && done < t.size {
				e = io.ErrUnexpectedEOF
			}
			if e != nil {
				if n > 0 && t.digest != "" && done < t.size && (transient(e) || ctx.Err() != nil) {
					interrupted = e
					return partial, nil
				}
				return "", e
			}
			if done == 0 || t.digest != "" && !strings.EqualFold(t.digest, hex.EncodeToString(h.Sum(nil))) {
				if offset > 0 {
					return "", restart(root, partial)
				}
				return "", fmt.Errorf("integrity failure: %s", t.path)
			}
			return t.path, ctx.Err()
		})
		if err != nil {
			return err
		}
		if interrupted != nil {
			return interrupted
		}
		if t.digest == "" {
			return writeBytes(root, t.receipt(), []byte(hex.EncodeToString(h.Sum(nil))))
		}
		if t.size > 0 && checkPath(root, partial) == nil {
			_ = root.Remove(partial)
		}
		return nil
	})
}

var errRange = errors.New("invalid or stale resume range")

func restart(root *os.Root, partial string) error {
	if err := root.Remove(partial); err != nil && !os.IsNotExist(err) {
		return err
	}
	return retryable{errRange, 0}
}

func (t transfer) partial() string {
	key := fmt.Sprintf("%s\x00%s\x00%s", t.path, t.url, t.digest)
	return path.Join("cache/partial", fmt.Sprintf("%x.part", sha256.Sum256([]byte(key))))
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

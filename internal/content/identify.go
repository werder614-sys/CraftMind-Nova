package content

import (
	"context"
	"encoding/hex"
	"strings"
)

var hashes Memo[Version]

// Send only a SHA-512 fingerprint, never file paths, names or JAR contents.
func Identify(ctx context.Context, sum string) (Version, error) {
	if b, err := hex.DecodeString(sum); err != nil || len(b) != 64 {
		return Version{}, ErrInvalid
	}
	return hashes.Get(ctx, sum, 1000, func() (Version, error) {
		var v Version
		if err := read(ctx, origin+"version_file/"+sum+"?algorithm=sha512", "", &v); err != nil {
			return v, err
		}
		if ident.MatchString(v.Project) && ident.MatchString(v.ID) {
			for _, f := range v.Files {
				if strings.EqualFold(f.Hashes.SHA512, sum) {
					return v, nil
				}
			}
		}
		return Version{}, ErrInvalid
	})
}

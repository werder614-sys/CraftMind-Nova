package content

import (
	"errors"
	"testing"
)

func TestCache(t *testing.T) {
	var c Memo[int]
	hits := 0
	get := func() (int, error) {
		return c.Get(t.Context(), "id", 2, func() (int, error) {
			hits++
			if hits == 1 {
				return 0, errors.New("network")
			}
			return 1, nil
		})
	}
	if _, err := get(); err == nil {
		t.Fatal("error")
	}
	for range 3 {
		if x, err := get(); x != 1 || err != nil {
			t.Fatal(x, err)
		}
	}
	if hits != 2 {
		t.Fatal(hits)
	}
}

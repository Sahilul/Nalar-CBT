package service

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestRecentCache(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var c recentCache[string, int]
		reads := 0
		read := func() (int, error) { reads++; return reads, nil }
		get := func(key string, want int) {
			t.Helper()
			got, err := c.load(key, read)
			if err != nil || got != want {
				t.Fatalf("load(%q) = %d, %v, want %d", key, got, err, want)
			}
		}

		get("a", 1)
		get("a", 1)
		get("b", 2)

		time.Sleep(recentTTL)
		get("a", 3)
		if len(c.m) != 1 {
			t.Errorf("isi cache = %d, want 1: data lama harus dibuang", len(c.m))
		}

		c.drop("a")
		get("a", 4)
	})
}

func TestRecentCacheSkipsErrors(t *testing.T) {
	var c recentCache[string, int]
	fail := errors.New("database putus")
	if _, err := c.load("a", func() (int, error) { return 0, fail }); !errors.Is(err, fail) {
		t.Fatalf("load() error = %v, want %v", err, fail)
	}
	got, err := c.load("a", func() (int, error) { return 7, nil })
	if err != nil || got != 7 {
		t.Fatalf("load() = %d, %v, want 7", got, err)
	}
}

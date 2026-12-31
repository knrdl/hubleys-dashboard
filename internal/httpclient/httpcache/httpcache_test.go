package httpcache

import (
	"sync"
	"testing"
	"time"
)

func TestCache_SetAndGet(t *testing.T) {
	c := New(5*time.Minute, 0)
	c.Set("url1", "value1")

	got, ok := c.Get("url1")
	if !ok {
		t.Fatal("expected cache hit")
	}
	if got != "value1" {
		t.Errorf("got %v, want value1", got)
	}
}

func TestCache_Miss(t *testing.T) {
	c := New(5*time.Minute, 0)
	_, ok := c.Get("nonexistent")
	if ok {
		t.Error("expected cache miss")
	}
}

func TestCache_Expiration(t *testing.T) {
	c := New(50*time.Millisecond, 0)
	c.Set("url1", "value1")

	_, ok := c.Get("url1")
	if !ok {
		t.Fatal("expected cache hit before expiration")
	}

	time.Sleep(60 * time.Millisecond)

	_, ok = c.Get("url1")
	if ok {
		t.Error("expected cache miss after expiration")
	}
}

func TestCache_ZeroTTL(t *testing.T) {
	c := New(0, 0)
	c.Set("url1", "value1")

	_, ok := c.Get("url1")
	if ok {
		t.Error("expected cache miss with zero TTL (caching disabled)")
	}
}

func TestCache_NegativeTTL(t *testing.T) {
	c := New(-1*time.Minute, 0)
	c.Set("url1", "value1")

	_, ok := c.Get("url1")
	if ok {
		t.Error("expected cache miss with negative TTL")
	}
}

func TestCache_Clear(t *testing.T) {
	c := New(5*time.Minute, 0)
	c.Set("url1", "value1")
	c.Set("url2", "value2")

	c.Clear()

	_, ok := c.Get("url1")
	if ok {
		t.Error("expected cache miss after Clear")
	}
	_, ok = c.Get("url2")
	if ok {
		t.Error("expected cache miss after Clear")
	}
}

func TestCache_Overwrite(t *testing.T) {
	c := New(5*time.Minute, 0)
	c.Set("url1", "value1")
	c.Set("url1", "value2")

	got, ok := c.Get("url1")
	if !ok {
		t.Fatal("expected cache hit")
	}
	if got != "value2" {
		t.Errorf("got %v, want value2", got)
	}
}

func TestCache_ConcurrentAccess(t *testing.T) {
	c := New(5*time.Minute, 0)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := string(rune('a' + id))
			for j := 0; j < 100; j++ {
				c.Set(key, j)
				c.Get(key)
			}
		}(i)
	}
	wg.Wait()
}

// --- LRU eviction tests ---

func TestCache_MaxEntriesEviction(t *testing.T) {
	c := New(5*time.Minute, 3)

	c.Set("a", 1)
	c.Set("b", 2)
	c.Set("c", 3)

	if c.Len() != 3 {
		t.Fatalf("Len() = %d, want 3", c.Len())
	}

	c.Set("d", 4)

	if c.Len() != 3 {
		t.Errorf("Len() = %d, want 3 (after eviction)", c.Len())
	}

	_, ok := c.Get("a")
	if ok {
		t.Error("expected 'a' to be evicted")
	}

	for _, key := range []string{"b", "c", "d"} {
		if _, ok := c.Get(key); !ok {
			t.Errorf("expected %q to still be cached", key)
		}
	}
}

func TestCache_LRUUpdateOnGet(t *testing.T) {
	c := New(5*time.Minute, 3)

	c.Set("a", 1)
	c.Set("b", 2)
	c.Set("c", 3)

	c.Get("a")

	c.Set("d", 4)

	if _, ok := c.Get("a"); !ok {
		t.Error("expected 'a' to still be cached (was recently accessed)")
	}

	if _, ok := c.Get("b"); ok {
		t.Error("expected 'b' to be evicted (was LRU after 'a' was accessed)")
	}
}

func TestCache_LRUUpdateOnSet(t *testing.T) {
	c := New(5*time.Minute, 3)

	c.Set("a", 1)
	c.Set("b", 2)
	c.Set("c", 3)

	c.Set("a", 100)

	c.Set("d", 4)

	if _, ok := c.Get("a"); !ok {
		t.Error("expected 'a' to still be cached (was recently updated)")
	}
	if _, ok := c.Get("b"); ok {
		t.Error("expected 'b' to be evicted")
	}

	got, _ := c.Get("a")
	if got != 100 {
		t.Errorf("got %v, want 100", got)
	}
}

func TestCache_UnlimitedEntries(t *testing.T) {
	c := New(5*time.Minute, 0)

	for i := 0; i < 10000; i++ {
		c.Set(string(rune('a'+i%26))+string(rune('a'+i/26)), i)
	}

	if c.Len() < 1000 {
		t.Errorf("Len() = %d, expected many entries with unlimited cache", c.Len())
	}
}

func TestCache_Len(t *testing.T) {
	c := New(5*time.Minute, 0)

	if c.Len() != 0 {
		t.Errorf("Len() = %d, want 0", c.Len())
	}

	c.Set("a", 1)
	c.Set("b", 2)

	if c.Len() != 2 {
		t.Errorf("Len() = %d, want 2", c.Len())
	}

	c.Clear()

	if c.Len() != 0 {
		t.Errorf("Len() = %d, want 0 after Clear", c.Len())
	}
}

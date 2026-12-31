package sysconfig

import (
	"testing"
)

func testConfig(title string) *FileSysconfig {
	cfg, err := Parse([]byte(`
search_engines:
  - title: ` + title + `
    search_url: https://example.org
    allow: true
`))
	if err != nil {
		panic(err)
	}
	return cfg
}

func TestNewServer(t *testing.T) {
	cfg := testConfig("Test")
	s := NewServer(cfg)

	if s.Current() != cfg {
		t.Error("Current() should return the initial config")
	}
}

func TestServer_Store(t *testing.T) {
	s := NewServer(testConfig("Original"))

	newCfg := testConfig("Updated")
	s.Store(newCfg)

	if s.Current() != newCfg {
		t.Error("Current() should return the new config after Store")
	}
	if s.Current().SearchEngines[0].Title != "Updated" {
		t.Errorf("title = %q, want %q", s.Current().SearchEngines[0].Title, "Updated")
	}
}

func TestServer_ConcurrentAccess(t *testing.T) {
	s := NewServer(testConfig("Initial"))

	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				_ = s.Current()
			}
			done <- true
		}()
	}
	for i := 0; i < 5; i++ {
		go func() {
			for j := 0; j < 20; j++ {
				s.Store(testConfig("Updated"))
			}
			done <- true
		}()
	}
	for i := 0; i < 15; i++ {
		<-done
	}
}

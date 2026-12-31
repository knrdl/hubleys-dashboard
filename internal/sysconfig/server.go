package sysconfig

import (
	"sync/atomic"
)

// Server holds the sysconfig in memory with atomic swap support.
// The config is stored as an atomic.Pointer so that updates are safe
// for concurrent readers — each request sees either the old or new
// config, never a partially-updated state.
//
// Server does not know about config files. The caller is responsible
// for reading, parsing, and validating the config before calling Store.
type Server struct {
	sysCfg atomic.Pointer[FileSysconfig]
}

// NewServer creates a Server with the given initial configuration.
func NewServer(initial *FileSysconfig) *Server {
	s := &Server{}
	s.sysCfg.Store(initial)
	return s
}

// Store atomically replaces the current configuration.
// The caller must ensure the new config is fully parsed and validated
// before calling Store.
func (s *Server) Store(cfg *FileSysconfig) {
	s.sysCfg.Store(cfg)
}

// Current returns the current sysconfig.
func (s *Server) Current() *FileSysconfig {
	return s.sysCfg.Load()
}

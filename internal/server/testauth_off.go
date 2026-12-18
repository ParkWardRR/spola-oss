//go:build !testing

package server

import "net/http"

func (s *Server) registerTestRoutes(_ *http.ServeMux) {}

//go:build testing

package server

import "net/http"

func (s *Server) registerTestRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/test-login", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			SetupCode string `json:"setupCode"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, "bad request")
			return
		}
		ok := s.auth.verifySetupCode(body.SetupCode)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "invalid setup code")
			return
		}
		id := identity{User: "test-admin", Method: "test"}
		s.auth.setSession(w, id)
		writeJSON(w, http.StatusOK, map[string]string{"ok": "signed in as test-admin"})
	})
}

package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const sessionTTL = 12 * time.Hour

type identity struct {
	User   string `json:"user"`
	Method string `json:"method"`
}

func (i identity) ok() bool { return i.User != "" }

type storedPasskey struct {
	Name       string              `json:"name"`
	Created    time.Time           `json:"created"`
	LastUsed   time.Time           `json:"last_used"`
	Credential webauthn.Credential `json:"credential"`
}

type passkeyStore struct {
	UserID   []byte          `json:"user_id"`
	Passkeys []storedPasskey `json:"passkeys"`
}

type session struct {
	id      identity
	expires time.Time
}

type ceremony struct {
	data    *webauthn.SessionData
	expires time.Time
	name    string
}

type AuthConfig struct {
	RPID       string
	RPOrigins  []string
	Admins     []string
	DataDir    string
	CookieName string
	CSRFHeader string
	Logger     *slog.Logger
}

type auth struct {
	cfg    AuthConfig
	wa     *webauthn.WebAuthn
	admins map[string]bool
	log    *slog.Logger

	mu         sync.Mutex
	sessions   map[string]session
	ceremonies map[string]ceremony
	store      passkeyStore
}

func newAuth(cfg AuthConfig) (*auth, error) {
	if cfg.CookieName == "" {
		cfg.CookieName = "spola_session"
	}
	if cfg.CSRFHeader == "" {
		cfg.CSRFHeader = "X-Spola"
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPID:          cfg.RPID,
		RPDisplayName: "Spola",
		RPOrigins:     cfg.RPOrigins,
	})
	if err != nil {
		return nil, fmt.Errorf("configure passkeys: %w", err)
	}
	a := &auth{
		cfg:        cfg,
		wa:         wa,
		admins:     map[string]bool{},
		log:        cfg.Logger,
		sessions:   map[string]session{},
		ceremonies: map[string]ceremony{},
	}
	for _, s := range cfg.Admins {
		if s = strings.TrimSpace(strings.ToLower(s)); s != "" {
			a.admins[s] = true
		}
	}
	if b, err := os.ReadFile(a.passkeyFile()); err == nil {
		_ = json.Unmarshal(b, &a.store)
	}
	if len(a.store.UserID) == 0 {
		a.store.UserID = randBytes(32)
		a.saveStore()
	}
	a.ensureSetupCode()
	return a, nil
}

func (a *auth) reap(stop <-chan struct{}) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			now := time.Now()
			a.mu.Lock()
			for k, s := range a.sessions {
				if now.After(s.expires) {
					delete(a.sessions, k)
				}
			}
			for k, c := range a.ceremonies {
				if now.After(c.expires) {
					delete(a.ceremonies, k)
				}
			}
			a.mu.Unlock()
		}
	}
}

func (a *auth) passkeyFile() string   { return filepath.Join(a.cfg.DataDir, "passkeys.json") }
func (a *auth) setupCodeFile() string { return filepath.Join(a.cfg.DataDir, "setup-code") }

func (a *auth) ensureSetupCode() {
	a.mu.Lock()
	n := len(a.store.Passkeys)
	a.mu.Unlock()
	if n > 0 {
		_ = os.Remove(a.setupCodeFile())
		return
	}
	if _, err := os.Stat(a.setupCodeFile()); err == nil {
		return
	}
	code := strings.ToUpper(base64.RawURLEncoding.EncodeToString(randBytes(6)))
	if err := writeFileAtomic(a.setupCodeFile(), []byte(code+"\n"), 0o600); err != nil {
		a.log.Error("write setup code", "err", err)
		return
	}
	a.log.Info("no passkeys registered yet; read the one-time setup code", "file", a.setupCodeFile())
}

func (a *auth) verifySetupCode(code string) bool {
	raw, err := os.ReadFile(a.setupCodeFile())
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(
		[]byte(strings.TrimSpace(string(raw))),
		[]byte(strings.ToUpper(strings.TrimSpace(code))),
	) == 1
}

func (a *auth) saveStore() {
	b, _ := json.MarshalIndent(a.store, "", "  ")
	if err := writeFileAtomic(a.passkeyFile(), b, 0o600); err != nil {
		a.log.Error("save passkeys", "err", err)
	}
}

type adminUser struct {
	store *passkeyStore
	rpID  string
}

func (u adminUser) WebAuthnID() []byte          { return u.store.UserID }
func (u adminUser) WebAuthnName() string        { return "admin@" + u.rpID }
func (u adminUser) WebAuthnDisplayName() string { return "Spola admin" }
func (u adminUser) WebAuthnCredentials() []webauthn.Credential {
	out := make([]webauthn.Credential, len(u.store.Passkeys))
	for i, p := range u.store.Passkeys {
		out[i] = p.Credential
	}
	return out
}

func (a *auth) user() adminUser { return adminUser{store: &a.store, rpID: a.cfg.RPID} }

func (a *auth) whoIs(r *http.Request) identity {
	if r.Context().Value(tailnetKey) == true {
		login, _ := r.Context().Value(tailnetUserKey).(string)
		if login != "" && a.admins[login] {
			return identity{User: login, Method: "tailnet"}
		}
		return identity{}
	}
	c, err := r.Cookie(a.cfg.CookieName)
	if err != nil {
		return identity{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[c.Value]
	if !ok || time.Now().After(s.expires) {
		return identity{}
	}
	return s.id
}

func (a *auth) sameOrigin(r *http.Request) bool {
	if r.Header.Get(a.cfg.CSRFHeader) != "1" {
		return false
	}
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	for _, allowed := range a.cfg.RPOrigins {
		if o == allowed {
			return true
		}
	}
	return r.Context().Value(tailnetKey) == true && o == "http://"+r.Host
}

type authedHandler func(http.ResponseWriter, *http.Request, identity)

func (a *auth) require(h authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && !a.sameOrigin(r) {
			writeErr(w, http.StatusForbidden, "cross-site request refused")
			return
		}
		id := a.whoIs(r)
		if !id.ok() {
			writeErr(w, http.StatusUnauthorized, "sign in to do this")
			return
		}
		h(w, r, id)
	}
}

func (a *auth) setSession(w http.ResponseWriter, id identity) {
	tok := randToken()
	a.mu.Lock()
	a.sessions[tok] = session{id: id, expires: time.Now().Add(sessionTTL)}
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: a.cfg.CookieName, Value: tok, Path: "/",
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
		MaxAge: int(sessionTTL.Seconds()),
	})
}

func (a *auth) handleMe(w http.ResponseWriter, r *http.Request, tailnetURL string) {
	id := a.whoIs(r)
	a.mu.Lock()
	n := len(a.store.Passkeys)
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": id.ok(),
		"user":          id.User,
		"method":        id.Method,
		"passkeys":      n,
		"setupRequired": n == 0,
		"tailnetUrl":    tailnetURL,
		"viaTailnet":    r.Context().Value(tailnetKey) == true,
	})
}

func (a *auth) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(a.cfg.CookieName); err == nil {
		a.mu.Lock()
		delete(a.sessions, c.Value)
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name: a.cfg.CookieName, Value: "", Path: "/", MaxAge: -1,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]string{"ok": "signed out"})
}

func (a *auth) handleRegisterBegin(w http.ResponseWriter, r *http.Request) {
	if !a.sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-site request refused")
		return
	}
	var q struct {
		SetupCode string `json:"setupCode"`
		Name      string `json:"name"`
	}
	_ = readJSON(r, &q)

	id := a.whoIs(r)
	a.mu.Lock()
	defer a.mu.Unlock()
	if !id.ok() {
		code, err := os.ReadFile(a.setupCodeFile())
		if len(a.store.Passkeys) > 0 || err != nil ||
			subtle.ConstantTimeCompare(
				[]byte(strings.TrimSpace(string(code))),
				[]byte(strings.ToUpper(strings.TrimSpace(q.SetupCode))),
			) != 1 {
			writeErr(w, http.StatusUnauthorized, "sign in first, or enter the one-time setup code")
			return
		}
	}
	name := strings.TrimSpace(q.Name)
	if name == "" {
		name = "Passkey " + time.Now().Format("2006-01-02")
	}
	excl := make([]protocol.CredentialDescriptor, 0, len(a.store.Passkeys))
	for _, p := range a.store.Passkeys {
		excl = append(excl, p.Credential.Descriptor())
	}
	opts, data, err := a.wa.BeginRegistration(a.user(),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithExclusions(excl),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		}))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	cid := randToken()
	a.ceremonies[cid] = ceremony{data: data, expires: time.Now().Add(5 * time.Minute), name: name}
	writeJSON(w, http.StatusOK, map[string]any{"ceremony": cid, "options": opts})
}

func (a *auth) handleRegisterFinish(w http.ResponseWriter, r *http.Request) {
	if !a.sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-site request refused")
		return
	}
	cid := r.URL.Query().Get("ceremony")
	a.mu.Lock()
	c, ok := a.ceremonies[cid]
	delete(a.ceremonies, cid)
	a.mu.Unlock()
	if !ok || time.Now().After(c.expires) {
		writeErr(w, http.StatusBadRequest, "registration expired; start again")
		return
	}
	cred, err := a.wa.FinishRegistration(a.user(), *c.data, r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "passkey not accepted: "+err.Error())
		return
	}
	a.mu.Lock()
	a.store.Passkeys = append(a.store.Passkeys, storedPasskey{Name: c.name, Created: time.Now(), Credential: *cred})
	a.saveStore()
	a.mu.Unlock()
	a.ensureSetupCode()

	id := identity{User: c.name, Method: "passkey"}
	if !a.whoIs(r).ok() {
		a.setSession(w, id)
	}
	a.log.Info("passkey registered", "name", c.name)
	writeJSON(w, http.StatusOK, map[string]string{"ok": "passkey saved"})
}

func (a *auth) handleLoginBegin(w http.ResponseWriter, r *http.Request) {
	if !a.sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-site request refused")
		return
	}
	opts, data, err := a.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	cid := randToken()
	a.mu.Lock()
	a.ceremonies[cid] = ceremony{data: data, expires: time.Now().Add(5 * time.Minute)}
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ceremony": cid, "options": opts})
}

func (a *auth) handleLoginFinish(w http.ResponseWriter, r *http.Request) {
	if !a.sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-site request refused")
		return
	}
	cid := r.URL.Query().Get("ceremony")
	a.mu.Lock()
	c, ok := a.ceremonies[cid]
	delete(a.ceremonies, cid)
	a.mu.Unlock()
	if !ok || time.Now().After(c.expires) {
		writeErr(w, http.StatusBadRequest, "sign-in expired; try again")
		return
	}
	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		if subtle.ConstantTimeCompare(userHandle, a.store.UserID) != 1 {
			return nil, errors.New("unknown user")
		}
		return a.user(), nil
	}
	cred, err := a.wa.FinishDiscoverableLogin(handler, *c.data, r)
	if err != nil {
		a.log.Warn("passkey sign-in refused", "err", err)
		writeErr(w, http.StatusUnauthorized, "passkey not accepted")
		return
	}
	name := "passkey"
	a.mu.Lock()
	for i := range a.store.Passkeys {
		if string(a.store.Passkeys[i].Credential.ID) == string(cred.ID) {
			a.store.Passkeys[i].Credential.Authenticator.SignCount = cred.Authenticator.SignCount
			a.store.Passkeys[i].LastUsed = time.Now()
			name = a.store.Passkeys[i].Name
		}
	}
	a.saveStore()
	a.mu.Unlock()

	id := identity{User: name, Method: "passkey"}
	a.setSession(w, id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": "signed in", "user": name})
}

func (a *auth) handlePasskeyList(w http.ResponseWriter, r *http.Request, _ identity) {
	a.mu.Lock()
	defer a.mu.Unlock()
	type item struct {
		ID       string    `json:"id"`
		Name     string    `json:"name"`
		Created  time.Time `json:"created"`
		LastUsed time.Time `json:"lastUsed"`
	}
	out := []item{}
	for _, p := range a.store.Passkeys {
		out = append(out, item{
			ID:       base64.RawURLEncoding.EncodeToString(p.Credential.ID),
			Name:     p.Name,
			Created:  p.Created,
			LastUsed: p.LastUsed,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *auth) handlePasskeyDelete(w http.ResponseWriter, r *http.Request, who identity) {
	var q struct {
		ID string `json:"id"`
	}
	if err := readJSON(r, &q); err != nil {
		writeErr(w, http.StatusBadRequest, "could not read the request")
		return
	}
	a.mu.Lock()
	kept := make([]storedPasskey, 0, len(a.store.Passkeys))
	removed := ""
	for _, p := range a.store.Passkeys {
		if base64.RawURLEncoding.EncodeToString(p.Credential.ID) == q.ID {
			removed = p.Name
			continue
		}
		kept = append(kept, p)
	}
	if removed != "" && len(kept) == 0 && who.Method != "tailnet" {
		a.mu.Unlock()
		writeErr(w, http.StatusConflict, "that is the only passkey left — add another first, or remove it over the tailnet")
		return
	}
	a.store.Passkeys = kept
	a.saveStore()
	a.mu.Unlock()
	a.ensureSetupCode()

	if removed == "" {
		writeErr(w, http.StatusNotFound, "no passkey with that id")
		return
	}
	a.log.Info("passkey removed", "name", removed, "by", who.User)
	writeJSON(w, http.StatusOK, map[string]string{"ok": "removed"})
}

func randBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return b
}

func randToken() string { return base64.RawURLEncoding.EncodeToString(randBytes(32)) }

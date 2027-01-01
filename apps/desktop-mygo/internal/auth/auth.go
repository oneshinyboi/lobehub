// Package auth signs the native LobeHub desktop app in to a LobeHub server
// with the same OIDC authorization-code flow as the Electron app's AuthCtr:
// PKCE S256 and a random state, the system browser opening the server's
// authorization page, the app polling the server's handoff endpoint for the
// code, and the code exchanged for an access and a refresh token.
//
// Tokens live only in the OS credential store through mygo.Secrets; the
// server URL lives in config.json in the app's user data directory.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const (
	// DefaultServerURL is the LobeHub cloud server a fresh install signs in to.
	DefaultServerURL = "https://app.lobehub.com"

	// ClientID is the OAuth client of the desktop app.
	ClientID = "lobehub-desktop"

	// Resource is the OAuth resource the desktop app asks access for.
	Resource = "urn:lobehub:chat"

	// AuthURLFileEnv names the environment variable that, when set, makes
	// the app write the authorization URL to that file (mode 0600, atomically
	// renamed into place) instead of opening the system browser. Dev
	// launchers and tests use it so a script can approve the request with a
	// test account; it is the Electron app's LOBE_DESKTOP_AUTH_URL_FILE hook.
	AuthURLFileEnv = "LOBEHUB_DESKTOP_AUTH_URL_FILE"

	// PollInterval is how often the app asks the server for the sign-in result.
	PollInterval = 3 * time.Second
	// PollTimeout is how long a sign-in waits for the user in the browser.
	PollTimeout = 2 * time.Minute
	// RefreshBuffer is the window before expiry in which the access token is
	// refreshed; the Electron app uses the same ten minutes.
	RefreshBuffer = 10 * time.Minute
	// RefreshInterval is how often the access token's expiry is checked.
	RefreshInterval = 2 * time.Minute

	userAgent = "LobeHub Desktop"
)

// The OAuth parameters the authorization URL and the code exchange send.
const (
	redirectPath = "/oidc/callback/desktop"
	scope        = "profile email offline_access"
)

// The OIDC error codes that will not succeed on retry: the refresh token is
// invalid or revoked, or the client or scope is not allowed.
var nonRetryableOIDCCodes = []string{
	"invalid_grant",
	"invalid_client",
	"unauthorized_client",
	"access_denied",
	"invalid_scope",
}

// deterministicFailures will never succeed on retry either.
var deterministicFailures = []string{
	"no refresh token available",
	"missing tokens in refresh response",
}

// Phase is the stage of the sign-in flow the shell shows.
type Phase string

const (
	// SignedOut is waiting for a server URL and a Sign in.
	SignedOut Phase = "signed_out"
	// Waiting is after the browser opened, polling for the authorization.
	Waiting Phase = "waiting"
	// Verifying is exchanging the code for tokens.
	Verifying Phase = "verifying"
	// SignedIn is with the tokens stored in the OS credential store.
	SignedIn Phase = "signed_in"
)

// State is a snapshot of the sign-in state the shell shows.
type State struct {
	// Phase is the stage of the sign-in flow.
	Phase Phase
	// ServerURL is the normalized LobeHub server URL in use.
	ServerURL string
	// Error is an error to show inline, with a retry, or "" for none.
	Error string
}

// Options configures a Service. The zero value uses the real system: the
// configured config path, tokens in mygo.Secrets, the browser through
// mygo.Shell.OpenExternal, and the system's clock.
type Options struct {
	// ConfigPath is the config.json file; empty keeps settings in memory.
	ConfigPath string
	// Store keeps the tokens; nil is Secrets, the OS credential store.
	Store SecretStore
	// HTTPClient makes the OIDC requests; nil is a client timing out after 30s.
	HTTPClient *http.Client
	// OpenExternal opens the authorization URL in the system browser; nil is
	// mygo.Shell.OpenExternal.
	OpenExternal func(url string) error
	// Getenv reads the environment; nil is os.Getenv.
	Getenv func(name string) string
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Sleep waits for the poll interval, or returns early with the context's
	// error when it is cancelled; nil sleeps with a timer.
	Sleep func(ctx context.Context, d time.Duration) error
	// PollInterval, PollTimeout, RefreshBuffer and RefreshInterval override
	// the package constants when positive.
	PollInterval    time.Duration
	PollTimeout     time.Duration
	RefreshBuffer   time.Duration
	RefreshInterval time.Duration
}

func (o *Options) defaults() {
	if o.Store == nil {
		o.Store = Secrets{}
	}
	if o.HTTPClient == nil {
		o.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	if o.OpenExternal == nil {
		o.OpenExternal = func(u string) error { return mygo.Shell.OpenExternal(u) }
	}
	if o.Getenv == nil {
		o.Getenv = os.Getenv
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Sleep == nil {
		o.Sleep = sleepCtx
	}
	if o.PollInterval <= 0 {
		o.PollInterval = PollInterval
	}
	if o.PollTimeout <= 0 {
		o.PollTimeout = PollTimeout
	}
	if o.RefreshBuffer <= 0 {
		o.RefreshBuffer = RefreshBuffer
	}
	if o.RefreshInterval <= 0 {
		o.RefreshInterval = RefreshInterval
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Service is the OIDC sign-in: the server URL, the sign-in flow, the tokens
// in the credential store and their refresh.
type Service struct {
	opts Options

	mu         sync.Mutex
	phase      Phase
	serverURL  string
	errMsg     string
	tokens     Tokens
	flowSeq    int
	flowCancel context.CancelFunc
	listeners  map[int]func(State)
	nextListen int

	refreshMu sync.Mutex

	ctx    context.Context
	cancel context.CancelFunc
}

// New returns a service for the given options with their defaults. It reads
// config.json (or keeps settings in memory when ConfigPath is empty); the
// stored tokens are read by Load or Start.
func New(opts Options) *Service {
	opts.defaults()
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{
		opts:      opts,
		phase:     SignedOut,
		serverURL: DefaultServerURL,
		listeners: map[int]func(State){},
		ctx:       ctx,
		cancel:    cancel,
	}
	if opts.ConfigPath != "" {
		cfg, err := LoadConfig(opts.ConfigPath)
		s.serverURL = cfg.ServerURL
		if err != nil {
			s.errMsg = "Could not read settings: " + err.Error()
		}
	}
	return s
}

// State returns the current sign-in state.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return State{Phase: s.phase, ServerURL: s.serverURL, Error: s.errMsg}
}

// ServerURL returns the normalized server URL in use.
func (s *Service) ServerURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.serverURL
}

// ConfigPath returns the config.json path the service was made with, or ""
// when settings are kept in memory only.
func (s *Service) ConfigPath() string { return s.opts.ConfigPath }

// Subscribe calls fn with the new state after every change. fn runs on the
// goroutine that made the change (an event handler for the shell, or the
// flow's goroutine), so a UI posts it to its main thread. The returned
// function ends the subscription.
func (s *Service) Subscribe(fn func(State)) (unsubscribe func()) {
	s.mu.Lock()
	id := s.nextListen
	s.nextListen++
	s.listeners[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.listeners, id)
		s.mu.Unlock()
	}
}

// notify publishes the current state to the subscribers.
func (s *Service) notify() {
	st := s.State()
	s.mu.Lock()
	fns := make([]func(State), 0, len(s.listeners))
	for _, fn := range s.listeners {
		fns = append(fns, fn)
	}
	s.mu.Unlock()
	for _, fn := range fns {
		fn(st)
	}
}

// update changes the state under the lock and publishes it.
func (s *Service) update(fn func()) {
	s.mu.Lock()
	fn()
	s.mu.Unlock()
	s.notify()
}

// Load reads the tokens from the credential store: stored tokens mean the app
// is signed in. A store error leaves the app signed out with the error shown
// inline. A sign-in in progress is left alone.
func (s *Service) Load() {
	tokens, err := s.opts.Store.Load()
	s.update(func() {
		if s.phase == Waiting || s.phase == Verifying {
			return
		}
		switch {
		case err != nil:
			s.tokens = Tokens{}
			s.phase = SignedOut
			if s.errMsg == "" {
				s.errMsg = "Could not read the stored session: " + err.Error()
			}
		case tokens.AccessToken != "" && tokens.RefreshToken != "":
			s.tokens = tokens
			s.phase = SignedIn
			s.errMsg = ""
		default:
			s.tokens = Tokens{}
			s.phase = SignedOut
		}
	})
}

// Start loads the stored session, refreshes the access token when it is
// within the refresh buffer of expiry, and refreshes it as it nears expiry
// while ctx lives.
func (s *Service) Start(ctx context.Context) {
	s.Load()
	s.mu.Lock()
	signedIn := s.phase == SignedIn
	s.mu.Unlock()
	if signedIn {
		go func() { _ = s.RefreshIfNeeded(ctx) }()
	}
	go func() {
		ticker := time.NewTicker(s.opts.RefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = s.RefreshIfNeeded(ctx)
			}
		}
	}()
}

// Close stops the background refresh and any sign-in in progress.
func (s *Service) Close() {
	s.cancel()
	s.mu.Lock()
	if s.flowCancel != nil {
		s.flowCancel()
		s.flowCancel = nil
	}
	s.flowSeq++
	s.mu.Unlock()
}

// SignIn starts the OIDC sign-in flow for the server at raw: it normalizes
// and saves the server URL, opens the authorization URL in the system browser
// (or writes it to the file named by AuthURLFileEnv), and then polls the
// server's handoff endpoint in the background until the code arrives, the
// flow is cancelled or the poll timeout passes. State changes are published
// to the subscribers.
//
// A normalization, save or browser error is returned and shown inline.
func (s *Service) SignIn(raw string) error {
	server, err := NormalizeServerURL(raw)
	if err != nil {
		s.rejectSignIn(err.Error())
		return err
	}
	s.mu.Lock()
	if s.phase == SignedIn {
		s.mu.Unlock()
		return errors.New("already signed in")
	}
	s.clearFlowLocked()
	s.mu.Unlock()

	verifier, err := newCodeVerifier()
	if err != nil {
		s.rejectSignIn("Could not start sign-in: " + err.Error())
		return err
	}
	state, err := newState()
	if err != nil {
		s.rejectSignIn("Could not start sign-in: " + err.Error())
		return err
	}
	if err := s.saveConfig(server); err != nil {
		err = fmt.Errorf("could not save settings: %w", err)
		s.rejectSignIn(err.Error())
		return err
	}
	authURL := authorizationURL(server, state, codeChallenge(verifier))
	s.update(func() {
		s.serverURL = server
		s.errMsg = ""
	})
	if err := s.openAuthorizationURL(authURL); err != nil {
		err = fmt.Errorf("could not open the sign-in page: %w", err)
		s.update(func() {
			s.phase = SignedOut
			s.errMsg = err.Error()
		})
		return err
	}

	ctx, cancel := context.WithCancel(s.ctx)
	s.mu.Lock()
	s.flowSeq++
	seq := s.flowSeq
	s.flowCancel = cancel
	s.phase = Waiting
	s.errMsg = ""
	s.mu.Unlock()
	s.notify()

	go s.runFlow(ctx, flow{seq: seq, server: server, verifier: verifier, state: state})
	return nil
}

// rejectSignIn cancels any sign-in in progress and shows the error inline,
// signed out.
func (s *Service) rejectSignIn(msg string) {
	s.mu.Lock()
	s.clearFlowLocked()
	if s.phase != SignedIn {
		s.phase = SignedOut
		s.errMsg = msg
	}
	s.mu.Unlock()
	s.notify()
}

// Cancel stops a sign-in in progress and returns to signed out. The server
// URL is kept.
func (s *Service) Cancel() {
	s.mu.Lock()
	if s.phase != Waiting && s.phase != Verifying {
		s.mu.Unlock()
		return
	}
	if s.flowCancel != nil {
		s.flowCancel()
		s.flowCancel = nil
	}
	s.flowSeq++
	s.phase = SignedOut
	s.errMsg = ""
	s.mu.Unlock()
	s.notify()
}

// SignOut deletes the stored tokens and returns to signed out. The server URL
// is kept.
func (s *Service) SignOut() error {
	s.mu.Lock()
	s.clearFlowLocked()
	if err := s.opts.Store.Clear(); err != nil {
		if s.phase == SignedIn {
			s.errMsg = "Could not sign out: " + err.Error()
		} else {
			s.phase = SignedOut
			s.errMsg = "Could not delete the stored session: " + err.Error()
		}
		s.mu.Unlock()
		s.notify()
		return err
	}
	s.tokens = Tokens{}
	s.phase = SignedOut
	s.errMsg = ""
	s.mu.Unlock()
	s.notify()
	return nil
}

// clearFlowLocked cancels a sign-in in progress and invalidates its flow.
func (s *Service) clearFlowLocked() {
	if s.flowCancel != nil {
		s.flowCancel()
		s.flowCancel = nil
	}
	s.flowSeq++
}

// expiringSoon reports whether the access token expires within the refresh
// buffer. A token without an expiry is not refreshed.
func (s *Service) expiringSoon(tokens Tokens, now time.Time) bool {
	if tokens.ExpiresAt.IsZero() {
		return false
	}
	return !now.Before(tokens.ExpiresAt.Add(-s.opts.RefreshBuffer))
}

// RefreshIfNeeded refreshes the access token with the stored refresh token
// when it expires within the refresh buffer. It does nothing when signed out
// or when the token is still fresh.
func (s *Service) RefreshIfNeeded(ctx context.Context) error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	s.mu.Lock()
	if s.phase != SignedIn {
		s.mu.Unlock()
		return nil
	}
	tokens := s.tokens
	s.mu.Unlock()
	if !s.expiringSoon(tokens, s.opts.Now()) {
		return nil
	}
	return s.refreshLocked(ctx, tokens)
}

// Refresh refreshes the access token now, whether or not it is near expiry.
func (s *Service) Refresh(ctx context.Context) error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	s.mu.Lock()
	if s.phase != SignedIn {
		s.mu.Unlock()
		return errors.New("not signed in")
	}
	tokens := s.tokens
	s.mu.Unlock()
	return s.refreshLocked(ctx, tokens)
}

// RefreshNow starts a refresh of the access token in the background, for the
// Retry button after a failed refresh. The state is published when it ends.
func (s *Service) RefreshNow() {
	go func() {
		_ = s.Refresh(s.ctx)
	}()
}

// refreshLocked performs one token refresh; the caller holds refreshMu.
func (s *Service) refreshLocked(ctx context.Context, tokens Tokens) error {
	if tokens.RefreshToken == "" {
		err := errors.New("no refresh token available")
		s.expireSession(err)
		return err
	}
	server := s.ServerURL()
	newTokens, err := s.requestRefresh(ctx, server, tokens.RefreshToken)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if isNonRetryable(err) {
			s.expireSession(err)
			return err
		}
		s.update(func() {
			if s.phase == SignedIn {
				s.errMsg = "Could not refresh the session: " + err.Error()
			}
		})
		return err
	}

	s.mu.Lock()
	if s.phase != SignedIn || s.tokens.RefreshToken != tokens.RefreshToken {
		s.mu.Unlock()
		return nil
	}
	if err := s.opts.Store.Save(newTokens); err != nil {
		s.errMsg = "Could not save the refreshed session: " + err.Error()
		s.mu.Unlock()
		s.notify()
		return err
	}
	s.tokens = newTokens
	s.errMsg = ""
	s.mu.Unlock()
	s.notify()
	return nil
}

// expireSession clears the tokens after a non-retryable refresh failure and
// returns to signed out with the reason shown inline.
func (s *Service) expireSession(cause error) {
	msg := "Your session has expired. Sign in again."
	if cause != nil {
		msg = "Your session has expired (" + cause.Error() + "). Sign in again."
	}
	s.mu.Lock()
	if s.phase == SignedIn {
		_ = s.opts.Store.Clear()
		s.tokens = Tokens{}
		s.phase = SignedOut
		s.errMsg = msg
	}
	s.mu.Unlock()
	s.notify()
}

// saveConfig persists the normalized server URL when a config path is set.
func (s *Service) saveConfig(server string) error {
	if s.opts.ConfigPath == "" {
		return nil
	}
	return SaveConfig(s.opts.ConfigPath, Config{ServerURL: server})
}

// openAuthorizationURL hands the URL to the system browser, or to the file
// named by AuthURLFileEnv when that is set.
func (s *Service) openAuthorizationURL(u string) error {
	if file := s.opts.Getenv(AuthURLFileEnv); file != "" {
		return writeFileAtomic(file, []byte(u), 0o600)
	}
	return s.opts.OpenExternal(u)
}

// authorizationURL builds the OIDC authorization URL with the parameters the
// Electron app's AuthCtr sends.
func authorizationURL(server, state, challenge string) string {
	q := url.Values{}
	q.Set("client_id", ClientID)
	q.Set("redirect_uri", redirectURI(server))
	q.Set("response_type", "code")
	q.Set("scope", scope)
	q.Set("prompt", "consent")
	q.Set("resource", Resource)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	// Spaces as %20, as URLSearchParams and Node's querystring write them.
	return server + "/oidc/auth?" + strings.ReplaceAll(q.Encode(), "+", "%20")
}

// redirectURI returns the desktop OIDC callback of server.
func redirectURI(server string) string { return server + redirectPath }

// newCodeVerifier returns 32 random bytes, base64url without padding: the
// PKCE code_verifier (43 characters).
func newCodeVerifier() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// codeChallenge returns base64url(SHA-256(verifier)) without padding.
func codeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// newState returns 16 random bytes as hex: the OAuth state (32 characters).
func newState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// flow is one sign-in attempt.
type flow struct {
	seq      int
	server   string
	verifier string
	state    string
}

// runFlow polls the server's handoff endpoint for the authorization code and
// exchanges it for tokens.
func (s *Service) runFlow(ctx context.Context, f flow) {
	start := s.opts.Now()
	for {
		if err := s.opts.Sleep(ctx, s.opts.PollInterval); err != nil {
			return // cancelled or the app closed
		}
		if s.opts.Now().Sub(start) > s.opts.PollTimeout {
			s.failFlow(f.seq, "Sign-in timed out. Try again.")
			return
		}
		res, err := s.pollHandoff(ctx, f.server, f.state)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			s.failFlow(f.seq, "Sign-in failed: "+err.Error())
			return
		}
		if res == nil {
			continue // 404: the user has not finished in the browser
		}
		if res.state != f.state {
			s.failFlow(f.seq, "Sign-in failed: the server returned a different sign-in state.")
			return
		}
		if !s.setPhase(f.seq, Verifying) {
			return
		}
		tokens, err := s.exchangeCode(ctx, f.server, res.code, f.verifier)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			s.failFlow(f.seq, "Sign-in failed: "+err.Error())
			return
		}
		s.mu.Lock()
		if s.flowSeq != f.seq || s.phase != Verifying {
			s.mu.Unlock()
			return // cancelled or superseded meanwhile
		}
		if err := s.opts.Store.Save(tokens); err != nil {
			s.mu.Unlock()
			s.failFlow(f.seq, "Could not save the sign-in: "+err.Error())
			return
		}
		s.tokens = tokens
		s.phase = SignedIn
		s.errMsg = ""
		s.flowCancel = nil
		s.mu.Unlock()
		s.notify()
		return
	}
}

// setPhase moves the flow to phase; it reports whether the flow is still the
// active one.
func (s *Service) setPhase(seq int, phase Phase) bool {
	s.mu.Lock()
	if s.flowSeq != seq || s.phase != Waiting {
		s.mu.Unlock()
		return false
	}
	s.phase = phase
	s.mu.Unlock()
	s.notify()
	return true
}

// failFlow ends the flow with an inline error and returns to signed out. A
// seq of 0 fails whatever flow is in progress.
func (s *Service) failFlow(seq int, msg string) {
	s.mu.Lock()
	if seq != 0 && s.flowSeq != seq {
		s.mu.Unlock()
		return
	}
	s.flowSeq++
	if s.flowCancel != nil {
		s.flowCancel()
		s.flowCancel = nil
	}
	if s.phase != SignedIn {
		s.phase = SignedOut
		s.errMsg = msg
	}
	s.mu.Unlock()
	s.notify()
}

// handoff is what the server hands the app once the user authorized it.
type handoff struct {
	code  string
	state string
}

// pollHandoff asks the server for the sign-in result once. A 404 means the
// user has not finished yet.
func (s *Service) pollHandoff(ctx context.Context, server, state string) (*handoff, error) {
	q := url.Values{}
	q.Set("id", state)
	q.Set("client", "desktop")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server+"/oidc/handoff?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := s.opts.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	var body struct {
		Success bool `json:"success"`
		Data    struct {
			Payload *struct {
				Code  string `json:"code"`
				State string `json:"state"`
			} `json:"payload"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("unreadable handoff response: %w", err)
	}
	if !body.Success || body.Data.Payload == nil {
		return nil, nil
	}
	if body.Data.Payload.Code == "" {
		return nil, errors.New("the handoff response has no code")
	}
	return &handoff{code: body.Data.Payload.Code, state: body.Data.Payload.State}, nil
}

// tokenResponse is the OIDC token endpoint's reply.
type tokenResponse struct {
	AccessToken      string      `json:"access_token"`
	RefreshToken     string      `json:"refresh_token"`
	ExpiresIn        json.Number `json:"expires_in"`
	Error            string      `json:"error"`
	ErrorDescription string      `json:"error_description"`
}

// tokens converts a token response into Tokens, computing the expiry from
// expires_in when present.
func (t tokenResponse) tokens(now time.Time) Tokens {
	out := Tokens{AccessToken: t.AccessToken, RefreshToken: t.RefreshToken}
	if secs, err := strconv.ParseFloat(string(t.ExpiresIn), 64); err == nil && secs > 0 {
		out.ExpiresAt = now.Add(time.Duration(secs * float64(time.Second)))
	}
	return out
}

// tokenError is a non-2xx reply of the token endpoint, keeping the OIDC error
// code so a refresh can tell a revoked grant from a transient failure.
type tokenError struct {
	Status int
	Code   string
	Desc   string
}

// detail returns the OIDC error and description as one string.
func (e *tokenError) detail() string {
	return strings.TrimSpace(strings.Join([]string{e.Code, e.Desc}, " "))
}

// Error names the HTTP status and the OIDC error.
func (e *tokenError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("%d %s %s", e.Status, http.StatusText(e.Status), e.detail()))
}

// postToken posts form to <server>/oidc/token and decodes the reply.
func (s *Service) postToken(ctx context.Context, server string, form url.Values) (tokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server+"/oidc/token", strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := s.opts.HTTPClient.Do(req)
	if err != nil {
		return tokenResponse{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return tokenResponse{}, err
	}
	var tr tokenResponse
	decErr := json.Unmarshal(body, &tr)
	if resp.StatusCode != http.StatusOK {
		return tokenResponse{}, &tokenError{Status: resp.StatusCode, Code: tr.Error, Desc: tr.ErrorDescription}
	}
	if decErr != nil {
		return tokenResponse{}, fmt.Errorf("unreadable token response: %w", decErr)
	}
	return tr, nil
}

// exchangeCode exchanges the authorization code for tokens at the token
// endpoint with the PKCE verifier.
func (s *Service) exchangeCode(ctx context.Context, server, code, verifier string) (Tokens, error) {
	form := url.Values{}
	form.Set("client_id", ClientID)
	form.Set("code", code)
	form.Set("code_verifier", verifier)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", redirectURI(server))
	tr, err := s.postToken(ctx, server, form)
	if err != nil {
		var te *tokenError
		if errors.As(err, &te) {
			msg := strings.TrimSpace(fmt.Sprintf("token exchange: %d %s %s", te.Status, http.StatusText(te.Status), te.detail()))
			return Tokens{}, errors.New(msg)
		}
		return Tokens{}, fmt.Errorf("token exchange: %w", err)
	}
	if tr.AccessToken == "" || tr.RefreshToken == "" {
		return Tokens{}, errors.New("Invalid token response: missing required fields")
	}
	return tr.tokens(s.opts.Now()), nil
}

// requestRefresh trades the refresh token for new tokens.
func (s *Service) requestRefresh(ctx context.Context, server, refreshToken string) (Tokens, error) {
	form := url.Values{}
	form.Set("client_id", ClientID)
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	tr, err := s.postToken(ctx, server, form)
	if err != nil {
		var te *tokenError
		if errors.As(err, &te) {
			msg := strings.TrimSpace(fmt.Sprintf("Token refresh failed: %d %s %s", te.Status, http.StatusText(te.Status), te.detail()))
			return Tokens{}, errors.New(msg)
		}
		return Tokens{}, fmt.Errorf("Token refresh failed: %w", err)
	}
	if tr.AccessToken == "" || tr.RefreshToken == "" {
		return Tokens{}, errors.New("Missing tokens in refresh response")
	}
	return tr.tokens(s.opts.Now()), nil
}

// isNonRetryable reports whether err is a failure that will not succeed on
// retry: an OIDC error such as invalid_grant, or a missing refresh token or
// token pair. Transient errors (network, server) stay retryable.
func isNonRetryable(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, code := range nonRetryableOIDCCodes {
		if strings.Contains(msg, code) {
			return true
		}
	}
	for _, det := range deterministicFailures {
		if strings.Contains(msg, det) {
			return true
		}
	}
	return false
}

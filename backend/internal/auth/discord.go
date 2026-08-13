package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// Discord API endpoints.
const (
	discordAuthorizeURL = "https://discord.com/oauth2/authorize"
	discordTokenURL     = "https://discord.com/api/v10/oauth2/token"
	discordUserURL      = "https://discord.com/api/v10/users/@me"
	discordCDNURL       = "https://cdn.discordapp.com"
	discordScopes       = "identify email"
)

// Errors from the Discord flow.
var (
	// ErrInvalidState means the state parameter is missing, forged, or stale.
	ErrInvalidState = errors.New("auth: invalid oauth state")
	// ErrRedirectNotAllowed means the requested redirect target is not one of
	// the configured origins.
	ErrRedirectNotAllowed = errors.New("auth: redirect target is not allowed")
	// ErrProviderRejected means Discord refused the exchange.
	ErrProviderRejected = errors.New("auth: identity provider rejected the request")
)

// stateTTL bounds how long a started sign-in can sit before it must be
// completed.
const stateTTL = 10 * time.Minute

// DiscordProvider talks to Discord's OAuth2 endpoints.
type DiscordProvider struct {
	clientID      string
	clientSecret  string
	redirectURL   string
	stateSecret   []byte
	allowedOrigin map[string]bool
	tokenURL      string
	userURL       string
	client        *http.Client
	now           func() time.Time
}

// DiscordConfig configures a DiscordProvider.
type DiscordConfig struct {
	ClientID     string
	ClientSecret string
	// RedirectURL is this service's callback, registered with Discord.
	RedirectURL string
	// StateSecret signs the state parameter.
	StateSecret []byte
	// AllowedRedirectOrigins are the origins a caller may ask to be sent back
	// to once sign-in completes. Anything else is refused, so the flow cannot
	// be used as an open redirect.
	AllowedRedirectOrigins []string
	Client                 *http.Client
	Now                    func() time.Time
	// TokenURL and UserURL override Discord's endpoints. They exist so the
	// flow can be driven against a stub in tests; leave them empty otherwise.
	TokenURL string
	UserURL  string
}

// NewDiscordProvider validates cfg and returns a provider.
func NewDiscordProvider(cfg DiscordConfig) (*DiscordProvider, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" || cfg.RedirectURL == "" {
		return nil, errors.New("auth: discord needs a client id, secret, and redirect url")
	}
	if len(cfg.StateSecret) < 32 {
		return nil, errors.New("auth: discord state secret must be at least 32 bytes")
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: 10 * time.Second}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = discordTokenURL
	}
	if cfg.UserURL == "" {
		cfg.UserURL = discordUserURL
	}

	allowed := make(map[string]bool, len(cfg.AllowedRedirectOrigins))
	for _, origin := range cfg.AllowedRedirectOrigins {
		allowed[strings.TrimSuffix(origin, "/")] = true
	}

	return &DiscordProvider{
		clientID:      cfg.ClientID,
		clientSecret:  cfg.ClientSecret,
		redirectURL:   cfg.RedirectURL,
		stateSecret:   cfg.StateSecret,
		allowedOrigin: allowed,
		tokenURL:      cfg.TokenURL,
		userURL:       cfg.UserURL,
		client:        cfg.Client,
		now:           cfg.Now,
	}, nil
}

// oauthState is the payload carried in the state parameter. It is signed, not
// encrypted: it holds nothing secret, and the signature is what makes the
// round trip tamper-evident.
type oauthState struct {
	Nonce       string `json:"n"`
	RedirectURI string `json:"r,omitempty"`
	ExpiresAt   int64  `json:"e"`
}

// AuthorizeURL returns the Discord URL to send the browser to, along with the
// signed state that must come back with the callback.
func (p *DiscordProvider) AuthorizeURL(redirectURI string) (string, string, error) {
	if redirectURI != "" && !p.redirectAllowed(redirectURI) {
		return "", "", ErrRedirectNotAllowed
	}

	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", "", fmt.Errorf("auth: read state nonce: %w", err)
	}

	state, err := p.signState(oauthState{
		Nonce:       base64.RawURLEncoding.EncodeToString(nonce),
		RedirectURI: redirectURI,
		ExpiresAt:   p.now().Add(stateTTL).Unix(),
	})
	if err != nil {
		return "", "", err
	}

	query := url.Values{
		"client_id":     {p.clientID},
		"redirect_uri":  {p.redirectURL},
		"response_type": {"code"},
		"scope":         {discordScopes},
		"state":         {state},
	}
	return discordAuthorizeURL + "?" + query.Encode(), state, nil
}

// VerifyState checks a state parameter and returns the redirect target it
// carried.
func (p *DiscordProvider) VerifyState(state string) (string, error) {
	payload, signature, found := strings.Cut(state, ".")
	if !found {
		return "", ErrInvalidState
	}

	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", ErrInvalidState
	}
	want, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return "", ErrInvalidState
	}
	if subtle.ConstantTimeCompare(want, p.sign(raw)) != 1 {
		return "", ErrInvalidState
	}

	var decoded oauthState
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return "", ErrInvalidState
	}
	if p.now().After(time.Unix(decoded.ExpiresAt, 0)) {
		return "", ErrInvalidState
	}
	// The signature proves we issued it, but the allowlist may have shrunk
	// since; check again rather than trusting a ten-minute-old decision.
	if decoded.RedirectURI != "" && !p.redirectAllowed(decoded.RedirectURI) {
		return "", ErrRedirectNotAllowed
	}
	return decoded.RedirectURI, nil
}

// DiscordUser is the subset of Discord's user object the service uses.
type DiscordUser struct {
	ID            string  `json:"id"`
	Username      string  `json:"username"`
	GlobalName    *string `json:"global_name"`
	Avatar        *string `json:"avatar"`
	Email         *string `json:"email"`
	EmailVerified bool    `json:"verified"`
}

// DisplayName is the name to show, preferring the account's display name over
// the handle.
func (u DiscordUser) DisplayName() string {
	if u.GlobalName != nil && *u.GlobalName != "" {
		return *u.GlobalName
	}
	return u.Username
}

// AvatarURL returns the CDN URL of the user's avatar, if they have one.
func (u DiscordUser) AvatarURL() *string {
	if u.Avatar == nil || *u.Avatar == "" {
		return nil
	}
	ext := "png"
	if strings.HasPrefix(*u.Avatar, "a_") {
		ext = "gif"
	}
	url := fmt.Sprintf("%s/avatars/%s/%s.%s", discordCDNURL, u.ID, *u.Avatar, ext)
	return &url
}

// Exchange trades an authorization code for a Discord access token.
func (p *DiscordProvider) Exchange(ctx context.Context, code string) (string, error) {
	form := url.Values{
		"client_id":     {p.clientID},
		"client_secret": {p.clientSecret},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {p.redirectURL},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.tokenURL,
		strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("auth: build token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	var body struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		Scope       string `json:"scope"`
	}
	if err := p.do(req, &body); err != nil {
		return "", err
	}
	if body.AccessToken == "" {
		return "", ErrProviderRejected
	}
	return body.AccessToken, nil
}

// FetchUser reads the Discord account behind an access token.
func (p *DiscordProvider) FetchUser(ctx context.Context, accessToken string) (*DiscordUser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.userURL, nil)
	if err != nil {
		return nil, fmt.Errorf("auth: build user request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	var user DiscordUser
	if err := p.do(req, &user); err != nil {
		return nil, err
	}
	if user.ID == "" {
		return nil, ErrProviderRejected
	}
	return &user, nil
}

func (p *DiscordProvider) do(req *http.Request, out any) error {
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("auth: call discord: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	// Cap the read: a provider response is small, and an unbounded read here
	// would be a memory hazard driven by a third party.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("auth: read discord response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: status %d", ErrProviderRejected, resp.StatusCode)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("auth: decode discord response: %w", err)
	}
	return nil
}

func (p *DiscordProvider) signState(state oauthState) (string, error) {
	raw, err := json.Marshal(state)
	if err != nil {
		return "", fmt.Errorf("auth: encode state: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw) + "." +
		base64.RawURLEncoding.EncodeToString(p.sign(raw)), nil
}

func (p *DiscordProvider) sign(payload []byte) []byte {
	mac := hmac.New(sha256.New, p.stateSecret)
	mac.Write(payload)
	return mac.Sum(nil)
}

func (p *DiscordProvider) redirectAllowed(redirectURI string) bool {
	parsed, err := url.Parse(redirectURI)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return false
	}
	return p.allowedOrigin[parsed.Scheme+"://"+parsed.Host]
}

// StartDiscordSignIn begins the Discord flow.
func (s *Service) StartDiscordSignIn(redirectURI string) (authorizeURL, state string, err error) {
	if s.discord == nil {
		return "", "", ErrProviderUnavailable
	}
	return s.discord.AuthorizeURL(redirectURI)
}

// CompleteDiscordSignIn finishes the Discord flow and signs the user in,
// creating the account if this is their first visit.
func (s *Service) CompleteDiscordSignIn(ctx context.Context, code, state string, userAgent *string) (*store.User, *TokenPair, error) {
	if s.discord == nil {
		return nil, nil, ErrProviderUnavailable
	}
	if _, err := s.discord.VerifyState(state); err != nil {
		return nil, nil, err
	}

	providerToken, err := s.discord.Exchange(ctx, code)
	if err != nil {
		return nil, nil, err
	}
	profile, err := s.discord.FetchUser(ctx, providerToken)
	if err != nil {
		return nil, nil, err
	}

	user, err := s.resolveDiscordUser(ctx, profile)
	if err != nil {
		return nil, nil, err
	}

	tokens, err := s.issueTokens(ctx, user, userAgent)
	if err != nil {
		return nil, nil, err
	}
	return user, tokens, nil
}

// resolveDiscordUser finds or creates the account behind a Discord profile.
func (s *Service) resolveDiscordUser(ctx context.Context, profile *DiscordUser) (*store.User, error) {
	// An email is only trusted when Discord says it is verified. An unverified
	// address must never match or claim an existing account.
	var email *string
	if profile.Email != nil && profile.EmailVerified {
		if normalized, err := normalizeEmail(*profile.Email); err == nil {
			email = &normalized
		}
	}

	user, err := s.store.UserByIdentity(ctx, store.ProviderDiscord, profile.ID)
	switch {
	case err == nil:
		// Known account: refresh the profile Discord owns.
		displayName := profile.DisplayName()
		updated, err := s.store.UpdateUser(ctx, user.ID, store.UserUpdate{
			DisplayName: &displayName,
			AvatarURL:   profile.AvatarURL(),
		})
		if err != nil {
			s.logger.WarnContext(ctx, "refreshing discord profile failed", "user_id", user.ID, "error", err)
			return user, nil
		}
		return updated, nil
	case !errors.Is(err, store.ErrNotFound):
		return nil, err
	}

	// First sign-in with this Discord account. If the verified email already
	// has an account, link the two rather than creating a duplicate.
	if email != nil {
		existing, err := s.store.UserByEmail(ctx, *email)
		switch {
		case err == nil:
			link := store.Identity{
				UserID:         existing.ID,
				Provider:       store.ProviderDiscord,
				ProviderUserID: profile.ID,
			}
			if err := s.store.LinkIdentity(ctx, link); err != nil {
				if errors.Is(err, store.ErrIdentityTaken) {
					return nil, ErrIdentityClaimed
				}
				return nil, err
			}
			s.logger.InfoContext(ctx, "linked discord identity to existing account", "user_id", existing.ID)
			return existing, nil
		case !errors.Is(err, store.ErrNotFound):
			return nil, err
		}
	}

	created, err := s.store.CreateUser(ctx, store.NewUser{
		Email:       email,
		DisplayName: profile.DisplayName(),
		AvatarURL:   profile.AvatarURL(),
		Identity: &store.Identity{
			Provider:       store.ProviderDiscord,
			ProviderUserID: profile.ID,
		},
	})
	if errors.Is(err, store.ErrIdentityTaken) {
		return nil, ErrIdentityClaimed
	}
	if errors.Is(err, store.ErrEmailTaken) {
		// Lost a race with another sign-up on the same address.
		return nil, ErrEmailTaken
	}
	if err != nil {
		return nil, err
	}
	return created, nil
}

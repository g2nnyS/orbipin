// Package appleid authenticates native Sign in with Apple proofs. The verified
// subject is the only account identifier. Email and device names are not IDs.
package appleid

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const issuer = "https://appleid.apple.com"

var ErrProof = errors.New("invalid Sign in with Apple proof")
var ErrUnavailable = errors.New("Apple identity service unavailable")

type Proof struct {
	IdentityToken     string `json:"identityToken"`
	AuthorizationCode string `json:"authorizationCode"`
	Nonce             string `json:"nonce"`
}

type Identity struct{ Subject, ClientID string }

type Verifier struct {
	client            *http.Client
	audiences         []string
	mu                sync.Mutex
	keys              map[string]*rsa.PublicKey
	loaded, attempted time.Time
}

func New(audiences ...string) *Verifier {
	return &Verifier{client: &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, audiences: audiences}
}

type claims struct {
	jwt.RegisteredClaims
	Nonce    string `json:"nonce"`
	CodeHash string `json:"c_hash"`
}

// Verify is called only after consuming a server-issued single-use challenge.
func (v *Verifier) Verify(ctx context.Context, p Proof) (Identity, error) {
	if len(v.audiences) == 0 || p.IdentityToken == "" || len(p.IdentityToken) > 16384 || p.Nonce == "" || p.AuthorizationCode == "" || len(p.AuthorizationCode) > 4096 {
		return Identity{}, ErrProof
	}
	var c claims
	tok, err := jwt.ParseWithClaims(p.IdentityToken, &c, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" || len(kid) > 128 {
			return nil, ErrProof
		}
		return v.key(ctx, kid)
	}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(issuer), jwt.WithAudience(v.audiences...), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithLeeway(15*time.Second))
	if errors.Is(err, ErrUnavailable) {
		return Identity{}, ErrUnavailable
	}
	if err != nil || !tok.Valid || len(c.Audience) != 1 || c.Subject == "" || len(c.Subject) > 255 || c.Nonce != p.Nonce || c.IssuedAt == nil || time.Since(c.IssuedAt.Time) > 6*time.Minute {
		return Identity{}, ErrProof
	}
	if c.CodeHash != "" {
		sum := sha256.Sum256([]byte(p.AuthorizationCode))
		if base64.RawURLEncoding.EncodeToString(sum[:16]) != c.CodeHash {
			return Identity{}, ErrProof
		}
	}
	return Identity{c.Subject, c.Audience[0]}, nil
}

func (v *Verifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if k := v.keys[kid]; k != nil && time.Since(v.loaded) < 6*time.Hour {
		return k, nil
	}
	// Unknown key IDs must not cause an outbound request per login attempt.
	if time.Since(v.attempted) < 30*time.Second {
		if len(v.keys) == 0 || time.Since(v.loaded) >= 6*time.Hour {
			return nil, ErrUnavailable
		}
		return nil, ErrProof
	}
	v.attempted = time.Now()
	req, _ := http.NewRequestWithContext(ctx, "GET", issuer+"/auth/keys", nil)
	resp, err := v.client.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer resp.Body.Close()
	var jwks struct {
		Keys []struct{ Kid, Alg, Kty, Use, N, E string }
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&jwks) != nil {
		return nil, ErrUnavailable
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range jwks.Keys {
		if k.Kty != "RSA" || k.Alg != "RS256" || k.Use != "sig" || k.Kid == "" {
			continue
		}
		n, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil || len(n) < 256 || len(n) > 1024 {
			continue
		}
		e, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil || len(e) > 4 {
			continue
		}
		exp := int(new(big.Int).SetBytes(e).Int64())
		if exp >= 3 && exp%2 == 1 {
			keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: exp}
		}
	}
	if len(keys) == 0 {
		return nil, ErrUnavailable
	}
	v.keys, v.loaded = keys, time.Now()
	if keys[kid] == nil {
		return nil, ErrProof
	}
	return keys[kid], nil
}

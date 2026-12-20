package appleid

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Revoker exchanges a fresh authorization code during account deletion. No
// Apple refresh token or signing key needs to be stored in the account table.
type Revoker struct {
	verifier    *Verifier
	team, keyID string
	key         *ecdsa.PrivateKey
}

func (v *Verifier) NewRevoker(team, keyID, path string) (*Revoker, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if team == "" || keyID == "" || block == nil {
		return nil, errors.New("incomplete Apple revocation configuration")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := k.(*ecdsa.PrivateKey)
	if err != nil || !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("invalid Apple signing key")
	}
	return &Revoker{v, team, keyID, key}, nil
}

func (r *Revoker) Revoke(ctx context.Context, id Identity, p Proof) error {
	now := time.Now()
	t := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{"iss": r.team, "aud": issuer, "sub": id.ClientID, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix()})
	t.Header["kid"] = r.keyID
	secret, err := t.SignedString(r.key)
	if err != nil {
		return err
	}
	post := func(path string, form url.Values, dest any) error {
		form.Set("client_id", id.ClientID)
		form.Set("client_secret", secret)
		req, err := http.NewRequestWithContext(ctx, "POST", issuer+"/auth/"+path, strings.NewReader(form.Encode()))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := r.verifier.client.Do(req)
		if err != nil {
			return ErrUnavailable
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return ErrUnavailable
		}
		if dest != nil {
			return json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(dest)
		}
		return nil
	}
	var tokens struct {
		Refresh string `json:"refresh_token"`
		ID      string `json:"id_token"`
	}
	if err := post("token", url.Values{"code": {p.AuthorizationCode}, "grant_type": {"authorization_code"}}, &tokens); err != nil {
		return err
	}
	p.IdentityToken = tokens.ID
	confirmed, err := r.verifier.Verify(ctx, p)
	if err != nil || confirmed != id || tokens.Refresh == "" {
		return ErrProof
	}
	return post("revoke", url.Values{"token": {tokens.Refresh}, "token_type_hint": {"refresh_token"}}, nil)
}

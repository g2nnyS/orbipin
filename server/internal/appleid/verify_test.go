package appleid

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVerifyAppleIdentity(t *testing.T) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	v := New("com.orbipin.app", "com.orbipin.mac")
	calls := 0
	v.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != issuer+"/auth/keys" {
			t.Fatal("unexpected endpoint")
		}
		jwks := fmt.Sprintf(`{"keys":[{"kid":"A","kty":"RSA","alg":"RS256","use":"sig","n":"%s","e":"AQAB"}]}`, base64.RawURLEncoding.EncodeToString(k.N.Bytes()))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(jwks))}, nil
	})
	now := time.Now().Unix()
	sum := sha256.Sum256([]byte("proof"))
	for _, tt := range []struct {
		field string
		value any
		valid bool
	}{
		{"aud", "com.orbipin.app", true}, {"aud", "com.orbipin.mac", true}, {"aud", "other", false}, {"iss", "other", false}, {"exp", now - 100, false}, {"exp", nil, false}, {"iat", now - 600, false}, {"sub", "", false}, {"nonce", "other", false}, {"c_hash", "unknown", false}, {"aud", []string{"another", "com.orbipin.app"}, false},
	} {
		claims := jwt.MapClaims{"iss": issuer, "aud": "com.orbipin.app", "exp": now + 600, "iat": now, "sub": "user", "nonce": "challenge", "c_hash": base64.RawURLEncoding.EncodeToString(sum[:16])}
		claims[tt.field] = tt.value
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		token.Header["kid"] = "A"
		raw, err := token.SignedString(k)
		if err != nil {
			t.Fatal(err)
		}
		proof := Proof{raw, "proof", "challenge"}
		id, err := v.Verify(context.Background(), proof)
		if (err == nil) != tt.valid || tt.valid && id.Subject != "user" {
			t.Errorf("%s: %v", tt.field, err)
		}
		proof.IdentityToken = raw + "bad"
		if _, err = v.Verify(context.Background(), proof); err == nil {
			t.Fatal("invalid signature")
		}
	}
	if calls != 1 {
		t.Fatal("expected cached JWKS")
	}
}

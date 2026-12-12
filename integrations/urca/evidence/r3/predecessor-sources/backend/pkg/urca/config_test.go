package urca

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestConfig_Token_PreservesOriginalHumanAndNarrowedScope(t *testing.T) {
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	b := &Binding{Key: key, Config: Config{Kid: "key-u5", Claims: Object{"iss": "urn:issuer:u5", "aud": "urn:domain:u5", "sub": "pentagi:test:user:7", "grant_ref": "grant-1", "grant_revision": "4", "scope": Object{"project_ref": "project-41", "rights": Object{"observe_runtime_status": true}}}}}
	signed, e := b.Token()
	if e != nil {
		t.Fatal(e)
	}
	parsed, e := jwt.Parse(signed, func(*jwt.Token) (any, error) { return &key.PublicKey, nil }, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer("urn:issuer:u5"), jwt.WithAudience("urn:domain:u5"))
	if e != nil {
		t.Fatal(e)
	}
	claims := parsed.Claims.(jwt.MapClaims)
	if claims["sub"] != "pentagi:test:user:7" || claims["act"] != nil || claims["grant_revision"] != "4" || parsed.Header["kid"] != "key-u5" || object(claims["scope"])["project_ref"] != "project-41" {
		t.Fatalf("origin or scope changed: %+v", claims)
	}
	expiry, _ := claims.GetExpirationTime()
	if expiry == nil || time.Until(expiry.Time) < 175*time.Second || time.Until(expiry.Time) > 181*time.Second {
		t.Fatal("token lifetime exceeds the narrow issuance window")
	}
}
func TestConfig_LoadBinding_RejectsUnapprovedRoleAndPrivateInputs(t *testing.T) {
	for _, mode := range []string{"public", "symlink", "role", "unknown", "null claims", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "host.json")
			raw := `{"version":1,"role":"pentester","owner":{"tenant":"test","user":7,"flow":41},"allow_model_results":true}`
			switch mode {
			case "unknown":
				raw = `{"endpoint":"http://other/"}`
			case "null claims":
				raw = `{"version":1,"role":"assistant","claims":null}`
			case "duplicate":
				raw = `{"role":"assistant","role":"pentester"}`
			}
			os.WriteFile(path, []byte(raw), 0600)
			if mode == "public" {
				os.Chmod(path, 0644)
			}
			if mode == "symlink" {
				link := filepath.Join(root, "link")
				os.Symlink(path, link)
				path = link
			}
			b, e := LoadBinding(context.Background(), path)
			if b != nil {
				b.Close()
			}
			if !errors.Is(e, ErrDenied) {
				t.Fatalf("unapproved input accepted: %v", e)
			}
		})
	}
}

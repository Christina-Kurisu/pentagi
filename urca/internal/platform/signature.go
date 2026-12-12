package platform

import (
	"crypto/rsa"
	"fmt"

	"github.com/golang-jwt/jwt/v5"
)

func VerifySignature(token string, key *rsa.PublicKey) error {
	parsed, e := jwt.NewParser(jwt.WithValidMethods([]string{"RS256"}), jwt.WithoutClaimsValidation(), jwt.WithJSONNumber()).Parse(token, func(_ *jwt.Token) (any, error) { return key, nil })
	if e != nil || !parsed.Valid {
		return fmt.Errorf("not_authorized")
	}
	return nil
}

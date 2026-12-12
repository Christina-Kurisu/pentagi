package application

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"urca/internal/domain"
	"urca/internal/ports"
)

type Principal struct {
	Claims domain.Object
	Kid    string
}

func (p Principal) Origin() domain.Object {
	return domain.Object{"issuer": p.Claims["iss"], "subject": p.Claims["sub"]}
}
func record(tx ports.Tx, kind, key string) (domain.Object, error) {
	row, e := tx.Get(kind, key)
	if e != nil {
		return nil, e
	}
	if row == nil {
		return nil, fmt.Errorf("not_authorized")
	}
	return domain.Map(row, "record"), nil
}
func deny(ok bool) error {
	if !ok {
		return fmt.Errorf("not_authorized")
	}
	return nil
}

func PublicKey(key domain.Object) (*rsa.PublicKey, error) {
	jwk := domain.Map(key, "jwk")
	if domain.Text(key, "kid") != domain.Text(jwk, "kid") {
		return nil, fmt.Errorf("invalid_request")
	}
	b, e := base64.RawURLEncoding.DecodeString(domain.Text(jwk, "n"))
	if e != nil || len(b) == 0 || b[0] == 0 || base64.RawURLEncoding.EncodeToString(b) != domain.Text(jwk, "n") || domain.Text(jwk, "e") != "AQAB" {
		return nil, fmt.Errorf("invalid_request")
	}
	n := new(big.Int).SetBytes(b)
	if n.BitLen() < 2048 || n.BitLen() > 8192 || n.Bit(0) != 1 {
		return nil, fmt.Errorf("invalid_request")
	}
	return &rsa.PublicKey{N: n, E: 65537}, nil
}

func (a *App) Authenticate(tx ports.Tx, token string) (Principal, error) {
	if len(token) > 8192 {
		return Principal{}, fmt.Errorf("not_authorized")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Principal{}, fmt.Errorf("not_authorized")
	}
	decoded := make([][]byte, 3)
	for i, part := range parts {
		b, e := base64.RawURLEncoding.DecodeString(part)
		if e != nil || len(b) == 0 || base64.RawURLEncoding.EncodeToString(b) != part {
			return Principal{}, fmt.Errorf("not_authorized")
		}
		decoded[i] = b
	}
	h, e := domain.Decode(decoded[0])
	if e != nil || a.Validator.Valid("authority", "TokenProtectedHeader", h) != nil {
		return Principal{}, fmt.Errorf("not_authorized")
	}
	c, e := domain.Decode(decoded[1])
	if e != nil || a.Validator.Valid("authority", "TokenClaims", c) != nil {
		return Principal{}, fmt.Errorf("not_authorized")
	}
	p := Principal{Claims: c, Kid: domain.Text(h, "kid")}
	key, e := record(tx, "public_key", p.Kid)
	if e != nil {
		return Principal{}, e
	}
	public, e := PublicKey(key)
	if e != nil {
		return Principal{}, e
	}
	if a.Signature == nil || a.Signature(token, public) != nil {
		return Principal{}, fmt.Errorf("not_authorized")
	}

	if e = a.current(tx, p); e != nil {
		return Principal{}, e
	}
	return p, nil
}

func (a *App) current(tx ports.Tx, p Principal) error {
	c := p.Claims
	issuer := "urn:urca:authority:" + a.Installation
	if e := deny(domain.Text(c, "iss") == issuer && domain.Text(c, "aud") == "urn:urca:research-domain:"+a.Installation && domain.Text(c, "installation_ref") == a.Installation); e != nil {
		return e
	}
	now := a.Now().Unix()
	watermark, e := tx.Get("clock", "authority")
	if e != nil {
		return e
	}
	if watermark != nil && now < domain.Number(watermark, "seconds", 0) {
		return fmt.Errorf("not_authorized")
	}
	if e = tx.Put("clock", "authority", domain.Object{"seconds": json.Number(strconv.FormatInt(now, 10))}); e != nil {
		return e
	}
	iat, nbf, exp := domain.Number(c, "iat", -1), domain.Number(c, "nbf", -1), domain.Number(c, "exp", -1)
	if e := deny(iat <= nbf && nbf < exp && exp-iat > 0 && exp-iat <= 300 && iat <= now && nbf <= now && now < exp); e != nil {
		return e
	}
	key, e := record(tx, "public_key", p.Kid)
	if e != nil {
		return e
	}
	principal, e := record(tx, "principal", domain.Text(c, "sub"))
	if e != nil {
		return e
	}
	grant, e := record(tx, "grant", domain.Text(c, "grant_ref"))
	if e != nil {
		return e
	}
	for _, r := range []domain.Object{key, principal, grant} {
		if domain.Text(r, "installation_ref") != a.Installation || domain.Text(r, "iss") != issuer || domain.Text(r, "state") != "active" {
			return fmt.Errorf("not_authorized")
		}
	}
	if domain.Text(principal, "sub") != domain.Text(c, "sub") || principal["principal_revision"] != c["principal_revision"] || domain.Text(grant, "sub") != domain.Text(c, "sub") || grant["grant_revision"] != c["grant_revision"] {
		return fmt.Errorf("not_authorized")
	}
	if revoked, e := tx.Get("revoked_token", domain.Text(c, "jti")); e != nil {
		return e
	} else if revoked != nil {
		return fmt.Errorf("not_authorized")
	}
	scope, current := domain.Map(c, "scope"), domain.Map(grant, "scope")
	if scope["project_ref"] != current["project_ref"] || scope["operator_sink_ref"] != current["operator_sink_ref"] {
		return fmt.Errorf("not_authorized")
	}
	for _, kind := range []string{"rights", "effects"} {
		for name, allowed := range domain.Map(scope, kind) {
			if allowed == true && domain.Map(current, kind)[name] != true {
				return fmt.Errorf("not_authorized")
			}
		}
	}
	if current["record_scope"] == "subject_records" && scope["record_scope"] != "subject_records" || current["record_ref"] != nil && scope["record_ref"] != current["record_ref"] {
		return fmt.Errorf("not_authorized")
	}
	return nil
}

func (a *App) permit(tx ports.Tx, p Principal, right, project string, op domain.Object) error {
	if e := a.current(tx, p); e != nil {
		return e
	}
	scope := domain.Map(p.Claims, "scope")
	if domain.Text(scope, "project_ref") != project || domain.Map(scope, "rights")[right] != true {
		return fmt.Errorf("not_authorized")
	}
	grant, e := record(tx, "grant", domain.Text(p.Claims, "grant_ref"))
	if e != nil {
		return e
	}
	if op != nil {
		for _, s := range []domain.Object{scope, domain.Map(grant, "scope")} {
			if pin := s["record_ref"]; pin != nil && pin != op["operation_ref"] && pin != op["evidence_ref"] {
				return fmt.Errorf("not_found")
			}
			if s["record_scope"] == "subject_records" && !domain.Equal(op["origin"], p.Origin()) {
				return fmt.Errorf("not_found")
			}
		}
	}
	return nil
}

func defaultClock() time.Time { return time.Now() }

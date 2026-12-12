package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type claims struct {
	jwt.RegisteredClaims
	Project string   `json:"project_ref"`
	Context string   `json:"context_revision"`
	Grant   string   `json:"grant_revision"`
	Effects []string `json:"effects"`
}

type material struct {
	PrivatePEM string            `json:"private_pem"`
	Tokens     map[string]string `json:"tokens"`
}

func fingerprint(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

func generateMaterial() (material, any, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return material{}, nil, err
	}
	m := material{PrivatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})), Tokens: map[string]string{}}
	for _, alias := range []string{"alice", "bob", "alice-grant2", "alice-context2", "wrong-audience", "wrong-issuer", "expired", "future", "missing-exp", "wrong-project", "read-only", "forged-signature"} {
		sub, project := "alice", "project-a"
		if alias == "bob" {
			sub, project = "bob", "project-b"
		}
		c := claims{RegisteredClaims: jwt.RegisteredClaims{Issuer: "https://urca.invalid/issuer", Subject: sub, Audience: jwt.ClaimStrings{"urn:urca:fixture"}, ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)), NotBefore: jwt.NewNumericDate(time.Now().Add(-time.Minute))}, Project: project, Context: "1", Grant: "1", Effects: []string{"observe_target", "read_retained_evidence", "manage_operations"}}
		switch alias {
		case "alice-grant2":
			c.Grant = "2"
		case "alice-context2":
			c.Grant, c.Context = "2", "2"
		case "wrong-audience":
			c.Audience = jwt.ClaimStrings{"urn:other:service"}
		case "wrong-issuer":
			c.Issuer = "https://other.invalid/issuer"
		case "expired":
			c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
		case "future":
			c.NotBefore = jwt.NewNumericDate(time.Now().Add(time.Hour))
		case "missing-exp":
			c.ExpiresAt = nil
		case "wrong-project":
			c.Project = "project-b"
		case "read-only":
			c.Effects = []string{"read_retained_evidence"}
		}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
		token.Header["kid"] = "urca-fixture-key"
		m.Tokens[alias], err = token.SignedString(key)
		if err != nil {
			return material{}, nil, err
		}
		if alias == "forged-signature" {
			other, e := rsa.GenerateKey(rand.Reader, 2048)
			if e != nil {
				return material{}, nil, e
			}
			m.Tokens[alias], err = token.SignedString(other)
			if err != nil {
				return material{}, nil, err
			}
		}
	}
	public := map[string]any{"keys": []any{map[string]any{"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "urca-fixture-key", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}}
	return m, public, nil
}

func (m material) key() (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(m.PrivatePEM))
	if block == nil {
		return nil, fmt.Errorf("private key unavailable")
	}
	return x509.ParsePKCS1PrivateKey(block.Bytes)
}

func setup(work string) error {
	if err := os.MkdirAll(filepath.Join(work, "config"), 0700); err != nil {
		return err
	}
	m, public, err := generateMaterial()
	if err != nil {
		return err
	}
	if err := save(filepath.Join(work, "private.json"), m); err != nil {
		return err
	}
	return save(filepath.Join(work, "config/jwks.json"), public)
}

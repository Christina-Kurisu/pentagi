package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"urca/internal/domain"
	"urca/internal/platform"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "urcactl: command_failed")
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) < 2 {
		return fmt.Errorf("command_required")
	}
	command := os.Args[1]
	set := flag.NewFlagSet(command, flag.ContinueOnError)
	socket := set.String("socket", "", "private management socket")
	keyfile := set.String("key", "", "operator private key file")
	kid := set.String("kid", "", "provisioned key identifier")
	if e := set.Parse(os.Args[2:]); e != nil {
		return e
	}
	if command == "key-generate" {
		if *keyfile == "" {
			return fmt.Errorf("key_required")
		}
		key, e := rsa.GenerateKey(rand.Reader, 2048)
		if e != nil {
			return e
		}
		f, e := os.OpenFile(*keyfile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		defer f.Close()
		if e = pem.Encode(f, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}); e != nil {
			return e
		}
		return f.Sync()
	}
	input, e := io.ReadAll(io.LimitReader(os.Stdin, 16385))
	if e != nil || len(input) > 16384 {
		return fmt.Errorf("invalid_request")
	}
	request, e := domain.Decode(input)
	if e != nil {
		return e
	}
	if command == "token-issue" {
		info, e := os.Lstat(*keyfile)
		if e != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
			return fmt.Errorf("private_key_required")
		}
		raw, e := os.ReadFile(*keyfile)
		if e != nil {
			return e
		}
		block, _ := pem.Decode(raw)
		if block == nil {
			return fmt.Errorf("private_key_required")
		}
		key, e := x509.ParsePKCS1PrivateKey(block.Bytes)
		if e != nil {
			return e
		}
		schemas, e := platform.NewSchemas()
		if e != nil {
			return e
		}
		if e = schemas.Valid("authority", "TokenClaims", request); e != nil {
			return e
		}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims(request))
		token.Header["kid"] = *kid
		token.Header["typ"] = "JWT"
		signed, e := token.SignedString(key)
		if e != nil {
			return e
		}
		_, e = fmt.Fprintln(os.Stdout, signed)
		return e
	}
	if command != "manage" || *socket == "" {
		return fmt.Errorf("unsupported_command")
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", *socket)
	}}}
	response, e := client.Post("http://unix/v1/commands", "application/json", bytes.NewReader(input))
	if e != nil {
		return e
	}
	defer response.Body.Close()
	b, e := io.ReadAll(io.LimitReader(response.Body, 65537))
	if e != nil || len(b) > 65536 {
		return fmt.Errorf("invalid_reply")
	}
	var output any
	if json.Unmarshal(b, &output) != nil {
		return fmt.Errorf("invalid_reply")
	}
	_, e = os.Stdout.Write(append(b, '\n'))
	return e
}

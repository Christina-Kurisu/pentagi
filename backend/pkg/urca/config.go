package urca

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"pentagi/pkg/providers/localmodel"
	"reflect"
	"slices"
)

type Binding struct {
	model         *localmodel.Binding
	Config        Config
	Revision      string
	Key           *rsa.PrivateKey
	snapshots     map[string]string
	ModelRevision string
	ModelName     string
}

func private(path string, limit int64) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, ErrDenied
	}
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, ErrDenied
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, ErrDenied
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != uint32(os.Getuid()) || owner.Nlink != 1 {
		return nil, ErrDenied
	}
	raw, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || len(raw) > int(limit) {
		return nil, ErrDenied
	}
	return raw, nil
}
func decode(raw []byte, target any) error {
	value, e := strict(raw, 65536)
	if e != nil {
		return ErrDenied
	}
	if _, ok := value.(map[string]any); !ok {
		return ErrDenied
	}
	if !exact(value, reflect.TypeOf(target)) {
		return ErrDenied
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	d.UseNumber()
	if d.Decode(target) != nil || d.Decode(new(any)) != io.EOF {
		return ErrDenied
	}
	return nil
}
func exact(value any, typ reflect.Type) bool {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return true
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return false
	}
	fields := map[string]reflect.Type{}
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		fields[strings.Split(field.Tag.Get("json"), ",")[0]] = field.Type
	}
	for key, v := range obj {
		field, ok := fields[key]
		if !ok || !exact(v, field) {
			return false
		}
	}
	return true
}
func DecodeRequest(raw []byte, target any) error { return decode(raw, target) }
func readConfig(path string, roots ...string) (Config, *rsa.PrivateKey, map[string]string, error) {
	raw, e := private(path, 32768)
	if e != nil {
		return Config{}, nil, nil, e
	}
	var c Config
	if decode(raw, &c) != nil {
		return Config{}, nil, nil, ErrDenied
	}
	if c.Version != 1 || c.Role != "assistant" || c.Owner.User <= 0 || c.Owner.Flow <= 0 || !c.AllowModelResults || c.ExpectedReturnedModel == "" || len(c.Claims) == 0 {
		if c.File != nil {
			return readFileConfig(path, raw, c, roots...)
		}
		return Config{}, nil, nil, ErrDenied
	}
	if c.File != nil {
		return Config{}, nil, nil, ErrDenied
	}
	u, e := url.Parse(c.Gateway)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "/mcp" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || u.ForceQuery || u.Opaque != "" {
		return Config{}, nil, nil, ErrDenied
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		absolute, e := filepath.Abs(root)
		if e != nil {
			return Config{}, nil, nil, ErrDenied
		}
		absolute, e = filepath.EvalSymlinks(absolute)
		if e != nil {
			return Config{}, nil, nil, ErrDenied
		}
		for _, selected := range []string{path, c.StateDirectory, c.ModelBindingFile, c.IssuerKeyFile} {
			resolved, e := filepath.EvalSymlinks(selected)
			if e != nil {
				return Config{}, nil, nil, ErrDenied
			}
			relative, e := filepath.Rel(absolute, resolved)
			if e != nil || relative == "." || relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				return Config{}, nil, nil, ErrDenied
			}
		}
	}
	keyBytes, e := private(c.IssuerKeyFile, 16384)
	if e != nil {
		return Config{}, nil, nil, e
	}
	block, _ := pem.Decode(keyBytes)
	if block == nil {
		return Config{}, nil, nil, ErrDenied
	}
	var key *rsa.PrivateKey
	parsed, e := x509.ParsePKCS8PrivateKey(block.Bytes)
	if e == nil {
		key, _ = parsed.(*rsa.PrivateKey)
	} else {
		key, _ = x509.ParsePKCS1PrivateKey(block.Bytes)
	}
	if key == nil || key.N.BitLen() < 2048 {
		return Config{}, nil, nil, ErrDenied
	}
	if text(c.Claims, "sub") != fmt.Sprintf("pentagi:%s:user:%d", c.Owner.Tenant, c.Owner.User) || c.Claims["act"] != nil || text(c.Claims, "sub") == "" || text(c.Claims, "iss") == "" || text(c.Claims, "aud") == "" || text(c.Claims, "grant_ref") == "" || text(c.Claims, "grant_revision") == "" {
		return Config{}, nil, nil, ErrDenied
	}
	scopeClaims := object(c.Claims["scope"])
	live := object(scopeClaims["live"])
	contextClaims := object(live["context"])
	if text(scopeClaims, "project_ref") == "" || text(contextClaims, "project_ref") != text(scopeClaims, "project_ref") || len(contextClaims) != 7 || text(scopeClaims, "operator_sink_ref") == "" {
		return Config{}, nil, nil, ErrDenied
	}
	for _, key := range []string{"project_ref", "target_ref", "execution_context_ref", "research_session_ref", "provider_binding_ref", "context_revision", "binding_revision"} {
		if text(contextClaims, key) == "" {
			return Config{}, nil, nil, ErrDenied
		}
	}
	return c, key, map[string]string{path: digest(raw), c.IssuerKeyFile: digest(keyBytes)}, nil
}
func LoadBinding(ctx context.Context, path string, roots ...string) (*Binding, error) {
	c, key, snapshots, e := readConfig(path, roots...)
	if e != nil {
		return nil, e
	}
	model, e := localmodel.LoadBinding(ctx, c.ModelBindingFile, roots...)
	if e != nil {
		return nil, e
	}
	scope := model.Scope()
	if scope.TenantID != c.Owner.Tenant || scope.UserID != c.Owner.User || scope.FlowID != c.Owner.Flow || scope.Provider != "custom" || !slices.Contains(model.Descriptor().AdvertisedModels, c.ExpectedReturnedModel) {
		model.Close()
		return nil, ErrDenied
	}
	binding := &Binding{model: model, Config: c, Key: key, ModelRevision: model.Revision(), ModelName: model.Descriptor().RequestedModel, snapshots: snapshots}
	raw, e := private(path, 32768)
	if e != nil {
		model.Close()
		return nil, e
	}
	binding.Revision = digest(encode([]any{"pentagi-urca-assistant-v1", raw, binding.ModelRevision}))
	return binding, nil
}
func HistoryConfig(path string, roots ...string) (Config, error) {
	c, _, _, e := readConfig(path, roots...)
	return c, e
}
func (b *Binding) Check(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if b.model != nil {
		if e := b.model.Check(ctx, b.model.Scope(), b.ModelRevision); e != nil {
			return ErrDenied
		}
	}
	for path, hash := range b.snapshots {
		raw, e := private(path, 32768)
		if e != nil || digest(raw) != hash {
			return ErrDenied
		}
	}
	return nil
}
func (b *Binding) Token() (string, error) {
	if b.Config.File != nil {
		raw, e := private(b.Config.File.CredentialFile, 4096)
		if e != nil {
			return "", ErrDenied
		}
		return strings.TrimSpace(string(raw)), nil
	}
	claims := Object{}
	for k, v := range b.Config.Claims {
		claims[k] = v
	}
	now := time.Now().Unix()
	claims["iat"] = now - 1
	claims["nbf"] = now - 1
	claims["exp"] = now + 180
	claims["jti"] = "host-" + reference()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims(claims))
	token.Header["kid"] = b.Config.Kid
	return token.SignedString(b.Key)
}

func (b *Binding) Close() {
	if b.model != nil {
		b.model.Close()
	}
}

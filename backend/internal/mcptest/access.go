package mcptest

import (
	"crypto/subtle"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

type AccessPrincipal struct {
	TenantID string
	UserID   int64
	FlowID   int64
}

type AccessCredential struct {
	Token     string
	Principal AccessPrincipal
}

// WorkspaceAccess is an opt-in synthetic HTTP profile. Token authenticates Owner;
// other registered credentials are known principals denied this fixed workspace.
type WorkspaceAccess struct {
	Owner            AccessPrincipal
	WorkspaceID      string
	InstanceID       string
	Generation       uint64
	OtherCredentials []AccessCredential
}

type workspaceAccess struct {
	config WorkspaceAccess
	token  string
}

var accessTenantPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

func compileWorkspaceAccess(config *WorkspaceAccess, token string, identity Identity) (*workspaceAccess, error) {
	if config == nil {
		return nil, nil
	}
	if !validAccessPrincipal(config.Owner) || config.WorkspaceID != identity.Workspace || config.InstanceID != identity.Instance || config.Generation == 0 || len(config.OtherCredentials) > 16 {
		return nil, ErrOptions
	}
	copy := *config
	copy.OtherCredentials = append([]AccessCredential(nil), config.OtherCredentials...)
	seen := map[string]bool{token: true}
	for _, credential := range copy.OtherCredentials {
		if credential.Token == "" || len(credential.Token) > 8192 || strings.IndexFunc(credential.Token, func(ch rune) bool { return ch < 0x21 || ch > 0x7e }) >= 0 || seen[credential.Token] || !validAccessPrincipal(credential.Principal) || credential.Principal == copy.Owner {
			return nil, ErrOptions
		}
		seen[credential.Token] = true
	}
	return &workspaceAccess{config: copy, token: token}, nil
}

func validAccessPrincipal(principal AccessPrincipal) bool {
	return principal.UserID > 0 && principal.FlowID > 0 && (principal.TenantID == "" || accessTenantPattern.MatchString(principal.TenantID))
}

func (a *workspaceAccess) authorize(request *http.Request) int {
	credential := request.Header.Get("Authorization")
	principal := a.config.Owner
	if subtle.ConstantTimeCompare([]byte(credential), []byte("Bearer "+a.token)) != 1 {
		known := false
		for _, alternative := range a.config.OtherCredentials {
			if subtle.ConstantTimeCompare([]byte(credential), []byte("Bearer "+alternative.Token)) == 1 {
				known, principal = true, alternative.Principal
			}
		}
		if !known {
			return http.StatusUnauthorized
		}
	}
	if principal != a.config.Owner {
		return http.StatusForbidden
	}
	for name, expected := range a.headers() {
		if request.Header.Get(name) != expected {
			return http.StatusForbidden
		}
	}
	return 0
}

func (a *workspaceAccess) acknowledge(headers http.Header) {
	headers.Set("X-Pentagi-Workspace-Profile", "fixed-owner-v1")
	for name, expected := range a.headers() {
		headers.Set(name, expected)
	}
}

func (a *workspaceAccess) headers() map[string]string {
	return map[string]string{
		"X-Pentagi-Tenant": a.config.Owner.TenantID, "X-Pentagi-User": strconv.FormatInt(a.config.Owner.UserID, 10),
		"X-Pentagi-Flow": strconv.FormatInt(a.config.Owner.FlowID, 10), "X-Pentagi-Workspace": a.config.WorkspaceID,
		"X-Pentagi-Instance": a.config.InstanceID, "X-Pentagi-Generation": strconv.FormatUint(a.config.Generation, 10),
	}
}

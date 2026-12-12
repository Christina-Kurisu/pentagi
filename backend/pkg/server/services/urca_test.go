package services

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"pentagi/pkg/config"
	"pentagi/pkg/database"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"pentagi/pkg/controller"
	"pentagi/pkg/urca"
)

func TestURCA_Status_RequiresOwnedAuthenticatedFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name        string
		uid         uint64
		permissions []string
		foreign     bool
		code        int
	}{{"owner", 7, []string{"flows.view"}, false, 200}, {"no identity", 0, []string{"flows.view"}, false, 401}, {"no privilege", 7, nil, false, 403}, {"foreign row", 7, []string{"flows.view"}, true, 404}} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &URCAService{q: &mcpServiceDB{foreign: tc.foreign}, tenant: "test", assistant: &controller.URCAAssistant{}}
			router := gin.New()
			group := router.Group("")
			group.Use(func(c *gin.Context) { c.Set("uid", tc.uid); c.Set("prm", tc.permissions) })
			RegisterURCARoutes(group, svc)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("GET", "/flows/41/urca", nil))
			if w.Code != tc.code || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if tc.code == 200 && !strings.Contains(w.Body.String(), `"enabled":false`) {
				t.Fatal("disabled feature not represented")
			}
		})
	}
}
func TestURCA_Submit_ValidatesBodyAndSeparatesViewFromEdit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, body string
		view       bool
		code       int
	}{{"unknown", `{"endpoint":"forged"}`, false, 400}, {"duplicate", `{"key":"first","key":"second"}`, false, 400}, {"trailing", `{} {}`, false, 400}, {"view only", `{}`, true, 403}, {"strict input", `{"key":"turn-key","expected_revision":"1","message":"observe"}`, false, 403}} {
		t.Run(tc.name, func(t *testing.T) {
			runtime := urca.NewRuntime(nil, &urca.Binding{Config: urca.Config{Owner: urca.Owner{Tenant: "other", User: 8, Flow: 42}}}, nil, nil, func(context.Context, urca.Owner) error { return urca.ErrDenied })
			svc := &URCAService{q: &mcpServiceDB{}, tenant: "test", assistant: &controller.URCAAssistant{Runtime: runtime}}
			router := gin.New()
			group := router.Group("")
			group.Use(func(c *gin.Context) {
				c.Set("uid", uint64(7))
				permission := "flows.edit"
				if tc.view {
					permission = "flows.view"
				}
				c.Set("prm", []string{permission})
			})
			RegisterURCARoutes(group, svc)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("POST", "/flows/41/urca/conversations/conv/turns", strings.NewReader(tc.body)))
			if w.Code != tc.code {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
}

type manualDB struct{ database.Querier }

func (manualDB) GetUser(ctx context.Context, id int64) (database.GetUserRow, error) {
	return database.GetUserRow{Status: "active", Privileges: []string{"flows.view", "flows.edit"}}, ctx.Err()
}
func (manualDB) GetUserFlow(ctx context.Context, p database.GetUserFlowParams) (database.Flow, error) {
	return database.Flow{ID: 41, UserID: 7}, ctx.Err()
}

func TestURCA_ManualRun_BrowserRecoversOneConfirmedInspection(t *testing.T) {
	dir := os.Getenv("URCA_D5_FIXTURE")
	if dir == "" {
		t.Skip("requires the isolated browser fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 110*time.Second)
	defer cancel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	host := filepath.Join(root, "host")
	check(os.Mkdir(host, 0700))
	token := filepath.Join(root, "token")
	check(os.WriteFile(token, []byte(rand.Text()+rand.Text()), 0600))
	state := filepath.Join(root, "domain")
	count := filepath.Join(root, "count")
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	check(e)
	address := listener.Addr().String()
	check(listener.Close())
	configPath := filepath.Join(root, "manual.json")
	raw, e := json.Marshal(urca.ManualConfig{Version: 3, Role: "manual", Owner: urca.Owner{Tenant: "fixture", User: 7, Flow: 41}, StateDirectory: host, Gateway: "http://" + address + "/mcp", Readiness: "http://" + address + "/ready", File: &urca.FileSelection{Profile: "urca-file-analysis-v1", DomainOwner: "selected-operator", Context: urca.Object{"project_ref": "project-a", "artifact_ref": "fixture-a", "environment_ref": "vm-a", "provider_binding_ref": "binding-a", "binding_revision": "1"}, CredentialFile: token, ArtifactLabel: "fixture", ProviderLabel: "local fixture", Procedure: "FixtureProbe"}})
	check(e)
	check(os.WriteFile(configPath, raw, 0600))
	t.Setenv("URCA_MANUAL_CONFIG", configPath)
	t.Setenv("URCA_ASSISTANT_CONFIG", "")
	for _, phase := range []string{"live", "history"} {
		func() {
			cmd := exec.CommandContext(ctx, filepath.Join(dir, "fixture"), state, address, token, count)
			if phase == "history" {
				cmd = exec.CommandContext(ctx, filepath.Join(dir, "urcafile"), "--history-only", "--state", state, "--listen", address, "--token-file", token)
			}
			cmd.Stderr = os.Stderr
			check(cmd.Start())
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			defer func() {
				_ = cmd.Process.Signal(os.Interrupt)
				select {
				case err := <-done:
					check(err)
				case <-time.After(8 * time.Second):
					cmd.Process.Kill()
					t.Error("domain shutdown timed out")
				}
			}()
			deadline := time.After(8 * time.Second)
			for {
				conn, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
				if err == nil {
					conn.Close()
					break
				}
				select {
				case <-deadline:
					t.Fatal("domain startup timed out")
				case <-time.After(25 * time.Millisecond):
				}
			}
			service := NewURCAService(manualDB{}, &config.Config{TenantID: "fixture"})
			defer service.assistant.Close()
			if service.assistant.Manual == nil || service.assistant.Runtime != nil || service.assistant.Binding != nil {
				t.Fatal("manual host must have no model runtime")
			}
			router := gin.New()
			router.GET("/", func(c *gin.Context) {
				c.Data(200, "text/html; charset=utf-8", []byte(`<div id="app"></div><script type="module" src="/app.js"></script>`))
			})
			router.StaticFile("/app.js", filepath.Join(dir, "web/app.js"))
			group := router.Group("")
			group.Use(func(c *gin.Context) {
				c.Set("uid", uint64(7))
				prm := []string{"flows.view", "flows.edit"}
				if c.GetHeader("X-Test-View") != "" {
					prm = prm[:1]
				}
				c.Set("prm", prm)
			})
			RegisterURCARoutes(group, service)
			web := httptest.NewServer(router)
			defer web.Close()
			browser := exec.CommandContext(ctx, "node", "../../../../frontend/e2e/tools/urca-d5.mjs", phase, web.URL)
			out, err := browser.CombinedOutput()
			t.Log(string(out))
			check(err)
			observed, e := os.ReadFile(count)
			check(e)
			if string(observed) != "inspection\n" {
				t.Fatal("unexpected provider calls", string(observed))
			}
		}()
	}
	t.Log("provider_calls=1 model_runtime_absent=true")
}

func TestURCA_ManualAssist_RejectsUnreviewedFieldsAndMissingAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, privilege, body string
		status                int
	}{
		{"view only", "flows.view", `{"endpoint":"forged"}`, 403},
		{"endpoint", "flows.edit", `{"mode":"ask","endpoint":"forged"}`, 400},
		{"action", "flows.edit", `{"mode":"explain","arguments":{}}`, 400},
		{"duplicate", "flows.edit", `{"mode":"ask","mode":"current"}`, 400},
		{"disabled", "flows.edit", `{"mode":"explain","question":"","run":"one","scope":"s","conversation":"","operation":"fo-one","evidence":"fe-one"}`, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &URCAService{q: &mcpServiceDB{}, tenant: "test", assistant: &controller.URCAAssistant{Manual: &urca.Manual{}}}
			router := gin.New()
			group := router.Group("")
			group.Use(func(c *gin.Context) { c.Set("uid", uint64(7)); c.Set("prm", []string{tc.privilege}) })
			RegisterURCARoutes(group, svc)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("POST", "/flows/41/urca/manual/assist", strings.NewReader(tc.body)))
			if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unexpected status or cache policy %d %s", w.Code, w.Header())
			}
		})
	}
}

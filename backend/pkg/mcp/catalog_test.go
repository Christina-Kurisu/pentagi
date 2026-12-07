package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pentagi/internal/mcptest"
)

func TestCatalog_RefreshCatalog_CompletesInertMockInventory(t *testing.T) {
	for _, test := range []struct {
		mode, framing string
		pages         int
		bytes         int64
	}{
		{"single", "json", 1, 739}, {"single", "sse", 1, 762}, {"paged", "json", 2, 808}, {"paged", "sse", 2, 854},
	} {
		t.Run(test.mode+" "+test.framing, func(t *testing.T) {
			client, server := newCatalogMock(t, mcptest.Options{Catalog: test.mode, Framing: test.framing}, nil)
			if prior, current := client.Catalog(); prior != nil || current {
				t.Fatal("catalog exists before discovery")
			}
			snapshot, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
			if err != nil {
				t.Fatal(err)
			}
			if snapshot.Server != "fixture" || snapshot.Info.Name != "pentagi-mcp-mock" || snapshot.Info.ProtocolVersion != "2025-11-25" || snapshot.Profile != "portable_object_v1" || snapshot.Pages != test.pages || snapshot.Bytes != test.bytes || len(snapshot.Tools) != 3 {
				t.Fatalf("snapshot=%+v", snapshot)
			}
			wantNames := []string{"fixture_metadata", "unapproved_command", "unapproved_read"}
			wantModels := []string{"mcp_fixture_fixture_meta_25dc47b145bf7a1807fa786808466e72", "mcp_fixture_unapproved_c_28467432146d84904362916acb221032", "mcp_fixture_unapproved_r_a0f157c5c20784befe97d014ede8736b"}
			for index, tool := range snapshot.Tools {
				if tool.RawName != wantNames[index] || tool.ModelName != wantModels[index] || len(tool.ContractSHA256) != 64 || len(tool.Definition) == 0 {
					t.Fatalf("tool=%+v", tool)
				}
			}
			if string(snapshot.Tools[0].ProviderSchema) != `{"additionalProperties":false,"properties":{"fixture_id":{"enum":["synthetic-x64-001"],"type":"string"}},"required":["fixture_id"],"type":"object"}` {
				t.Fatalf("projection=%s", snapshot.Tools[0].ProviderSchema)
			}
			stored, current := client.Catalog()
			if !current || !reflect.DeepEqual(stored, snapshot) {
				t.Fatal("complete snapshot not published")
			}
			snapshot.Tools[0].RawName = "tampered"
			snapshot.Tools[0].InputSchema[0] = 'X'
			snapshot.Tools[0].ProviderSchema[0] = 'X'
			snapshot.Tools[0].Definition[0] = 'X'
			stored.Tools[0].ModelName = "tampered"
			untouched, current := client.Catalog()
			if !current || untouched.Tools[0].RawName != "fixture_metadata" || untouched.Tools[0].InputSchema[0] != '{' || untouched.Tools[0].ProviderSchema[0] != '{' || untouched.Tools[0].Definition[0] != '{' || untouched.Tools[0].ModelName != "mcp_fixture_fixture_meta_25dc47b145bf7a1807fa786808466e72" {
				t.Fatal("published catalog aliases caller data")
			}
			refreshed, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
			if err != nil || refreshed.Revision != untouched.Revision || refreshed.Tools[0].ContractSHA256 != untouched.Tools[0].ContractSHA256 {
				t.Fatalf("unchanged refresh changed identity: %v", err)
			}
			if server.Snapshot().Counters.Started != 0 {
				t.Fatal("discovery dispatched a tool")
			}
		})
	}
}

func TestCatalog_RefreshCatalog_RejectsIncompleteOrIncompatibleInventories(t *testing.T) {
	for _, test := range []struct {
		mode, kind string
		change     func(*ServerConfig)
		cause      error
	}{
		{"cycle", "cursor_cycle", nil, ErrCatalogRejected},
		{"duplicate", "duplicate_tool", nil, ErrCatalogRejected},
		{"invalid-schema", "unsupported_schema", nil, ErrUnsupportedSchema},
		{"paged", "catalog_page_limit", func(c *ServerConfig) { c.MaxPages = 1 }, ErrBudgetExceeded},
		{"single", "catalog_tool_limit", func(c *ServerConfig) { c.MaxTools = 2 }, ErrBudgetExceeded},
		{"paged", "catalog_tool_limit", func(c *ServerConfig) { c.MaxTools = 2 }, ErrBudgetExceeded},
		{"paged", "response_budget_exceeded", func(c *ServerConfig) { c.MaxCatalogBytes = 700 }, ErrBudgetExceeded},
	} {
		t.Run(test.kind, func(t *testing.T) {
			client, server := newCatalogMock(t, mcptest.Options{Catalog: test.mode}, test.change)
			snapshot, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
			var failure *RequestError
			if snapshot != nil || !errors.Is(err, test.cause) || !errors.As(err, &failure) || failure.Kind != test.kind {
				t.Fatalf("rejection=%+v,%v", snapshot, err)
			}
			if stored, current := client.Catalog(); stored != nil || current {
				t.Fatal("partial catalog published")
			}
			state := server.Snapshot()
			if state.Counters.Started != 0 || state.Counters.Received > 4 {
				t.Fatalf("unbounded/replayed discovery=%+v", state.Counters)
			}
		})
	}
}

func TestCatalog_RefreshCatalog_BoundsCancellationAndLocalAdmission(t *testing.T) {
	fixture := newWireFixture(t, nil)
	client := newTestClient(t, fixture.server.URL, nil)
	if snapshot, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1}); snapshot != nil || !errors.Is(err, ErrNotConnected) {
		t.Fatalf("disconnected discovery=%v", err)
	}
	connectTestClient(t, client)
	for _, options := range []CatalogOptions{{}, {Profile: "strict"}, {Profile: PortableObjectV1, ReservedNames: []string{""}}, {Profile: PortableObjectV1, ReservedNames: make([]string, 4097)}} {
		if snapshot, err := client.RefreshCatalog(context.Background(), options); snapshot != nil || !errors.Is(err, ErrCatalogRejected) {
			t.Fatalf("invalid local options=%v", err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.RefreshCatalog(ctx, CatalogOptions{Profile: PortableObjectV1}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled local discovery=%v", err)
	}
	if len(fixture.snapshot()) != 2 {
		t.Fatal("local rejection sent discovery requests")
	}
	for _, cancelCaller := range []bool{false, true} {
		t.Run(fmt.Sprintf("caller cancellation %v", cancelCaller), func(t *testing.T) {
			started := make(chan struct{})
			blocked := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
				if m.Method != "tools/list" {
					return false
				}
				close(started)
				select {
				case <-r.Context().Done():
				case <-time.After(5 * time.Second):
					t.Error("discovery did not cancel HTTP ownership")
				}
				return true
			})
			c := newTestClient(t, blocked.server.URL, nil)
			connectTestClient(t, c)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan catalogRefreshResult, 1)
			go func() {
				snapshot, err := c.RefreshCatalog(ctx, CatalogOptions{Profile: PortableObjectV1})
				done <- catalogRefreshResult{snapshot, err}
			}()
			awaitSignal(t, started, "discovery dispatch")
			want := context.DeadlineExceeded
			if cancelCaller {
				cancel()
				want = context.Canceled
			}
			result := awaitCatalog(t, done)
			if result.snapshot != nil || !errors.Is(result.err, want) {
				t.Fatalf("bounded discovery=%v", result.err)
			}
			if snapshot, current := c.Catalog(); snapshot != nil || current {
				t.Fatal("cancelled discovery published")
			}
			if _, err := c.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1}); !errors.Is(err, ErrUnusable) {
				t.Fatalf("uncertain connection reused=%v", err)
			}
			if len(blocked.snapshot()) != 3 {
				t.Fatal("cancelled discovery replayed")
			}
		})
	}
}

func TestCatalog_RefreshCatalog_HandlesEmptyPagesAndCrossPageDuplicates(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		t.Run(fmt.Sprintf("duplicate %v", duplicate), func(t *testing.T) {
			fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
				if m.Method != "tools/list" {
					return false
				}
				var params struct {
					Cursor string `json:"cursor"`
				}
				if err := json.Unmarshal(m.Params, &params); err != nil {
					t.Error(err)
					return true
				}
				if params.Cursor == "" {
					if duplicate {
						writeWireResult(w, m, `{"tools":[{"name":"same","inputSchema":{"type":"object"}}],"nextCursor":"last"}`)
					} else {
						writeWireResult(w, m, `{"tools":[],"nextCursor":"last"}`)
					}
				} else {
					writeWireResult(w, m, `{"tools":[{"name":"same","inputSchema":{"type":"object"}}]}`)
				}
				return true
			})
			c := newTestClient(t, fixture.server.URL, nil)
			connectTestClient(t, c)
			snapshot, err := c.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
			if duplicate {
				var failure *RequestError
				if snapshot != nil || !errors.As(err, &failure) || failure.Kind != "duplicate_tool" {
					t.Fatalf("cross-page duplicate=%v", err)
				}
			} else if err != nil || len(snapshot.Tools) != 1 || snapshot.Pages != 2 || snapshot.Tools[0].RawName != "same" {
				t.Fatalf("empty intermediate page=%+v,%v", snapshot, err)
			}
			if len(fixture.snapshot()) != 4 {
				t.Fatal("wrong cursor traversal count")
			}
		})
	}
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if m.Method != "tools/list" {
			return false
		}
		writeWireResult(w, m, `{"tools":[]}`)
		return true
	})
	c := newTestClient(t, fixture.server.URL, nil)
	connectTestClient(t, c)
	snapshot, err := c.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil || len(snapshot.Tools) != 0 || snapshot.Pages != 1 {
		t.Fatalf("empty complete catalog=%+v,%v", snapshot, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if history, current := c.Catalog(); current || history.Revision != snapshot.Revision {
		t.Fatal("closed client retained current status")
	}
}

func TestCatalog_RefreshCatalog_RetainsHistoryWithoutPublishingPartialRefresh(t *testing.T) {
	var mode atomic.Int32
	secondPage, release := make(chan struct{}), make(chan struct{})
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, message wireRequest) bool {
		if message.Method != "tools/list" {
			return false
		}
		if mode.Load() == 0 {
			writeWireResult(w, message, `{"tools":[{"name":"old","inputSchema":{"type":"object"}}]}`)
			return true
		}
		var params struct {
			Cursor string `json:"cursor"`
		}
		if err := json.Unmarshal(message.Params, &params); err != nil {
			t.Error(err)
			return true
		}
		if params.Cursor == "" {
			writeWireResult(w, message, `{"tools":[{"name":"changed","inputSchema":{"type":"object"}}],"nextCursor":"next"}`)
			return true
		}
		if mode.Load() == 1 {
			close(secondPage)
			select {
			case <-release:
			case <-r.Context().Done():
				return true
			}
			writeWireResult(w, message, `{"tools":[{"name":"bad","inputSchema":{"type":"unsupported-type"}}]}`)
		} else {
			writeWireResult(w, message, `{"tools":[{"name":"new","inputSchema":{"type":"object"}}]}`)
		}
		return true
	})
	client := newTestClient(t, fixture.server.URL, nil)
	connectTestClient(t, client)
	original, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	mode.Store(1)
	done := make(chan catalogRefreshResult, 1)
	go func() {
		snapshot, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
		done <- catalogRefreshResult{snapshot, err}
	}()
	awaitSignal(t, secondPage, "second discovery page")
	history, current := client.Catalog()
	if current || history.Revision != original.Revision || len(history.Tools) != 1 || history.Tools[0].RawName != "old" {
		t.Fatal("partial refresh became current")
	}
	close(release)
	result := awaitCatalog(t, done)
	if result.snapshot != nil || !errors.Is(result.err, ErrUnsupportedSchema) {
		t.Fatalf("failed refresh=%v", result.err)
	}
	history, current = client.Catalog()
	if current || !reflect.DeepEqual(history, original) {
		t.Fatal("failed refresh replaced history")
	}
	mode.Store(2)
	recovered, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil || recovered.Revision == original.Revision || len(recovered.Tools) != 2 || recovered.Tools[0].RawName != "changed" || recovered.Tools[1].RawName != "new" {
		t.Fatalf("recovered refresh=%+v,%v", recovered, err)
	}
	if _, current := client.Catalog(); !current {
		t.Fatal("validated recovery not published")
	}
}

func TestCatalog_RefreshCatalog_MapsNamesWithoutCollisionOrReverseRouting(t *testing.T) {
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, message wireRequest) bool {
		if message.Method != "tools/list" {
			return false
		}
		writeWireResult(w, message, `{"tools":[{"name":"a.b","inputSchema":{"type":"object"}},{"name":"a-b","inputSchema":{"type":"object"}}]}`)
		return true
	})
	client := newTestClient(t, fixture.server.URL, nil)
	connectTestClient(t, client)
	snapshot, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Tools[0].RawName != "a-b" || snapshot.Tools[0].ModelName != "mcp_fixture_a_b_ff100d6e3e559d68995f5635c1cdd83e" || snapshot.Tools[1].RawName != "a.b" || snapshot.Tools[1].ModelName != "mcp_fixture_a_b_87a142968b79839cbfa7e92a1bb50621" {
		t.Fatalf("name mapping=%+v", snapshot.Tools)
	}
	_, err = client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1, ReservedNames: []string{"mcp_fixture_a_b_ff100d6e3e559d68995f5635c1cdd83e"}})
	var failure *RequestError
	if !errors.Is(err, ErrCatalogRejected) || !errors.As(err, &failure) || failure.Kind != "model_name_collision" {
		t.Fatalf("native collision=%v", err)
	}
	if history, current := client.Catalog(); current || history.Revision != snapshot.Revision {
		t.Fatal("collision inherited current publication")
	}
	longName := strings.Repeat("a", 128)
	longFixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if m.Method != "tools/list" {
			return false
		}
		writeWireResult(w, m, fmt.Sprintf(`{"tools":[{"name":%q,"inputSchema":{"type":"object"}}]}`, longName))
		return true
	})
	longClient := newTestClient(t, longFixture.server.URL, func(c *ServerConfig) { c.Name = strings.Repeat("s", 32) })
	connectTestClient(t, longClient)
	longSnapshot, err := longClient.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil || len(longSnapshot.Tools[0].ModelName) > 64 || !regexp.MustCompile(`^[a-z0-9_]+$`).MatchString(longSnapshot.Tools[0].ModelName) {
		t.Fatalf("provider name bound=%+v,%v", longSnapshot, err)
	}
	var aliases []string
	for _, alias := range []string{"abcdefghijkl_first", "abcdefghijkl_second"} {
		c := newTestClient(t, fixture.server.URL, func(config *ServerConfig) { config.Name = alias })
		connectTestClient(t, c)
		mapped, err := c.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
		if err != nil {
			t.Fatal(err)
		}
		if mapped.Tools[0].RawName != "a-b" {
			t.Fatal("cross-server raw mapping changed")
		}
		aliases = append(aliases, mapped.Tools[0].ModelName)
	}
	if aliases[0] == aliases[1] {
		t.Fatal("truncated server aliases merged the same raw tool")
	}
}

func TestCatalog_RefreshCatalog_FingerprintsWholeContractsAndEndpointIdentity(t *testing.T) {
	var definition atomic.Value
	definition.Store(`{"name":"inspect","inputSchema":{"type":"object"}}`)
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if m.Method != "tools/list" {
			return false
		}
		writeWireResult(w, m, `{"tools":[`+definition.Load().(string)+`]}`)
		return true
	})
	client := newTestClient(t, fixture.server.URL, nil)
	connectTestClient(t, client)
	original, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`{"name":"inspect","description":"changed","inputSchema":{"type":"object"}}`,
		`{"name":"inspect","inputSchema":{"type":"object","additionalProperties":false}}`,
		`{"name":"inspect","inputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}`,
		`{"name":"inspect","inputSchema":{"type":"object"},"_meta":{"available":false}}`,
		`{"name":"inspect","inputSchema":{"type":"object"},"vendor":{"effect":"changed"}}`,
		`{"name":"inspect","inputSchema":{"type":"object"},"outputSchema":{"type":"object"}}`,
	} {
		definition.Store(raw)
		changed, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
		if err != nil || changed.Revision == original.Revision || changed.Tools[0].ContractSHA256 == original.Tools[0].ContractSHA256 || changed.Tools[0].ModelName != original.Tools[0].ModelName {
			t.Fatalf("changed contract inherited identity=%+v,%v", changed, err)
		}
		if strings.Contains(raw, `"available":false`) && !strings.Contains(string(changed.Tools[0].Definition), `"available":false`) {
			t.Fatal("availability metadata lost")
		}
	}
	definition.Store(`{ "inputSchema": {"type":"object"}, "name":"inspect" }`)
	reordered, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil || reordered.Revision != original.Revision {
		t.Fatalf("formatting changed fingerprint=%v", err)
	}
	other := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if m.Method != "tools/list" {
			return false
		}
		writeWireResult(w, m, `{"tools":[{"name":"inspect","inputSchema":{"type":"object"}}]}`)
		return true
	})
	otherClient := newTestClient(t, other.server.URL, nil)
	connectTestClient(t, otherClient)
	otherSnapshot, err := otherClient.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil || otherSnapshot.Revision == original.Revision || otherSnapshot.Tools[0].ContractSHA256 == original.Tools[0].ContractSHA256 || otherSnapshot.Tools[0].ModelName != original.Tools[0].ModelName {
		t.Fatalf("endpoint identity not bound=%v", err)
	}
}

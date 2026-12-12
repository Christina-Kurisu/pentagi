package urca

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type ManualConfig struct {
	Workstation    *WorkstationBudget `json:"workstation,omitempty"`
	AssistanceFile string             `json:"assistance_file,omitempty"`
	Version        int                `json:"version"`
	Role           string             `json:"role"`
	Owner          Owner              `json:"owner"`
	StateDirectory string             `json:"state_directory"`
	Gateway        string             `json:"gateway"`
	Readiness      string             `json:"readiness"`
	File           *FileSelection     `json:"file_analysis"`
}

type Manual struct {
	assistance *assistance
	project    *Project
	ready      string
	client     *Client
	mu         sync.Mutex
	review     string
	expires    time.Time
}

type ManualRun struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	Operation string `json:"operation,omitempty"`
	Evidence  string `json:"evidence,omitempty"`
}

type ManualView struct {
	Workload   string             `json:"workload,omitempty"`
	Budget     *WorkstationBudget `json:"budget,omitempty"`
	Assistance string             `json:"assistance"`
	Project    ProjectView        `json:"project"`
	Runs       []ManualRun        `json:"runs"`
	Admission  string             `json:"admission"`
	History    bool               `json:"history"`
	CanRun     bool               `json:"can_run"`
	Artifact   string             `json:"artifact"`
	Provider   string             `json:"provider"`
	Procedure  string             `json:"procedure"`
	Review     string             `json:"review,omitempty"`
}

func OpenManual(ctx context.Context, path, tenant string, read, write Authorize, roots ...string) (*Manual, error) {
	raw, e := private(path, 32768)
	var c ManualConfig
	if e != nil || decode(raw, &c) != nil || c.Version != 3 || c.Role != "manual" || c.Owner.Tenant != tenant || tenant == "" || c.Owner.User <= 0 || c.Owner.Flow <= 0 || c.File == nil || c.File.Profile != fileProfile || read == nil {
		return nil, ErrDenied
	}
	u, e := url.Parse(c.Readiness)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || c.Readiness != "http://127.0.0.1:"+u.Port()+"/ready" {
		return nil, ErrDenied
	}
	cfg, _, pins, e := validateFilePaths(path, raw, Config{Version: 3, Role: c.Role, Owner: c.Owner, StateDirectory: c.StateDirectory, Gateway: c.Gateway, File: c.File}, roots...)
	if e != nil {
		return nil, e
	}
	store, e := OpenStore(c.StateDirectory)
	if e != nil {
		return nil, e
	}
	p, e := store.bindProject(ctx, cfg, pins, read, write)
	if e == nil {
		_, e = store.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS manual_runs_v1(scope TEXT NOT NULL,id TEXT PRIMARY KEY,operation_key TEXT UNIQUE NOT NULL,selection TEXT NOT NULL,state TEXT NOT NULL,body BLOB);
 CREATE UNIQUE INDEX IF NOT EXISTS manual_active_v1 ON manual_runs_v1(scope) WHERE state='unconfirmed';`)
	}
	if e != nil {
		store.Close()
		return nil, e
	}
	return &Manual{assistance: configureAssistance(c.AssistanceFile, cfg, roots, c.Workstation), project: p, ready: c.Readiness, client: NewClient(p.binding)}, nil
}

func (m *Manual) Close() error { return m.project.store.Close() }

func (m *Manual) admission(ctx context.Context) (string, bool) {
	token, e := m.project.binding.Token()
	if e != nil {
		return "unavailable", false
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, m.ready, nil)
	if e != nil {
		return "unavailable", false
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	if e != nil {
		return "unavailable", false
	}
	defer resp.Body.Close()
	var result struct{ History, Admission, Provider string }
	body, e := io.ReadAll(io.LimitReader(resp.Body, 1025))
	if e != nil || len(body) > 1024 || resp.StatusCode != 200 || json.Unmarshal(body, &result) != nil || result.History != "available" || result.Provider != "unchecked" {
		return "unavailable", false
	}
	switch result.Admission {
	case "available", "history_only", "resource_busy", "capacity_exhausted", "resource_quarantined":
		return result.Admission, true
	}
	return "unavailable", false
}

func (m *Manual) View(ctx context.Context, o Owner, offset int) (ManualView, error) {
	p := m.project
	v, e := p.View(ctx, o, offset, 10)
	if e != nil {
		return ManualView{}, e
	}
	f := p.binding.Config.File
	result := ManualView{Project: v, Artifact: f.ArtifactLabel, Provider: f.ProviderLabel, Procedure: f.Procedure, Runs: []ManualRun{}}
	rows, e := p.store.db.QueryContext(ctx, "SELECT id,state,body FROM manual_runs_v1 WHERE scope=? ORDER BY rowid DESC LIMIT 64", p.scope)
	if e != nil {
		return ManualView{}, e
	}
	defer rows.Close()
	active := false
	for rows.Next() {
		var item ManualRun
		var raw []byte
		if e = rows.Scan(&item.ID, &item.State, &raw); e != nil {
			return ManualView{}, e
		}
		if item.State == "unconfirmed" {
			active = true
		}
		if len(raw) > 0 {
			var op Object
			if json.Unmarshal(raw, &op) != nil {
				return ManualView{}, ErrUnavailable
			}
			item.Operation = text(op, "operation_ref")
			item.Evidence = text(op, "evidence_ref")
		}
		result.Runs = append(result.Runs, item)
	}
	if rows.Err() != nil {
		return ManualView{}, ErrUnavailable
	}
	result.Assistance = m.assistance.status(ctx, p, o)
	if result.Assistance == "configured" {
		result.Budget = m.assistance.budget
	}
	result.Admission, result.History = m.admission(ctx)
	if active || result.Admission == "resource_busy" {
		result.Workload = "inspection"
	}
	if !workstation.TryLock() {
		result.Workload = "busy"
		result.Admission = "resource_busy"
	} else {
		workstation.Unlock()
	}
	result.CanRun = !active && result.Admission == "available" && p.check(ctx, o, true) == nil
	if e = p.check(ctx, o, false); e != nil {
		return ManualView{}, e
	}
	return result, nil
}

func (m *Manual) Review(ctx context.Context, o Owner) (ManualView, error) {
	v, e := m.View(ctx, o, 0)
	if e != nil {
		return ManualView{}, e
	}
	if !v.CanRun {
		return ManualView{}, ErrConflict
	}
	if e = m.client.Discover(ctx); e != nil {
		return ManualView{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.review = reference()
	m.expires = time.Now().Add(2 * time.Minute)
	v.Review = m.review
	return v, nil
}

// Run consumes a single review. A lost reply leaves the committed key for lookup only.
func (m *Manual) Run(ctx context.Context, o Owner, review string) (string, error) {
	p := m.project
	if e := p.check(ctx, o, true); e != nil {
		return "", e
	}
	m.mu.Lock()
	if review == "" || review != m.review || !time.Now().Before(m.expires) {
		m.mu.Unlock()
		return "", ErrConflict
	}
	m.review = ""
	m.mu.Unlock()
	if !workstation.TryLock() {
		return "", ErrConflict
	}
	defer workstation.Unlock()
	if state, _ := m.admission(ctx); state != "available" {
		return "", ErrConflict
	}
	if e := p.check(ctx, o, true); e != nil {
		return "", e
	}
	f := p.binding.Config.File
	key := reference()
	args := Object{"profile_id": fileProfile, "intent_codec": "urca-file-intent-v1", "client_operation_key": key, "capability": fileIdentity(), "context": f.Context, "arguments": Object{"procedure": f.Procedure}, "bounds": Object{"operation_timeout_ms": 180000, "max_inline_bytes": 8192}, "delivery": Object{"wait_ms": 0}}
	result, e := p.store.db.ExecContext(ctx, "INSERT INTO manual_runs_v1(scope,id,operation_key,selection,state) VALUES(?,?,?,?,'unconfirmed') ON CONFLICT DO NOTHING", p.scope, review, key, string(encode(args)))
	if e != nil {
		return "", e
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return "", ErrConflict
	}
	if e = p.check(ctx, o, true); e != nil {
		return "", m.refused(review, e)
	}
	op, err := m.client.call(ctx, "artifact_inspect", args)
	if err != nil {
		switch strings.TrimPrefix(err.Error(), "urca_domain_") {
		case "resource_busy", "history_only", "stale_context", "resource_quarantined", "capacity_exhausted", "not_authorized", "invalid_request", "unsupported":
			return "", m.refused(review, ErrConflict)
		}
		// The journal key is the only safe recovery path after an ambiguous reply.
		return review, nil
	}
	if _, ok := p.step(Conversation{}, Step{Tool: "artifact_inspect", Key: key, Operation: op}); !ok || text(op, "intent_sha256") == "" {
		return "", ErrConflict
	}
	if _, e = p.store.db.ExecContext(ctx, "UPDATE manual_runs_v1 SET body=? WHERE scope=? AND id=? AND body IS NULL", encode(op), p.scope, review); e != nil {
		return "", e
	}
	return review, nil
}

func (m *Manual) refused(id string, cause error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := m.project.store.db.ExecContext(ctx, "UPDATE manual_runs_v1 SET state='refused' WHERE scope=? AND id=? AND state='unconfirmed'", m.project.scope, id); err != nil {
		return err
	}
	return cause
}

func (m *Manual) Lookup(ctx context.Context, o Owner, id string) (RetainedRecord, error) {
	p := m.project
	if e := p.check(ctx, o, false); e != nil {
		return RetainedRecord{}, e
	}
	var key, selection, state string
	var saved []byte
	if p.store.db.QueryRowContext(ctx, "SELECT operation_key,selection,body,state FROM manual_runs_v1 WHERE scope=? AND id=?", p.scope, id).Scan(&key, &selection, &saved, &state) != nil || state == "refused" {
		return RetainedRecord{}, ErrDenied
	}
	var args, op Object
	if json.Unmarshal([]byte(selection), &args) != nil || args["client_operation_key"] != key || !bytes.Equal(encode(args["context"]), encode(p.binding.Config.File.Context)) {
		return RetainedRecord{}, ErrConflict
	}
	if state == "unconfirmed" {
		var e error
		op, e = m.client.call(ctx, "operation_get", Object{"context": args["context"], "selector": Object{"client_operation_key": key}})
		if e != nil {
			return RetainedRecord{}, e
		}
		if len(saved) > 0 {
			var original Object
			if json.Unmarshal(saved, &original) != nil || original["operation_ref"] != op["operation_ref"] || original["intent_sha256"] != op["intent_sha256"] {
				return RetainedRecord{}, ErrConflict
			}
		}
	} else if json.Unmarshal(saved, &op) != nil {
		return RetainedRecord{}, ErrUnavailable
	}
	step := Step{Tool: "artifact_inspect", Key: key, Operation: op}
	ref, ok := p.step(Conversation{}, step)
	if !ok || text(op, "intent_sha256") == "" {
		return RetainedRecord{}, ErrConflict
	}
	if op["phase"] != "terminal" {
		if e := p.check(ctx, o, false); e != nil {
			return RetainedRecord{}, e
		}
		return RetainedRecord{Ref: ref, Operation: op, Validity: "in progress"}, nil
	}
	if state == "unconfirmed" {
		if _, e := p.store.db.ExecContext(ctx, "UPDATE manual_runs_v1 SET state='terminal', body=? WHERE scope=? AND id=? AND state='unconfirmed'", encode(op), p.scope, id); e != nil {
			return RetainedRecord{}, e
		}
	}
	return p.resolve(ctx, o, ref, step)
}

func (m *Manual) Citation(ctx context.Context, o Owner, ref ProjectRef) (RetainedRecord, error) {
	return m.project.Resolve(ctx, o, ref)
}

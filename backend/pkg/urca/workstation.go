package urca

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"pentagi/pkg/providers/localmodel"
)

var workstation sync.Mutex

func (m *Manual) generationAllowed(ctx context.Context) bool {
	var pending int
	if m.project.store.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM manual_runs_v1 WHERE state='unconfirmed')").Scan(&pending) != nil || pending != 0 {
		return false
	}
	admission, _ := m.admission(ctx)
	return admission == "available" || admission == "history_only" || admission == "resource_quarantined"
}

func (m *Manual) buildContext(ctx context.Context, o Owner, r RetainedRecord, question string) ([]byte, error) {
	f := r.Facts
	body := Object{"question": question, "subject": m.project.binding.Config.File.Context, "evidence_ref": r.Ref.Evidence, "source_sha256": r.SourceSHA256, "provider": f["provider_ref"], "captured_at": f["captured_at"], "coverage": f["relationship_coverage"], "limitations": f["limitations"], "outcomes": r.Operation["outcomes"], "observation": f["pseudocode"], "validity": r.Validity, "capture_kind": r.CaptureKind, "artifact_sha256": f["artifact_sha256"]}
	rows, e := m.project.store.db.QueryContext(ctx, `SELECT body FROM project_entries_v1 WHERE scope=? AND (id,revision) IN (SELECT id,max(revision) FROM project_entries_v1 WHERE scope=? GROUP BY id) ORDER BY rowid DESC`, m.project.scope, m.project.scope)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var conflicts, findings []Object
	for rows.Next() {
		var raw []byte
		var entry Interpretation
		if rows.Scan(&raw) != nil || json.Unmarshal(raw, &entry) != nil || entry.Author != o {
			return nil, ErrDenied
		}
		relevant, conflict := false, false
		for _, link := range entry.Links {
			relevant = relevant || link.Ref == r.Ref
			conflict = conflict || link.Relation == "contradicts"
		}
		if !relevant {
			continue
		}
		note := Object{"kind": entry.Kind, "text": entry.Text, "limits": entry.Limitations, "basis": entry.Basis, "validity": entry.Validity}
		if conflict {
			conflicts = append(conflicts, note)
			if len(encode(conflicts)) > 8192 {
				return nil, nil
			}
		} else if entry.Kind == "finding" && len(findings) < 2 {
			findings = append(findings, note)
		}
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	body["conflicts"] = conflicts
	if len(findings) > 0 {
		body["accepted_findings"] = findings
		if len(encode(body)) > 8192 {
			delete(body, "accepted_findings")
		}
	}
	return encode(body), nil
}

func countRendered(ctx context.Context, selected localmodel.BindingConfig, payload []byte, budget *WorkstationBudget) (int, error) {
	token, e := private(selected.CredentialFile, 4096)
	if e != nil {
		return 0, e
	}
	client := http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	post := func(path string, body Object, target any) error {
		method := "POST"
		var reader io.Reader = bytes.NewReader(encode(body))
		if body == nil {
			method = "GET"
			reader = nil
		}
		req, e := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(selected.Endpoint, "/v1")+path, reader)
		if e != nil {
			return e
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
		req.Header.Set("Content-Type", "application/json")
		resp, e := client.Do(req)
		if e != nil {
			return e
		}
		defer resp.Body.Close()
		data, e := io.ReadAll(io.LimitReader(resp.Body, 4194305))
		if e != nil || len(data) > 4194304 || resp.StatusCode != 200 || json.Unmarshal(data, target) != nil {
			return ErrUnavailable
		}
		return nil
	}
	if budget != nil {
		var slots []struct {
			Busy *bool `json:"is_processing"`
		}
		if post("/slots", nil, &slots) != nil || len(slots) != 1 || slots[0].Busy == nil {
			return 0, ErrUnavailable
		}
		if *slots[0].Busy {
			return 0, ErrConflict
		}
		var props struct {
			Slots    int `json:"total_slots"`
			Defaults struct {
				Context int `json:"n_ctx"`
			} `json:"default_generation_settings"`
		}
		if post("/props", nil, &props) != nil || props.Slots != 1 || props.Defaults.Context < budget.Context {
			return 0, ErrUnavailable
		}
	}
	var rendered struct{ Prompt string }
	if post("/apply-template", Object{"messages": []Object{{"role": "system", "content": instruction}, {"role": "user", "content": string(payload)}}, "add_generation_prompt": true}, &rendered) != nil || rendered.Prompt == "" {
		return 0, ErrUnavailable
	}
	var result struct{ Tokens []int }
	if post("/tokenize", Object{"content": rendered.Prompt, "add_special": true, "parse_special": true}, &result) != nil || len(result.Tokens) == 0 {
		return 0, ErrUnavailable
	}
	return len(result.Tokens), nil
}

type WorkstationBudget struct {
	Context int `json:"context_tokens"`
	Input   int `json:"input_tokens"`
	Maximum int `json:"max_input_tokens"`
	Output  int `json:"output_tokens"`
	Timeout int `json:"timeout_seconds"`
}

func (b *WorkstationBudget) valid(output, timeout int) bool {
	if b == nil {
		return output <= 768
	}
	return b.Context >= 4096 && b.Context <= 65536 && b.Input >= 1024 && b.Input <= b.Maximum && b.Maximum <= 57344 && b.Output == output && output >= 128 && output <= 4096 && b.Maximum+output <= b.Context && b.Timeout == timeout && timeout >= 1 && timeout <= 240
}

// Keep qualifications intact. Only optional findings and the observation suffix may be dropped.
func (a *assistance) fit(ctx context.Context, payload []byte, limit int) ([]byte, int, bool, error) {
	if a.budget == nil {
		n, e := a.count(ctx, payload)
		return payload, n, false, e
	}
	var body Object
	if json.Unmarshal(payload, &body) != nil {
		return nil, 0, false, ErrDenied
	}
	observation := []rune(text(body, "observation"))
	partial := false
	for attempt := 0; attempt < 8; attempt++ {
		n := limit + 1
		if len(payload) <= 524288 {
			var err error
			n, err = a.count(ctx, payload)
			if err != nil {
				return nil, 0, false, err
			}
			if n < 1 {
				return nil, 0, false, ErrUnavailable
			}
			if n <= limit {
				return payload, n, partial, nil
			}
		}
		if _, ok := body["accepted_findings"]; ok {
			delete(body, "accepted_findings")
		} else {
			size := min(len(observation)*9/10, len(observation)*limit/n, 120000)
			if size < 128 {
				return nil, n, false, nil
			}
			observation = observation[:size]
			body["observation"] = string(observation)
			body["excerpt_incomplete"] = true
			partial = true
		}
		payload = encode(body)
	}
	return nil, limit + 1, false, nil
}

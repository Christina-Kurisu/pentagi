	if review.Procedure != "FixtureProbe" || review.Artifact != "fixture" || review.Provider != "local" || review.Review == "" {
		t.Fatal("unreviewed selection")
	}
	generations, submits := 0, 1
	var result RetainedRecord
	switch scenario {
	case "manual", "assisted":
		id, err := m.Run(ctx, owner, review.Review)
		if err != nil {
			t.Fatal(err)
		}
		result, err = m.Lookup(ctx, owner, id)
		if err != nil {
			t.Fatal(err)
		}
		if scenario == "assisted" {
			generations = 1
			double.reply = Reply{Text: string(encode(Object{"answer": "Fixture observation", "citation": evidence, "suggest_review": false}))}
			answer, err := m.Assist(ctx, owner, AssistRequest{Mode: "explain", Run: id, Scope: result.Ref.Scope, Operation: "fo-known", Evidence: evidence})
			if err != nil || answer.Citation != evidence || answer.Answer != "Fixture observation" {
				t.Fatal("answer", err)
			}
		}
	default:
		approved := scenario != "no opt in"
		until := time.Now().Add(2 * time.Minute)
		subject := string(encode(review.Project.Context))
		request, stop := context.WithDeadline(ctx, until)
		defer stop()
		if scenario == "expired review" {
			m.expires = time.Now().Add(-time.Second)
		}
		if scenario == "foreign owner" {
			owner.User++
		}
		if scenario == "changed subject" {
			subject = "foreign"
		}
		if scenario == "cancel before" {
			stop()
		}
		if scenario == "no opt in" || scenario == "expired review" || scenario == "foreign owner" || scenario == "changed subject" || scenario == "cancel before" {
			submits = 0
		}
		var id string
		var err error
		stopped := ""
		for step, action := range []string{"submit", "read"} {
			if !approved {
				stopped = "no opt in"
				break
			}
			if request.Err() != nil {
				stopped = "cancel"
				break
			}
			if !time.Now().Before(until) {
				stopped = "expiry"
				break
			}
			view, check := m.View(request, owner, 0)
			if errors.Is(check, ErrDenied) {
				stopped = "access"
				break
			}
			if check != nil {
				t.Fatal(check)
			}
			if string(encode(view.Project.Context)) != subject || view.Procedure != "FixtureProbe" || view.Artifact != "fixture" || view.Provider != "local" {
				stopped = "scope"
				break
			}
			if step == 0 && action == "submit" {
				id, err = m.Run(request, owner, review.Review)
				if scenario == "expired review" && errors.Is(err, ErrConflict) {
					stopped = "expired review"
					break
				}
				if err != nil || id != review.Review {
					t.Fatal("submit", err)
				}
				var pending bool
				if err := m.project.store.db.QueryRowContext(ctx, "SELECT body IS NULL FROM manual_runs_v1 WHERE id=?", id).Scan(&pending); err != nil {
					t.Fatal("missing uncertainty", err)
				}
				if pending {
					stopped = "uncertain"
					break
				}
				switch scenario {
				case "duplicate":
					if _, err := m.Run(request, owner, review.Review); !errors.Is(err, ErrConflict) {
						t.Fatal("duplicate accepted", err)
					}
				case "cancel after":
					stop()
				case "expired after":
					until = time.Now().Add(-time.Second)
				case "revoked":
					revoked = true
				case "changed after":
					subject = "foreign"
				}
				continue
			}
			if step != 1 || action != "read" || id == "" {
				t.Fatal("unexpected action")
			}
			result, err = m.Lookup(request, owner, id)
			if scenario == "partial" && errors.Is(err, ErrProjectEvidence) {
				stopped = "evidence unavailable"
				break
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		expected := map[string]string{"lost response": "uncertain", "no opt in": "no opt in", "expired review": "expired review", "foreign owner": "access", "changed subject": "scope", "cancel before": "cancel", "cancel after": "cancel", "expired after": "expiry", "revoked": "access", "changed after": "scope", "partial": "evidence unavailable"}
		if stopped != expected[scenario] {
			t.Fatal("stop reason", stopped)
		}
		if submits == 1 && stopped != "" {
			if pages.Load() != 0 && scenario != "partial" {
				t.Fatal("read after stop")
			}
			if scenario == "partial" && pages.Load() != 1 {
				t.Fatal("unexpected evidence retry")
			}
			var saved string
			if err := m.project.store.db.QueryRowContext(ctx, "SELECT operation_key FROM manual_runs_v1 WHERE id=?", id).Scan(&saved); err != nil || saved == "" || saved != key.Load() {
				t.Fatal("lost key", err)
			}
		}
	}
	if scenario == "manual" || scenario == "assisted" || scenario == "bounded" || scenario == "duplicate" {
		if result.Ref.Evidence != evidence || result.Facts["pseudocode"] != "Fixture observation" || result.Validity != "historical" {
			t.Fatal("wrong record")
		}
		expectedPages := int32(1 + generations)
		if pages.Load() != expectedPages || lookups.Load() != expectedPages+1 {
			t.Fatal("unexpected reads", lookups.Load(), pages.Load())
		}
	}
	if inspections.Load() != int32(submits) || double.calls != generations || opened != generations {
		t.Fatal("budget", inspections.Load(), double.calls, opened)
	}
	t.Logf("scenario=%s submissions=%d lookups=%d pages=%d generations=%d", scenario, inspections.Load(), lookups.Load(), pages.Load(), double.calls)
}

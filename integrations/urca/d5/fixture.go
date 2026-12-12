package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"urca/internal/adapters/sqlite"
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/core"
	"urca/internal/domain"
	"urca/internal/fileanalysis"
)

type fixture struct{ count string }

func (f fixture) Inspect(ctx context.Context, input functionanalysis.Inspection) functionanalysis.Reply {
	if input.Procedure != "FixtureProbe" || ctx.Err() != nil {
		panic("unselected input")
	}
	file, err := os.OpenFile(f.count, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	check(err)
	_, err = file.WriteString("inspection\n")
	check(err)
	check(file.Close())
	select {
	case <-ctx.Done():
		return functionanalysis.Reply{Execution: "unknown", Cleanup: "unverified"}
	case <-time.After(500 * time.Millisecond):
	}
	return functionanalysis.Reply{Execution: "completed", Cleanup: "confirmed", Facts: domain.Object{"pseudocode": "Fixture observation", "artifact_ref": "fixture-a", "artifact_sha256": domain.Digest([]byte("fixture")), "limitations": []string{"Synthetic input only"}, "relationship_coverage": domain.Object{"status": "unknown"}}, Source: []byte(strings.Repeat("a", 18000))}
}
func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	syscall.Umask(0077)
	db, err := sqlite.Open(os.Args[1])
	check(err)
	defer db.Close()
	c := core.Context{Project: "project-a", Artifact: "fixture-a", Environment: "vm-a", Binding: "binding-a", Revision: "1"}
	var scope domain.Object
	check(core.DecodeConfig(domain.JSON(c), &scope))
	s, err := core.New(db, core.Binding{Owner: "selected-operator", Context: c, Sealed: domain.Object{"owner_ref": "selected-operator", "context": scope}}, functionanalysis.Definition(fixture{os.Args[4]}, "fixture-v1", "synthetic bytes"))
	check(err)
	defer s.Close()
	token, err := os.ReadFile(os.Args[3])
	check(err)
	handler, err := fileanalysis.Handler(s, string(token))
	check(err)
	server := http.Server{Addr: os.Args[2], Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	go func() { <-ctx.Done(); server.Close() }()
	if err = server.ListenAndServe(); err != http.ErrServerClosed {
		panic(err)
	}
}

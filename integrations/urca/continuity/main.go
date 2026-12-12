package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
func save(path string, v any) error { return os.WriteFile(path, append(mustJSON(v), '\n'), 0600) }
func load(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func main() {
	mode := flag.String("mode", "probe", "setup, fixture, or probe")
	work := flag.String("work", "/work", "private work directory")
	profile := flag.String("profile", "baseline", "baseline or retry")
	flag.Parse()
	var err error
	switch *mode {
	case "setup":
		err = setup(*work)
		if err == nil {
			key := make([]byte, 32)
			_, err = rand.Read(key)
			if err == nil {
				err = os.WriteFile(filepath.Join(*work, "private-provider-key"), []byte(hex.EncodeToString(key)), 0600)
			}
		}
		if err == nil {
			err = os.Mkdir(filepath.Join(*work, "denied"), 0500)
		}
	case "fixture":
		err = serve(*work)
	case "probe":
		err = probe(*work, *profile)
	default:
		err = fmt.Errorf("unknown mode")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

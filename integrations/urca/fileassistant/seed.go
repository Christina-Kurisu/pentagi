package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"

	"golang.org/x/crypto/bcrypt"
	"pentagi/pkg/password"
)

func main() {
	if len(os.Args) != 4 {
		panic("select private login, SQL and model")
	}
	raw := make([]byte, 24)
	if _, e := rand.Read(raw); e != nil {
		panic(e)
	}
	secret := base64.RawURLEncoding.EncodeToString(raw)
	if !password.IsStrong(secret) || !password.FitsHashLimit(secret) {
		panic("password policy refused generated fixture")
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(secret), 10)
	if e != nil {
		panic(e)
	}
	login, _ := json.Marshal(map[string]string{"mail": "admin@pentagi.com", "password": secret})
	if os.WriteFile(os.Args[1], login, 0600) != nil {
		panic("private login unavailable")
	}
	model := os.Args[3]
	for _, c := range model {
		if c == '\'' || c == '\n' || c == '\r' {
			panic("invalid fixture model")
		}
	}
	sql := fmt.Sprintf("SET search_path TO r3lab,public; UPDATE users SET password='%s', password_change_required=false WHERE id=1; INSERT INTO flows (id,status,title,model,model_provider_name,model_provider_type,language,functions,user_id) OVERRIDING SYSTEM VALUE VALUES(96001,'finished','R3 VM-local file research','%s','custom','custom','English','{}',1),(96002,'finished','R3 unrelated flow','%s','custom','custom','English','{}',1) ON CONFLICT (id) DO UPDATE SET model=EXCLUDED.model;", hash, model, model)
	if os.WriteFile(os.Args[2], []byte(sql), 0600) != nil {
		panic("private fixture unavailable")
	}
}

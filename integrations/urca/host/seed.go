package main

import (
 "crypto/rand"
 "encoding/base64"
 "encoding/json"
 "fmt"
 "os"
 "golang.org/x/crypto/bcrypt"
)
func main(){raw:=make([]byte,24);if _,e:=rand.Read(raw);e!=nil{panic(e)};password:=base64.RawURLEncoding.EncodeToString(raw);hash,e:=bcrypt.GenerateFromPassword([]byte(password),10);if e!=nil{panic(e)};login,_:=json.Marshal(map[string]string{"mail":"admin@pentagi.com","password":password});if os.WriteFile(os.Args[1],login,0600)!=nil{panic("private login write failed")};sql:=fmt.Sprintf("SET search_path TO u5lab,public; UPDATE users SET password='%s', password_change_required=false WHERE id=1; INSERT INTO flows (id,status,title,model,model_provider_name,model_provider_type,language,functions,user_id) OVERRIDING SYSTEM VALUE VALUES(95001,'finished','U5 isolated real research assistant','local-model','custom','custom','English','{}',1),(95002,'finished','U5 isolated Docker compatibility','local-model','custom','custom','English','{}',1) ON CONFLICT (id) DO NOTHING;",hash);if os.WriteFile(os.Args[2],[]byte(sql),0600)!=nil{panic("private seed write failed")}}

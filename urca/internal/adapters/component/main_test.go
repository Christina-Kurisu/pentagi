package component

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
	"urca/internal/domain"
)

func TestMain(m *testing.M) {
	if os.Getenv("U6_COMPONENT_HELPER") == "1" {
		mode := os.Getenv("U6_COMPONENT_MODE")
		raw, e := os.ReadFile(os.Getenv("U6_COMPONENT_RECORDS"))
		if e != nil {
			os.Exit(2)
		}
		var sample domain.Object
		json.Unmarshal(raw, &sample)
		fmt.Println(`{"protocol":"urca-component-v1","ready":true,"component":"REA.DebuggerObservationService","version":"7.0.0","native_identity":"unverified"}`)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			var request domain.Object
			json.Unmarshal(scanner.Bytes(), &request)
			f, e := os.OpenFile(os.Getenv("U6_COMPONENT_LEDGER"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if e != nil {
				os.Exit(2)
			}
			f.WriteString("dispatch\n")
			f.Close()
			if mode == "delayed" {
				time.Sleep(100 * time.Millisecond)
			}
			records := sample["records"].([]any)
			parent, _ := domain.Decode([]byte(records[0].(string)))
			reply := domain.Object{"protocol": "urca-component-v1", "id": request["id"], "execution": "completed", "parent_evidence_id": parent["evidence_id"], "records": records}
			switch mode {
			case "unknown":
				reply["execution"] = "unknown"
			case "bad parent":
				reply["parent_evidence_id"] = "foreign-parent"
			case "bad id":
				reply["id"] = "foreign"
			case "missing source":
				reply["records"] = records[:1]
			case "native mismatch":
				value := domain.Map(parent, "normalized_result")
				value["expectedPid"] = "999"
				records[0] = string(domain.JSON(parent))
			case "bad original":
				parent["raw_result"] = nil
				records[0] = string(domain.JSON(parent))
			}
			fmt.Println(string(domain.JSON(reply)))
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

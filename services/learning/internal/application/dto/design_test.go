package dto

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGradeCommandExact(t *testing.T) {
	const body = `{"action":"grade","id":"0615e9b1-f6dc-4955-bda5-4adb795a2f33","grade":{"feedback":"Explain your schema.","scores":[0,1,2,3,4]}}`
	var cmd DesignCommand
	if err := json.Unmarshal([]byte(body), &cmd); err != nil {
		t.Fatal(err)
	}
	for old, swap := range map[string]string{"[0": "[null", "\"scores\"": "\"Scores\"", "\"grade\":": "\"grade\":{},\"grade\":", "\"id\":": "\"reason\":\"other\",\"id\":", "\"feedback\"": "\"feedback\":null,\"feedback\""} {
		if json.Unmarshal([]byte(strings.Replace(body, old, swap, 1)), &cmd) == nil {
			t.Fatal(old)
		}
	}
}

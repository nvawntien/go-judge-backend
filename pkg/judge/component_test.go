package judge

import "testing"

func TestQueuePolicy(t *testing.T) {
	for _, source := range []string{"#include <queue>", "%:include <queue>", "%\\\n:include <queue>", "%\\\r\n:include <queue>", "  ", "x\x00"} {
		if ValidateComponent(QueueCPP, true, "CPP", source) == nil {
			t.Fatal("invalid component accepted")
		}
	}
	if ValidateComponent(QueueCPP, false, "CPP", "#include <deque>") != nil || ValidateComponent("", false, "GO", "package main") != nil {
		t.Fatal("valid source rejected")
	}
	if ValidateComponent("unknown", false, "CPP", "x") == nil || ValidateComponent("", true, "CPP", "x") == nil || ValidateComponent(QueueCPP, false, "GO", "x") == nil {
		t.Fatal("invalid mode accepted")
	}
}

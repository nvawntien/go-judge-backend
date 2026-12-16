package container

import "testing"

func TestExactGatewayIdentity(t *testing.T) {
	for _, tc := range []struct {
		uri string
		ok  bool
	}{
		{"spiffe://astracode/s1/analytics-gateway", true},
		{"spiffe://astracode/s2/analytics-gateway", true},
		{"spiffe://astracode.local/analytics-gateway", true},
		{"spiffe://astracode/s1/analytics-gateway?test", false},
		{"spiffe://astracode/s1/learning-gateway", false},
		{"spiffe://astracode/s3/analytics-gateway", false},
		{"", false},
	} {
		if validGateway(tc.uri) != tc.ok {
			t.Errorf("unexpected gateway policy for %q", tc.uri)
		}
	}
}

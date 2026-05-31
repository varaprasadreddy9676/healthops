package remediation

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestValidateHTTPActionURLBlocksUnsafeTargets(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "localhost name", url: "http://localhost/restart"},
		{name: "loopback ip", url: "http://127.0.0.1/restart"},
		{name: "private ip without allowlist", url: "http://10.0.0.5/restart"},
		{name: "metadata ip", url: "http://169.254.169.254/latest/meta-data"},
		{name: "unsupported scheme", url: "file:///etc/passwd"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateHTTPActionURL(tt.url); err == nil {
				t.Fatalf("expected %s to be rejected", tt.url)
			}
		})
	}
}

func TestValidateHTTPActionURLAllowsPrivateTargetsOnlyWhenAllowlisted(t *testing.T) {
	t.Setenv("HEALTHOPS_REMEDIATION_HTTP_ALLOW_HOSTS", "10.0.0.5,*.internal.example.com")

	if err := validateHTTPActionURL("http://10.0.0.5/restart"); err != nil {
		t.Fatalf("expected allowlisted private IP to pass: %v", err)
	}
	if err := validateHTTPActionURL("http://169.254.169.254/latest/meta-data"); err == nil {
		t.Fatal("metadata IP must remain blocked even when allowlist is set")
	}
}

func TestHTTPActionDialerValidatesResolvedAddressAtDialTime(t *testing.T) {
	dial := validatedHTTPActionDialContext(10 * time.Millisecond)

	_, err := dial(context.Background(), "tcp", "127.0.0.1:80")
	if err == nil {
		t.Fatal("expected dial-time rejection for loopback target")
	}
	if !strings.Contains(err.Error(), "disallowed address") {
		t.Fatalf("error = %v, want disallowed address", err)
	}
}

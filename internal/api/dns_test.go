package api

import (
	"errors"
	"testing"
)

func TestDNSFailure(t *testing.T) {
	if got := dnsFailure("studio.example.com", []string{"1.2.3.4"}, nil, "1.2.3.4"); got != "" {
		t.Fatalf("a matching address should pass, got %q", got)
	}
	if got := dnsFailure("studio.example.com", []string{"9.9.9.9"}, nil, "1.2.3.4"); got == "" {
		t.Fatal("a different address should fail")
	}
	if got := dnsFailure("dnsprobe.example.com", nil, errors.New("no such host"), "1.2.3.4"); got == "" {
		t.Fatal("a lookup error should fail")
	}
	if got := dnsFailure("studio.example.com", []string{"1.2.3.4"}, nil, ""); got == "" {
		t.Fatal("an unknown server address should fail")
	}
	if got := joinDNS("studio.example.com does not point at this server", ""); got != "studio.example.com does not point at this server" {
		t.Fatal(got)
	}
	if got := joinDNS("one", "two"); got != "one; two" {
		t.Fatal(got)
	}
}

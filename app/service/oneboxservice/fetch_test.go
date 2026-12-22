package oneboxservice

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestFallbackDNSOnlyForExplicitFakeIPHosts(t *testing.T) {
	hosts := []string{"www.bilibili.com"}
	ips := []netip.Addr{netip.MustParseAddr("198.18.11.199")}
	if !useFallbackDNS(hosts[0], ips, hosts) || useFallbackDNS("example.org", ips, hosts) || useFallbackDNS(hosts[0], ips, nil) {
		t.Fatal("DNS fallback must require an exact opt-in")
	}
	for _, addr := range []string{"127.0.0.1", "10.0.0.1", "8.8.8.8", "::1"} {
		if useFallbackDNS(hosts[0], append(ips, netip.MustParseAddr(addr)), hosts) {
			t.Fatalf("unexpected fallback for mixed DNS response with %s", addr)
		}
	}
}

func TestDialValidatedFallsBackBeforeDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	ips := []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("2606:4700:4700::1111")}
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	calls := 0
	dial := func(attempt context.Context, network, addr string) (net.Conn, error) {
		calls++
		deadline, _ := attempt.Deadline()
		overall, _ := ctx.Deadline()
		if calls == 1 {
			if !deadline.Before(overall) || addr != "8.8.8.8:443" {
				t.Fatalf("unbounded first attempt: %s %v", addr, deadline)
			}
			return nil, context.DeadlineExceeded
		}
		if addr != "[2606:4700:4700::1111]:443" || attempt.Err() != nil {
			t.Fatalf("invalid fallback: %s %v", addr, attempt.Err())
		}
		return left, nil
	}
	conn, err := dialValidated(ctx, "tcp", "443", ips, dial)
	if err != nil || conn != left || calls != 2 {
		t.Fatalf("fallback: %d attempts, %v", calls, err)
	}
	calls = 0
	ips[1] = netip.MustParseAddr("127.0.0.1")
	if _, err := dialValidated(ctx, "tcp", "443", ips, dial); !errors.Is(err, errNonPublic) || calls != 0 {
		t.Fatal("mixed result was dialed")
	}
}

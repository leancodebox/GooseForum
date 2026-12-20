// Package endpoint pins network resolution for administrator-configured HTTP services.
package endpoint

import (
	"context"
	"errors"
	"net"
)

var ErrBlocked = errors.New("aiBlocked")

func Resolve(ctx context.Context, host string, localOnly bool) ([]net.IPAddr, error) {
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("aiNetwork")
	}
	for _, a := range ips {
		ip := a.IP
		if ip.IsPrivate() || ip.IsLoopback() {
			continue
		}
		v4 := ip.To4()
		if localOnly || !ip.IsGlobalUnicast() || v4 != nil && v4[0] == 100 && v4[1]&192 == 64 {
			return nil, ErrBlocked
		}
	}
	return ips, nil
}

func Dial(localOnly bool) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ips, err := Resolve(ctx, host, localOnly)
		if err != nil {
			return nil, err
		}
		var dialer net.Dialer
		for _, ip := range ips {
			var conn net.Conn
			conn, err = dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
		}
		return nil, err
	}
}

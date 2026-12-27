package util

import (
	"context"
	"net"
	"reflect"
	"sync"
	"testing"
)

func Test_UnitParseStringSliceToIPs(t *testing.T) {
	tests := []struct {
		name    string
		arg     []string
		want    []net.IP
		wantErr bool
	}{
		{
			name: "nil string slice must return no errors",
			arg:  nil,
			want: nil,
		},
		{
			name: "empty string slice must return no errors",
			arg:  []string{},
			want: nil,
		},
		{
			name: "single element slice with correct IP must succeed",
			arg:  []string{"10.10.10.10"},
			want: []net.IP{net.ParseIP("10.10.10.10")},
		},
		{
			name: "single element slice with correct IP list must succeed",
			arg:  []string{"10.10.10.10,10.10.10.11"},
			want: []net.IP{
				net.ParseIP("10.10.10.10"),
				net.ParseIP("10.10.10.11"),
			},
		},
		{
			name: "multi element slice with correct IP list must succeed",
			arg:  []string{"10.10.10.10,10.10.10.11", "10.10.10.12,10.10.10.13"},
			want: []net.IP{
				net.ParseIP("10.10.10.10"),
				net.ParseIP("10.10.10.11"),
				net.ParseIP("10.10.10.12"),
				net.ParseIP("10.10.10.13"),
			},
		},
		{
			name:    "single element slice with correct IP list with trailing comma must fail",
			arg:     []string{"10.10.10.10,"},
			want:    nil,
			wantErr: true,
		},
		{
			name:    "single element slice with incorrect IP (overflow) must fail",
			arg:     []string{"10.10.10.256"},
			want:    nil,
			wantErr: true,
		},
		{
			name:    "single element slice with incorrect IP (foreign symbols) must fail",
			arg:     []string{"xxx.yyy.zzz.www"},
			want:    nil,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				got, err := ParseStringSliceToIPs(tt.arg)
				if (err != nil) != tt.wantErr {
					t.Errorf("ParseStringSliceToIPs() error = %v, wantErr %v", err, tt.wantErr)
					return
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("ParseStringSliceToIPs() = %v, want %v", got, tt.want)
				}
			},
		)
	}
}

func Test_UnitParsePortProtocols(t *testing.T) {
	tests := []struct {
		name    string
		arg     []string
		want    []string
		wantErr bool
	}{
		{name: "nil slice returns no ports", arg: nil, want: nil},
		{name: "empty values are skipped", arg: []string{""}, want: nil},
		{name: "protocol defaults to TCP", arg: []string{"6443"}, want: []string{"6443/TCP"}},
		{name: "protocol is converted to upper case", arg: []string{"8472/udp", "6443/Tcp", "38412/sctp"}, want: []string{"38412/SCTP", "6443/TCP", "8472/UDP"}},
		{name: "duplicates are removed", arg: []string{"6443", "6443/tcp", "6443/TCP"}, want: []string{"6443/TCP"}},
		{name: "port zero is rejected", arg: []string{"0/TCP"}, wantErr: true},
		{name: "port above 65535 is rejected", arg: []string{"65536"}, wantErr: true},
		{name: "port name is rejected", arg: []string{"https/TCP"}, wantErr: true},
		{name: "port range is rejected", arg: []string{"6443-6444/TCP"}, wantErr: true},
		{name: "unknown protocol is rejected", arg: []string{"6443/icmp"}, wantErr: true},
		{name: "missing protocol after separator is rejected", arg: []string{"6443/"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePortProtocols(tt.arg)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParsePortProtocols() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParsePortProtocols() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMultiListenerCloseIsIdempotent(t *testing.T) {
	ln, err := ListenWithLoopback(context.Background(), "127.0.0.1", "0")
	if err != nil {
		t.Fatalf("ListenWithLoopback: %v", err)
	}
	if _, ok := ln.(*multiListener); !ok {
		t.Fatalf("ListenWithLoopback returned %T, want *multiListener", ln)
	}

	if err := ln.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := ln.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := ln.Close(); err != nil {
				t.Errorf("concurrent Close: %v", err)
			}
		}()
	}
	wg.Wait()
}

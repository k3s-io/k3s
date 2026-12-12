//go:build linux

package etcd

import "github.com/k3s-io/k3s/pkg/daemons/executor"

var socketOpts = executor.ETCDSocketOpts{
	ReuseAddress: true,
	ReusePort:    true,
}

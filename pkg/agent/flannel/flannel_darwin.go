//go:build darwin

package flannel

import (
	"context"
	"sync"

	daemonconfig "github.com/k3s-io/k3s/pkg/daemons/config"
	"github.com/sirupsen/logrus"
)

const (
	BackendNone            = "none"
	BackendVXLAN           = "vxlan"
	BackendHostGW          = "host-gw"
	BackendWireguardNative = "wireguard-native"
	BackendTailscale       = "tailscale"
)

func Prepare(ctx context.Context, nodeConfig *daemonconfig.Node) error {
	logrus.Warnf("Skipping flannel preparation, flannel is not supported on darwin")
	return nil
}

func Run(ctx context.Context, wg *sync.WaitGroup, nodeConfig *daemonconfig.Node) error {
	logrus.Warnf("Skipping flannel start, flannel is not supported on darwin")
	return nil
}

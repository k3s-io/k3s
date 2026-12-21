//go:build darwin

package containerd

import (
	"errors"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/k3s-io/k3s/pkg/agent/templates"
	"github.com/k3s-io/k3s/pkg/daemons/config"
	"github.com/k3s-io/k3s/pkg/version"
	"k8s.io/cri-client/pkg/util"
)

const socketPrefix = "unix://"

// hostDirectory returns the name of the host dir for a given registry.
// This is a no-op on unix, as all possible host:port strings are valid paths.
func hostDirectory(host string) string {
	return host
}

func getContainerdArgs(cfg *config.Node) []string {
	args := []string{
		"containerd",
		"-c", cfg.Containerd.Config,
	}

	if cfg.Containerd.ConfigVersion < 3 {
		args = append(args,
			"-a", cfg.Containerd.Address,
			"--state", cfg.Containerd.State,
			"--root", cfg.Containerd.Root,
		)
	}
	return args
}

// SetupContainerdConfig generates the containerd.toml, using a template combined with various
// runtime configurations and registry mirror settings provided by the administrator.
// cgroups and selinux are not supported on darwin, so they are always disabled.
func SetupContainerdConfig(cfg *config.Node) error {
	cfg.AgentConfig.Systemd = false

	containerdConfig := templates.ContainerdConfig{
		NodeConfig:            cfg,
		DisableCgroup:         true,
		SystemdCgroup:         false,
		IsRunningInUserNS:     false,
		EnableUnprivileged:    false,
		NonrootDevices:        cfg.Containerd.NonrootDevices,
		PrivateRegistryConfig: cfg.AgentConfig.Registry,
		ExtraRuntimes:         nil,
		Program:               version.Program,
		NoDefaultEndpoint:     cfg.Containerd.NoDefault,
	}

	if err := writeContainerdConfig(cfg, containerdConfig); err != nil {
		return err
	}

	return writeContainerdHosts(cfg, containerdConfig)
}

func Client(address string) (*containerd.Client, error) {
	addr, _, err := util.GetAddressAndDialer(socketPrefix + address)
	if err != nil {
		return nil, err
	}

	return containerd.New(addr)
}

func OverlaySupported(root string) error {
	return errors.New("overlayfs snapshotter is not supported on darwin")
}

func FuseoverlayfsSupported(root string) error {
	return errors.New("fuse-overlayfs snapshotter is not supported on darwin")
}

func StargzSupported(root string) error {
	return errors.New("stargz snapshotter is not supported on darwin")
}

func NixSupported(root string) error {
	return errors.New("nix snapshotter is not supported on darwin")
}

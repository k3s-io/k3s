package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/k3s-io/k3s/pkg/datadir"
	"github.com/k3s-io/k3s/pkg/version"
)

func Test_UnitFindPreferBundledBin(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want bool
	}{
		{
			name: "Single argument",
			args: []string{"--prefer-bundled-bin"},
			want: true,
		},
		{
			name: "no argument",
			args: []string{""},
			want: false,
		},
		{
			name: "Argument with equal true",
			args: []string{"--prefer-bundled-bin=true"},
			want: true,
		},
		{
			name: "Argument with equal false",
			args: []string{"--prefer-bundled-bin=false"},
			want: false,
		},
		{
			name: "Argument with equal 1",
			args: []string{"--prefer-bundled-bin=1"},
			want: true,
		},
		{
			name: "Argument with equal 0",
			args: []string{"--prefer-bundled-bin=0"},
			want: false,
		},
		{
			name: "Multiple arguments",
			args: []string{"--abcd", "--prefer-bundled-bin", "--efgh"},
			want: true,
		},
		{
			name: "Repeated arguments",
			args: []string{"--abcd", "--prefer-bundled-bin=false", "--prefer-bundled-bin"},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := findPreferBundledBin(tt.args); got != tt.want {
				t.Errorf("findPreferBundledBin() = %+v\nWant = %+v", got, tt.want)
			}
		})
	}
}

func Test_UnitFindDataDir(t *testing.T) {
	t.Setenv(version.ProgramUpper+"_DATA_DIR", "")
	t.Setenv(version.ProgramUpper+"_CONFIG_FILE", filepath.Join(t.TempDir(), "nonexistent.yaml"))
	defaultDataDir, err := datadir.Resolve("")
	if err != nil {
		t.Fatalf("failed to resolve default data dir: %v", err)
	}

	tests := []struct {
		name       string
		args       []string
		envDataDir string
		config     string
		want       string
	}{
		{
			name: "kubectl get node",
			args: []string{"k3s", "kubectl", "get", "node"},
			want: defaultDataDir,
		},
		{
			name: "kubectl get node -o wide",
			args: []string{"k3s", "kubectl", "get", "node", "-o", "wide"},
			want: defaultDataDir,
		},
		{
			name: "kubectl get node -owide",
			args: []string{"k3s", "kubectl", "get", "node", "-owide"},
			want: defaultDataDir,
		},
		{
			name: "kubectl get node -owide via symlink alias",
			args: []string{"kubectl", "get", "node", "-owide"},
			want: defaultDataDir,
		},
		{
			name:       "kubectl get node -owide with env data-dir",
			args:       []string{"k3s", "kubectl", "get", "node", "-owide"},
			envDataDir: "/tmp/k3s-env-data",
			want:       "/tmp/k3s-env-data",
		},
		{
			name:   "kubectl get node -owide with config file data-dir",
			args:   []string{"k3s", "kubectl", "get", "node", "-owide"},
			config: "data-dir: /tmp/k3s-config-data\n",
			want:   "/tmp/k3s-config-data",
		},
		{
			name:   "crictl with config file data-dir",
			args:   []string{"k3s", "crictl", "ps", "-a"},
			config: "data-dir: /tmp/k3s-config-data\n",
			want:   "/tmp/k3s-config-data",
		},
		{
			name:   "kubectl get node -owide with global debug flag and config file data-dir",
			args:   []string{"k3s", "--debug", "kubectl", "get", "node", "-owide"},
			config: "data-dir: /tmp/k3s-config-data\n",
			want:   "/tmp/k3s-config-data",
		},
		{
			name: "kubectl get node -owide with global data-dir flag",
			args: []string{"k3s", "--data-dir", "/tmp/k3s-global-data", "kubectl", "get", "node", "-owide"},
			want: "/tmp/k3s-global-data",
		},
		{
			name: "kubectl get node -owide with global data-dir shorthand",
			args: []string{"k3s", "-d", "/tmp/k3s-global-data", "kubectl", "get", "node", "-owide"},
			want: "/tmp/k3s-global-data",
		},
		{
			name: "kubectl get node -owide with global data-dir equals flag",
			args: []string{"k3s", "--data-dir=/tmp/k3s-global-data", "kubectl", "get", "node", "-owide"},
			want: "/tmp/k3s-global-data",
		},
		{
			name: "server with data-dir flag",
			args: []string{"k3s", "server", "--data-dir", "/tmp/k3s-server-data"},
			want: "/tmp/k3s-server-data",
		},
		{
			name: "server with data-dir shorthand",
			args: []string{"k3s", "server", "-d", "/tmp/k3s-server-data"},
			want: "/tmp/k3s-server-data",
		},
		{
			name:       "server with env data-dir",
			args:       []string{"k3s", "server"},
			envDataDir: "/tmp/k3s-env-data",
			want:       "/tmp/k3s-env-data",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(version.ProgramUpper+"_DATA_DIR", tt.envDataDir)
			configFile := filepath.Join(t.TempDir(), "config.yaml")
			if tt.config != "" {
				if err := os.WriteFile(configFile, []byte(tt.config), 0600); err != nil {
					t.Fatalf("failed to write config file: %v", err)
				}
			}
			t.Setenv(version.ProgramUpper+"_CONFIG_FILE", configFile)
			if got := findDataDir(tt.args); got != tt.want {
				t.Errorf("findDataDir(%v) = %q\nWant = %q", tt.args, got, tt.want)
			}
		})
	}
}

func Test_UnitFindDebug(t *testing.T) {
	t.Setenv(version.ProgramUpper+"_DEBUG", "")
	t.Setenv(version.ProgramUpper+"_CONFIG_FILE", filepath.Join(t.TempDir(), "nonexistent.yaml"))

	tests := []struct {
		name     string
		args     []string
		envDebug string
		config   string
		want     bool
	}{
		{
			name: "kubectl --debug is ignored",
			args: []string{"k3s", "kubectl", "get", "node", "--debug"},
			want: false,
		},
		{
			name: "kubectl with global debug flag",
			args: []string{"k3s", "--debug", "kubectl", "get", "node"},
			want: true,
		},
		{
			name: "server --debug",
			args: []string{"k3s", "server", "--debug"},
			want: true,
		},
		{
			name:     "env debug",
			args:     []string{"k3s", "kubectl", "get", "node"},
			envDebug: "true",
			want:     true,
		},
		{
			name:   "config file debug",
			args:   []string{"k3s", "kubectl", "get", "node"},
			config: "debug: true\n",
			want:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(version.ProgramUpper+"_DEBUG", tt.envDebug)
			configFile := filepath.Join(t.TempDir(), "config.yaml")
			if tt.config != "" {
				if err := os.WriteFile(configFile, []byte(tt.config), 0600); err != nil {
					t.Fatalf("failed to write config file: %v", err)
				}
			}
			t.Setenv(version.ProgramUpper+"_CONFIG_FILE", configFile)
			if got := findDebug(tt.args); got != tt.want {
				t.Errorf("findDebug(%v) = %v\nWant = %v", tt.args, got, tt.want)
			}
		})
	}
}

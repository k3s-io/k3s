package main

import (
	"flag"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"testing"

	"github.com/k3s-io/k3s/tests"
	"github.com/k3s-io/k3s/tests/docker"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
)

const (
	migrated = "migrated bootstrap key"
	remedy   = "start once with GODEBUG=fips140=on to migrate it"
)

var tc *docker.TestConfig
var ci = flag.Bool("ci", false, "running on CI")

func Test_DockerFIPSMigration(t *testing.T) {
	flag.Parse()
	RegisterFailHandler(Fail)
	RunSpecs(t, "FIPS Migration Docker Test Suite")
}

// setMode writes the mode into the server's environment file, and restarts it.
// An empty mode leaves GODEBUG unset.
func setMode(mode string) {
	for _, server := range tc.Servers {
		cmd := "sed -i '/^GODEBUG=/d' /etc/systemd/system/k3s.service.env"
		if mode != "" {
			cmd += "; echo 'GODEBUG=fips140=" + mode + "' >> /etc/systemd/system/k3s.service.env"
		}
		Expect(server.RunCmdOnNode(cmd)).Error().NotTo(HaveOccurred())
	}
	Expect(docker.RestartCluster(tc.Servers)).To(Succeed())
}

// logCount returns how many journal lines of the k3s unit on the node contain the pattern
func logCount(node docker.DockerNode, pattern string) int {
	out, err := node.RunCmdOnNode("journalctl -u k3s --no-pager | grep -c '" + pattern + "' || true")
	Expect(err).NotTo(HaveOccurred())
	n, err := strconv.Atoi(strings.TrimSpace(out))
	Expect(err).NotTo(HaveOccurred())
	return n
}

// nodeReady reports whether the named node has Ready=True, ignoring every other node
func nodeReady(name string) error {
	nodes, err := tests.ParseNodes(tc.KubeconfigFile)
	if err != nil {
		return err
	}
	for _, node := range nodes {
		if node.Name != name {
			continue
		}
		for _, condition := range node.Status.Conditions {
			if condition.Type == corev1.NodeReady && condition.Status == corev1.ConditionTrue {
				return nil
			}
		}
		return fmt.Errorf("node %s is not ready", name)
	}
	return fmt.Errorf("node %s not found", name)
}

// processGODEBUG reads GODEBUG from the environment of the running k3s process
func processGODEBUG(node docker.DockerNode, unit string) (string, error) {
	return node.RunCmdOnNode(`tr '\\0' '\\n' < /proc/\$(systemctl show -p MainPID --value ` + unit + `)/environ | grep ^GODEBUG=`)
}

var _ = Describe("FIPS Migration Tests", Ordered, func() {
	var legacyData bool

	Context("Setup Cluster", func() {
		It("should provision a server with fips140 unset", func() {
			var err error
			tc, err = docker.NewTestConfig(GinkgoTB(), "ghcr.io/rancher/systemd-node:v0.0.9")
			Expect(err).NotTo(HaveOccurred())
			// fips140=only rejects HMAC keys shorter than 112 bits, and the default test token is 12 characters
			tc.Token = fmt.Sprintf("%020d", rand.Int63n(1000000000000))
			Expect(tc.ProvisionServers(1)).To(Succeed())
			Expect(tc.CopyAndModifyKubeconfig()).To(Succeed())
			Eventually(func() error {
				return tests.CheckDefaultDeployments(tc.KubeconfigFile)
			}, "120s", "5s").Should(Succeed())
			Eventually(func() error {
				return tests.NodesReady(tc.KubeconfigFile, tc.GetNodeNames())
			}, "60s", "5s").Should(Succeed())
		})
	})

	Context("Refuse fips140=only before the migration", func() {
		It("does not start on legacy bootstrap data and names the remedy", func() {
			cmd := "sed -i '/^GODEBUG=/d' /etc/systemd/system/k3s.service.env; echo 'GODEBUG=fips140=only' >> /etc/systemd/system/k3s.service.env; systemctl restart k3s --no-block"
			Expect(tc.Servers[0].RunCmdOnNode(cmd)).Error().NotTo(HaveOccurred())
			// a build whose default is fips140=on writes the bootstrap data as SHA-256 on first start, so the server comes up
			Eventually(func() bool {
				return logCount(tc.Servers[0], remedy) > 0 || nodeReady(tc.GetServerNames()[0]) == nil
			}, "90s", "5s").Should(BeTrue(), "a server started under fips140=only must either run or say how to migrate its legacy bootstrap data")
			legacyData = logCount(tc.Servers[0], remedy) > 0
			if legacyData {
				Expect(tc.Servers[0].RunCmdOnNode("systemctl stop k3s; systemctl reset-failed k3s")).Error().NotTo(HaveOccurred())
			}
		})
	})

	Context("Enable fips140=on", func() {
		It("restarts and the cluster stays ready", func() {
			setMode("on")
			Eventually(func() error {
				return tests.CheckDefaultDeployments(tc.KubeconfigFile)
			}, "180s", "5s").Should(Succeed())
			Eventually(func() error {
				return tests.NodesReady(tc.KubeconfigFile, tc.GetNodeNames())
			}, "120s", "5s").Should(Succeed())
		})
		It("migrates the bootstrap data before fips140=only", func() {
			if !legacyData {
				Skip("the bootstrap data was written as SHA-256 on first start, there is nothing to migrate")
			}
			// the migration retries once a minute
			Eventually(func() int {
				return logCount(tc.Servers[0], migrated)
			}, "120s", "5s").Should(BeNumerically(">", 0), "the bootstrap data was not rewritten to SHA-256 under fips140=on, so fips140=only cannot read it")
		})
	})

	Context("Enable fips140=only", func() {
		It("restarts the server and it becomes ready", func() {
			setMode("only")
			Eventually(func() error {
				return tests.CheckDefaultDeployments(tc.KubeconfigFile)
			}, "180s", "5s").Should(Succeed())
			Eventually(func() error {
				return nodeReady(tc.GetServerNames()[0])
			}, "120s", "5s").Should(Succeed())
		})
		It("runs the server in the requested mode", func() {
			for _, server := range tc.Servers {
				Expect(processGODEBUG(server, "k3s")).To(ContainSubstring("fips140=only"))
			}
		})
	})

	Context("Return to fips140=on", func() {
		It("stays joined after returning to fips140=on", func() {
			setMode("on")
			Eventually(func() error {
				return tests.NodesReady(tc.KubeconfigFile, tc.GetNodeNames())
			}, "180s", "5s").Should(Succeed())
		})
	})
})

var failed bool
var _ = AfterEach(func() {
	failed = failed || CurrentSpecReport().Failed()
})

var _ = AfterSuite(func() {
	if failed {
		AddReportEntry("journald-logs", docker.TailJournalLogs(1000, append(tc.Servers, tc.Agents...)))
	}
	if *ci || (tc != nil && !failed) {
		Expect(tc.Cleanup()).To(Succeed())
	}
})

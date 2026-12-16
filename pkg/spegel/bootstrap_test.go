package spegel

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/k3s-io/k3s/pkg/clientaccess"
	"github.com/k3s-io/k3s/pkg/version"
	libp2pcrypto "github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/rancher/dynamiclistener/cert"
	"github.com/rancher/dynamiclistener/factory"
)

func Test_UnitAgentBootstrapper_GetValidatesTokenLazily(t *testing.T) {
	peerAddr := newTestPeerAddr(t)
	server, ready, caPEM := newBootstrapTestServer(t, peerAddr)
	token, err := clientaccess.FormatTokenBytes("agent:token", caPEM)
	if err != nil {
		t.Fatal(err)
	}
	b := newAgentBootstrapper(t, server.URL, token)

	if _, err := b.Get(context.Background()); err == nil {
		t.Fatal("expected Get to fail while the server is unreachable")
	}

	ready.Store(true)
	addrs, err := b.Get(context.Background())
	if err != nil {
		t.Fatalf("Get after server became ready: %v", err)
	}
	if len(addrs) != 1 || len(addrs[0].Addrs) != 1 || fmt.Sprintf("%s/p2p/%s", addrs[0].Addrs[0], addrs[0].ID) != peerAddr {
		t.Fatalf("expected peer %s, got %v", peerAddr, addrs)
	}
}

func Test_UnitAgentBootstrapper_RunDoesNotFailWithoutServer(t *testing.T) {
	peerAddr := newTestPeerAddr(t)
	server, _, caPEM := newBootstrapTestServer(t, peerAddr)
	token, err := clientaccess.FormatTokenBytes("agent:token", caPEM)
	if err != nil {
		t.Fatal(err)
	}
	b := newAgentBootstrapper(t, server.URL, token)
	t.Setenv("NODE_NAME", "")

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- b.Run(ctx, peer.AddrInfo{})
	}()

	select {
	case err := <-errCh:
		t.Fatalf("Run returned while the server was unreachable: %v", err)
	case <-time.After(500 * time.Millisecond):
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Run returned error after context cancel: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after context cancel")
	}
}

func newAgentBootstrapper(t *testing.T, serverURL, token string) *agentBootstrapper {
	t.Helper()
	dataDir := t.TempDir()
	agentDir := filepath.Join(dataDir, "agent")
	if err := os.MkdirAll(agentDir, 0700); err != nil {
		t.Fatal(err)
	}
	kubeconfig := `apiVersion: v1
kind: Config
clusters:
- cluster:
    server: https://127.0.0.1:6443
  name: test
contexts:
- context:
    cluster: test
    user: test
  name: test
current-context: test
users:
- name: test
  user:
    token: test
`
	if err := os.WriteFile(filepath.Join(agentDir, "kubelet.kubeconfig"), []byte(kubeconfig), 0600); err != nil {
		t.Fatal(err)
	}
	return NewAgentBootstrapper(serverURL, token, dataDir).(*agentBootstrapper)
}

func newTestPeerAddr(t *testing.T) string {
	t.Helper()
	_, pub, err := libp2pcrypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id, err := peer.IDFromPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("/ip4/127.0.0.1/tcp/5001/p2p/%s", id)
}

func newBootstrapTestServer(t *testing.T, peerAddr string) (*httptest.Server, *atomic.Bool, []byte) {
	t.Helper()
	var ready atomic.Bool
	var caPEM []byte
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ready.Load() {
			http.Error(w, "server not ready", http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/cacerts":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write(caPEM)
		case "/v1-" + version.Program + "/p2p":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, "[%q]", peerAddr)
		default:
			http.NotFound(w, r)
		}
	}))

	caCert, caKey, err := factory.GenCA()
	if err != nil {
		t.Fatal(err)
	}
	cfg := cert.Config{
		CommonName:   "localhost",
		Organization: []string{"testing"},
		Usages:       []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		AltNames: cert.AltNames{
			DNSNames: []string{"localhost"},
			IPs:      []net.IP{net.IPv4(127, 0, 0, 1)},
		},
	}
	serverCert, err := cert.NewSignedCert(cfg, caKey, caCert, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caCert.Raw})
	server.TLS = &tls.Config{
		Certificates: []tls.Certificate{
			{Certificate: [][]byte{serverCert.Raw}, Leaf: serverCert, PrivateKey: caKey},
			{Certificate: [][]byte{caCert.Raw}, Leaf: caCert},
		},
	}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, &ready, caPEM
}

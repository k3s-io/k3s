package config

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func Test_UnitgetNodeNamedCrtFallback(t *testing.T) {
	for _, test := range []struct {
		name           string
		withClientCert bool
		wantClientCert []bool
	}{
		{name: "stale client certificate", withClientCert: true, wantClientCert: []bool{true, false}},
		{name: "token only", wantClientCert: []bool{false}},
	} {
		t.Run(test.name, func(t *testing.T) {
			csr := []byte("certificate signing request")
			var mu sync.Mutex
			var clientCert []bool
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read request body: %v", err)
				}
				if !reflect.DeepEqual(body, csr) {
					t.Errorf("request body = %q, want CSR %q", body, csr)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer join-token" {
					t.Errorf("authorization = %q, want bearer token", got)
				}

				withCert := len(r.TLS.PeerCertificates) != 0
				mu.Lock()
				clientCert = append(clientCert, withCert)
				mu.Unlock()
				if withCert {
					w.Header().Set("Connection", "close")
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				_, _ = w.Write([]byte("issued certificate"))
			}))
			server.TLS = &tls.Config{ClientAuth: tls.RequestClientCert}
			server.StartTLS()
			t.Cleanup(server.Close)

			client := server.Client()
			if test.withClientCert {
				client.Transport.(*http.Transport).TLSClientConfig.Certificates = []tls.Certificate{server.TLS.Certificates[0]}
			}
			passwordFile := filepath.Join(t.TempDir(), "node-password")
			if err := os.WriteFile(passwordFile, []byte("password"), 0600); err != nil {
				t.Fatal(err)
			}

			got, err := getNodeNamedCrt("agent-node", nil, passwordFile, csr)(server.URL, client, "", "", "join-token")
			if err != nil {
				t.Fatalf("get node certificate: %v", err)
			}
			if string(got) != "issued certificate" {
				t.Errorf("certificate = %q, want issued certificate", got)
			}
			mu.Lock()
			defer mu.Unlock()
			if !reflect.DeepEqual(clientCert, test.wantClientCert) {
				t.Errorf("client certificate on requests = %v, want %v", clientCert, test.wantClientCert)
			}
		})
	}
}

package config

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func Test_UnitisValidResolvConf(t *testing.T) {
	tests := []struct {
		name           string
		fileContent    string
		expectedResult bool
	}{
		{name: "Valid ResolvConf", fileContent: "nameserver 8.8.8.8\nnameserver 2001:4860:4860::8888\n", expectedResult: true},
		{name: "Invalid ResolvConf", fileContent: "nameserver 999.999.999.999\nnameserver not.an.ip\n", expectedResult: false},
		{name: "No Nameserver", fileContent: "search example.com\n", expectedResult: false},
		{name: "One valid nameserver", fileContent: "test test.com\nnameserver 8.8.8.8", expectedResult: true},
		{name: "Non GlobalUnicast", fileContent: "nameserver ::1\nnameserver 169.254.0.1\nnameserver fe80::1\n", expectedResult: false},
		{name: "Instance Metadata", fileContent: "nameserver 169.254.169.254", expectedResult: true},
		{name: "Empty File", fileContent: "", expectedResult: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpfile, err := os.CreateTemp("", "resolv.conf")
			if err != nil {
				t.Fatal(err)
			}
			defer os.Remove(tmpfile.Name())

			if _, err := tmpfile.WriteString(tt.fileContent); err != nil {
				t.Errorf("error writing to file: %v with content: %v", tmpfile.Name(), tt.fileContent)
			}

			res := isValidResolvConf(tmpfile.Name())
			if res != tt.expectedResult {
				t.Errorf("isValidResolvConf(%s) = %v; want %v", tt.name, res, tt.expectedResult)
			}
		})
	}
}

// Test_UnitGetNodeNamedCrtRetry confirms that the CSR is sent again when the server
// rejects the client certificate and the request is retried with the token.
func Test_UnitGetNodeNamedCrtRetry(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.TLS.PeerCertificates) != 0 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		io.Copy(w, r.Body)
	}))
	server.TLS = &tls.Config{ClientAuth: tls.RequestClientCert}
	server.StartTLS()
	defer server.Close()

	client := server.Client()
	transport := client.Transport.(*http.Transport)
	transport.DisableKeepAlives = true
	transport.TLSClientConfig.Certificates = server.TLS.Certificates

	request := getNodeNamedCrt("node", nil, filepath.Join(t.TempDir(), "password"), []byte("csr"))
	body, err := request(server.URL, client, "", "", "token")
	if err != nil {
		t.Fatalf("getNodeNamedCrt() error = %v", err)
	}
	if string(body) != "csr" {
		t.Errorf("server received body %q on retry; want %q", body, "csr")
	}
}

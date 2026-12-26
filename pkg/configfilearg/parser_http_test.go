package configfilearg

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func Test_UnitReadConfigFileData_HTTPStatus(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{name: "ok", status: http.StatusOK, body: "token: abc\n"},
		{name: "not found", status: http.StatusNotFound, body: "404: Not Found\n", wantErr: true},
		{name: "server error", status: http.StatusInternalServerError, body: "boom\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			got, err := readConfigFileData(srv.URL + "/config.yaml")
			if (err != nil) != tt.wantErr {
				t.Fatalf("readConfigFileData() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && string(got) != tt.body {
				t.Errorf("readConfigFileData() = %q, want %q", got, tt.body)
			}
		})
	}
}

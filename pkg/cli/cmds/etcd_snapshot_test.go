package cmds

import (
	"testing"
	"time"
)

func TestValidateEtcdSnapshotOptions(t *testing.T) {
	tests := []struct {
		name         string
		retentionSet bool
		cfg          Server
		wantErr      bool
	}{
		{name: "defaults", cfg: Server{EtcdSnapshotRetention: 5}},
		{name: "zero retention disables pruning", retentionSet: true, cfg: Server{EtcdSnapshotRetention: 0}},
		{name: "negative retention", retentionSet: true, cfg: Server{EtcdSnapshotRetention: -1}, wantErr: true},
		{name: "s3 defaults", cfg: Server{EtcdS3: true, EtcdS3Timeout: 5 * time.Minute, EtcdS3Retention: 5}},
		{name: "zero s3 retention disables pruning", cfg: Server{EtcdS3: true, EtcdS3Timeout: time.Minute, EtcdS3Retention: 0}},
		{name: "zero s3 timeout", cfg: Server{EtcdS3: true, EtcdS3Timeout: 0, EtcdS3Retention: 5}, wantErr: true},
		{name: "negative s3 timeout", cfg: Server{EtcdS3: true, EtcdS3Timeout: -time.Minute, EtcdS3Retention: 5}, wantErr: true},
		{name: "negative s3 retention", cfg: Server{EtcdS3: true, EtcdS3Timeout: time.Minute, EtcdS3Retention: -2}, wantErr: true},
		{name: "s3 values ignored when s3 disabled", cfg: Server{EtcdS3Timeout: 0, EtcdS3Retention: -1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateEtcdSnapshotOptions(tt.retentionSet, &tt.cfg)
			if tt.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}

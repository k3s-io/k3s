package spegel

import (
	"context"
	"os"
	"strconv"

	"github.com/k3s-io/k3s/pkg/version"
	"github.com/opencontainers/go-digest"
	"github.com/sirupsen/logrus"
	"github.com/spegel-org/spegel/pkg/oci"
	"github.com/spegel-org/spegel/pkg/routing"
)

var (
	// P2pEnableTagsEnv controls tag requests and advertisements. When false it also disables latest.
	P2pEnableTagsEnv   = version.ProgramUpper + "_P2P_ENABLE_TAGS"
	P2pEnableLatestEnv = version.ProgramUpper + "_P2P_ENABLE_LATEST"
)

type tagFilter struct {
	enableTags   bool
	enableLatest bool
}

func tagFilterFromEnv() tagFilter {
	return tagFilter{
		enableTags:   p2pBoolEnv(P2pEnableTagsEnv, true),
		enableLatest: p2pBoolEnv(P2pEnableLatestEnv, false),
	}
}

func p2pBoolEnv(name string, defaultValue bool) bool {
	if value := os.Getenv(name); value != "" {
		if enabled, err := strconv.ParseBool(value); err == nil {
			return enabled
		}
		logrus.Warnf("Invalid %s value; using default %v", name, defaultValue)
	}
	return defaultValue
}

func (f tagFilter) Matches(ref oci.Reference) bool {
	return ref.Tag != "" && (!f.enableTags || (ref.Tag == oci.DefaultTag && !f.enableLatest))
}

// Spegel v0.8.3 applies containerd filters to the initial image list, but
// live image events can still produce tag keys. Filter both kinds of updates
// sent by routing.Sync when tag sharing is disabled.
type digestOnlyRouter struct {
	routing.Router
}

func (r digestOnlyRouter) Advertise(ctx context.Context, keys []string) error {
	return r.Router.Advertise(ctx, digestKeys(keys))
}

func (r digestOnlyRouter) Withdraw(ctx context.Context, keys []string) error {
	return r.Router.Withdraw(ctx, digestKeys(keys))
}

func digestKeys(keys []string) []string {
	var digests []string
	for _, key := range keys {
		if _, err := digest.Parse(key); err == nil {
			digests = append(digests, key)
		}
	}
	return digests
}

package spegel

import (
	"context"
	"os"
	"regexp"
	"strconv"

	"github.com/k3s-io/k3s/pkg/version"
	"github.com/opencontainers/go-digest"
	"github.com/sirupsen/logrus"
	"github.com/spegel-org/spegel/pkg/oci"
	"github.com/spegel-org/spegel/pkg/routing"
)

var (
	// P2pEnableResolveEnv controls tag requests and advertisements. When false it also disables latest.
	P2pEnableResolveEnv = version.ProgramUpper + "_P2P_ENABLE_RESOLVE"
	P2pEnableLatestEnv  = version.ProgramUpper + "_P2P_ENABLE_LATEST"
	// P2pRegistryFilterEnv holds a regular expression matched against the entire
	// registry/repository:tag reference. Spegel neither advertises nor resolves matching tags.
	P2pRegistryFilterEnv = version.ProgramUpper + "_P2P_REGISTRY_FILTER"
)

type tagFilter struct {
	enableTags   bool
	enableLatest bool
	blocklist    *regexp.Regexp
}

func tagFilterFromEnv() tagFilter {
	filter := tagFilter{
		enableTags:   p2pBoolEnv(P2pEnableResolveEnv, true),
		enableLatest: p2pBoolEnv(P2pEnableLatestEnv, false),
	}
	if value := os.Getenv(P2pRegistryFilterEnv); value != "" && filter.enableTags {
		pattern, err := regexp.Compile(value)
		if err != nil {
			logrus.Warnf("Invalid %s expression; disabling embedded registry tag resolution: %v", P2pRegistryFilterEnv, err)
			filter.enableTags = false
		} else {
			// Prefer a complete match even if an earlier alternative matches a prefix.
			pattern.Longest()
		}
		filter.blocklist = pattern
	}
	return filter
}

// TagResolutionEnabled reports whether containerd can use the embedded mirror for tags.
// Containerd capabilities apply to the entire endpoint; Spegel filters individual tags.
func TagResolutionEnabled() bool {
	return tagFilterFromEnv().enableTags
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
	if ref.Tag == "" || ref.Digest != "" {
		return false
	}
	if !f.enableTags || (ref.Tag == oci.DefaultTag && !f.enableLatest) {
		return true
	}
	if f.blocklist == nil {
		return false
	}
	name := ref.String()
	return f.blocklist.FindString(name) == name
}

// Spegel's containerd filters cover the initial list. Apply the same policy to
// routing keys from live image events so excluded tags are never advertised.
type tagFilteringRouter struct {
	routing.Router
	filters []oci.Filter
}

func (r tagFilteringRouter) Advertise(ctx context.Context, keys []string) error {
	return r.Router.Advertise(ctx, r.allowedKeys(keys))
}

func (r tagFilteringRouter) Withdraw(ctx context.Context, keys []string) error {
	return r.Router.Withdraw(ctx, r.allowedKeys(keys))
}

func (r tagFilteringRouter) allowedKeys(keys []string) []string {
	var allowed []string
	for _, key := range keys {
		if _, err := digest.Parse(key); err == nil {
			allowed = append(allowed, key)
			continue
		}
		if image, err := oci.ParseImage(key, oci.AllowTagOnly()); err == nil && !oci.MatchesFilter(image.Reference, r.filters) {
			allowed = append(allowed, key)
		}
	}
	return allowed
}

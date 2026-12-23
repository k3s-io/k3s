package spegel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-logr/logr"
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/spegel-org/spegel/pkg/oci"
	"github.com/spegel-org/spegel/pkg/registry"
	"github.com/spegel-org/spegel/pkg/routing"
	"github.com/spegel-org/spegel/pkg/store"
)

func Test_UnitRegistryTagResolution(t *testing.T) {
	const host = "registry.example:5000"
	manifest := digest.FromString("manifest")
	layer := digest.FromString("layer")
	provider := tagTestProvider{manifest: manifest}
	whitelist, err := oci.FilterForMirroredRegistries([]string{"https://" + host})
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name, tags, latest, blocklist string
		movingStatus, latestStatus    int
	}{
		{"defaults", "", "", "", http.StatusOK, http.StatusNotFound},
		{"latest enabled", "", "true", "", http.StatusOK, http.StatusOK},
		{"tags disabled", "false", "", "", http.StatusNotFound, http.StatusNotFound},
		{"tags disabled overrides latest", "false", "true", "", http.StatusNotFound, http.StatusNotFound},
		{"invalid values use defaults", "invalid", "invalid", "", http.StatusOK, http.StatusNotFound},
		{"blocklist rejects one full reference", "", "true", `registry\.example:5000/test/image:mainline`, http.StatusNotFound, http.StatusOK},
		{"blocklist ignores substring matches", "", "true", "mainline", http.StatusOK, http.StatusOK},
		{"disabled overrides blocklist", "false", "true", ".*", http.StatusNotFound, http.StatusNotFound},
		{"blocklist respects latest default", "", "", "other", http.StatusOK, http.StatusNotFound},
		{"unbalanced group", "", "true", "mainline)|latest(?:", http.StatusNotFound, http.StatusNotFound},
		{"literal to end", "", "true", `\Qregistry.example:5000/test/image:mainline`, http.StatusNotFound, http.StatusOK},
		{"shorter alternative first", "", "true", `registry[.]example:5000/test/image:(main|mainline)`, http.StatusNotFound, http.StatusOK},
		{"invalid blocklist disables tags", "", "true", "[", http.StatusNotFound, http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(P2pEnableResolveEnv, tt.tags)
			t.Setenv(P2pEnableLatestEnv, tt.latest)
			t.Setenv(P2pRegistryFilterEnv, tt.blocklist)
			// A nil router makes any unexpected peer lookup fail the test.
			reg, err := registry.NewRegistry(provider, nil, registry.WithRegistryFilters([]oci.Filter{*whitelist, tagFilterFromEnv()}))
			if err != nil {
				t.Fatal(err)
			}
			handler := reg.Handler(logr.Discard())
			for _, req := range []struct {
				path, host string
				want       int
			}{
				{"manifests/mainline", host, tt.movingStatus},
				{"manifests/latest", host, tt.latestStatus},
				{"manifests/" + manifest.String(), host, http.StatusOK},
				{"blobs/" + layer.String(), host, http.StatusOK},
				{"manifests/" + manifest.String(), "registry.example:5001", http.StatusNotFound},
			} {
				resp := httptest.NewRecorder()
				handler.ServeHTTP(resp, httptest.NewRequest(http.MethodHead, "/v2/test/image/"+req.path+"?ns="+req.host, nil))
				if resp.Code != req.want {
					t.Errorf("HEAD %s at %s returned %d, want %d", req.path, req.host, resp.Code, req.want)
				}
			}

			if tt.tags == "false" {
				req := httptest.NewRequest(http.MethodGet, "/v2/test/image/manifests/mainline?ns="+host, nil)
				req.Header.Set(registry.HeaderSpegelMirrored, "true")
				resp := httptest.NewRecorder()
				handler.ServeHTTP(resp, req)
				if resp.Code != http.StatusNotFound {
					t.Errorf("peer tag request returned %d, want 404", resp.Code)
				}
			}
		})
	}
}

type tagTestProvider struct {
	store.Provider
	manifest digest.Digest
}

func (p tagTestProvider) Resolve(context.Context, string) (digest.Digest, error) {
	return p.manifest, nil
}

func (p tagTestProvider) Descriptor(_ context.Context, dgst digest.Digest) (store.Descriptor, error) {
	mediaType := ocispec.MediaTypeImageLayer
	if dgst == p.manifest {
		mediaType = ocispec.MediaTypeImageManifest
	}
	return store.Descriptor{Digest: dgst, MediaType: mediaType, Size: 1}, nil
}

func Test_UnitDigestOnlyRouterSync(t *testing.T) {
	const initialTag = "registry.example:5000/test/image:mainline"
	const liveTag = "registry.example:5000/test/image:latest"
	manifest := digest.FromString("manifest")
	layer := digest.FromString("layer")
	deleted := digest.FromString("deleted")
	events := make(chan store.Event, 3)
	events <- store.Event{Type: store.CreateEvent, Reference: liveTag}
	events <- store.Event{Type: store.CreateEvent, Digest: layer}
	events <- store.Event{Type: store.DeleteEvent, Digest: deleted}
	close(events)
	watcher := tagTestWatcher{
		initial: []store.Event{
			{Type: store.CreateEvent, Reference: initialTag},
			{Type: store.CreateEvent, Digest: manifest},
			{Type: store.CreateEvent, Digest: deleted},
		},
		events: events,
	}
	router := routing.NewMemoryRouter(map[string][]routing.Peer{}, routing.Peer{Host: "test"})
	// Sync returns when the event channel closes.
	_ = routing.Sync(t.Context(), tagFilteringRouter{Router: router, filters: []oci.Filter{tagFilter{}}}, watcher)

	for _, key := range []string{manifest.String(), layer.String()} {
		if _, ok := router.Get(key); !ok {
			t.Errorf("digest %s was not advertised", key)
		}
	}
	for _, key := range []string{initialTag, liveTag, deleted.String()} {
		if _, ok := router.Get(key); ok {
			t.Errorf("unexpected advertisement for %s", key)
		}
	}
}

type tagTestWatcher struct {
	initial []store.Event
	events  <-chan store.Event
}

func (w tagTestWatcher) Watch(context.Context) ([]store.Event, <-chan store.Event, error) {
	return w.initial, w.events, nil
}

func Test_UnitSelectiveTagRouting(t *testing.T) {
	const initialTag = "registry.example:5000/test/image:v1"
	const liveTag = "registry.example:5000/test/image:v2"
	const foreignTag = "other.example:5000/test/image:v2"
	const rejectedTag = "registry.example:5000/other/image:v2"
	t.Setenv(P2pEnableResolveEnv, "true")
	t.Setenv(P2pEnableLatestEnv, "true")
	t.Setenv(P2pRegistryFilterEnv, `.*:5000/other/image:v[0-9]+`)
	layer := digest.FromString("layer")
	events := make(chan store.Event, 4)
	events <- store.Event{Type: store.CreateEvent, Reference: liveTag, Digest: layer}
	events <- store.Event{Type: store.CreateEvent, Reference: rejectedTag}
	events <- store.Event{Type: store.CreateEvent, Reference: foreignTag}
	events <- store.Event{Type: store.DeleteEvent, Reference: initialTag}
	close(events)
	watcher := tagTestWatcher{
		initial: []store.Event{{Type: store.CreateEvent, Reference: initialTag}},
		events:  events,
	}
	router := routing.NewMemoryRouter(map[string][]routing.Peer{}, routing.Peer{Host: "test"})
	filters := []oci.Filter{
		oci.RegistryWhitelistFilter{Whitelist: []string{"registry.example:5000"}},
		tagFilterFromEnv(),
	}
	_ = routing.Sync(t.Context(), tagFilteringRouter{Router: router, filters: filters}, watcher)

	for key, want := range map[string]bool{initialTag: false, liveTag: true, rejectedTag: false, foreignTag: false, layer.String(): true} {
		if _, got := router.Get(key); got != want {
			t.Errorf("advertised %s = %v, want %v", key, got, want)
		}
	}
}

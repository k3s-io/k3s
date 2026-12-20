package auth

import (
	"context"
	"testing"

	"k8s.io/apiserver/pkg/authentication/user"
	"k8s.io/apiserver/pkg/authorization/authorizer"
)

func Test_UnitRegistryAuthorizers(t *testing.T) {
	controller := &user.DefaultInfo{Name: "system:k3s-controller", Groups: []string{user.AllAuthenticated}}
	node := &user.DefaultInfo{Name: "system:node:agent-1", Groups: []string{user.NodesGroup, user.AllAuthenticated}}
	serviceAccount := &user.DefaultInfo{Name: "system:serviceaccount:default:default", Groups: []string{"system:serviceaccounts", user.AllAuthenticated}}
	groupMember := &user.DefaultInfo{Name: "mirror-client", Groups: []string{"k3s:embedded-registry", user.AllAuthenticated}}

	registryAuth, err := NewNonResourceAuthorizer(canAccessRegistry, "/v2/*")
	if err != nil {
		t.Fatalf("NewNonResourceAuthorizer() error = %v", err)
	}
	peerAuth, err := NewNonResourceAuthorizer(isNode, "/v1-k3s/p2p")
	if err != nil {
		t.Fatalf("NewNonResourceAuthorizer() error = %v", err)
	}

	tests := []struct {
		name string
		auth authorizer.Authorizer
		user user.Info
		path string
		want authorizer.Decision
	}{
		{name: "controller on registry path", auth: registryAuth, user: controller, path: "/v2/library/busybox/manifests/latest", want: authorizer.DecisionAllow},
		{name: "service account on registry path", auth: registryAuth, user: serviceAccount, path: "/v2/_catalog", want: authorizer.DecisionNoOpinion},
		{name: "node on registry path", auth: registryAuth, user: node, path: "/v2/_catalog", want: authorizer.DecisionNoOpinion},
		{name: "controller on other path", auth: registryAuth, user: controller, path: "/metrics", want: authorizer.DecisionNoOpinion},
		{name: "node on peer path", auth: peerAuth, user: node, path: "/v1-k3s/p2p", want: authorizer.DecisionAllow},
		{name: "service account on peer path", auth: peerAuth, user: serviceAccount, path: "/v1-k3s/p2p", want: authorizer.DecisionNoOpinion},
		{name: "group member on registry path", auth: registryAuth, user: groupMember, path: "/v2/_catalog", want: authorizer.DecisionAllow},
		{name: "group member on other path", auth: registryAuth, user: groupMember, path: "/metrics", want: authorizer.DecisionNoOpinion},
		{name: "group member on peer path", auth: peerAuth, user: groupMember, path: "/v1-k3s/p2p", want: authorizer.DecisionNoOpinion},
		{name: "controller on peer path", auth: peerAuth, user: controller, path: "/v1-k3s/p2p", want: authorizer.DecisionNoOpinion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := tt.auth.Authorize(context.Background(), authorizer.AttributesRecord{User: tt.user, Path: tt.path})
			if err != nil {
				t.Fatalf("Authorize() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Authorize() = %v, want %v", got, tt.want)
			}
		})
	}
}

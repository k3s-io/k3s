package authenticator

import (
	"strings"

	"github.com/k3s-io/k3s/pkg/authenticator/basicauth"
	"github.com/k3s-io/k3s/pkg/authenticator/static"
	"github.com/k3s-io/k3s/pkg/daemons/config"
	"github.com/k3s-io/k3s/pkg/version"
	"k8s.io/apiserver/pkg/authentication/authenticator"
	"k8s.io/apiserver/pkg/authentication/group"
	"k8s.io/apiserver/pkg/authentication/request/union"
	"k8s.io/apiserver/pkg/authentication/request/x509"
	"k8s.io/apiserver/pkg/authentication/user"
	"k8s.io/apiserver/pkg/server/dynamiccertificates"
)

func FromConfig(cfg *config.Control) (authenticator.Request, error) {
	var authenticators []authenticator.Request
	if cfg.Runtime.ServerToken != "" || cfg.Runtime.AgentToken != "" {
		users := map[user.Info]string{}
		if username, pass, ok := strings.Cut(cfg.Runtime.ServerToken, ":"); ok {
			users[&user.DefaultInfo{Name: username, UID: username, Groups: []string{version.Program + ":server"}}] = pass
		}
		if username, pass, ok := strings.Cut(cfg.Runtime.AgentToken, ":"); ok {
			users[&user.DefaultInfo{Name: username, UID: username, Groups: []string{version.Program + ":agent"}}] = pass
		}
		basicAuthenticator, err := static.NewStatic(users)
		if err != nil {
			return nil, err
		}
		authenticators = append(authenticators, basicauth.New(basicAuthenticator))
	}
	if clientCA := cfg.Runtime.ClientCA; clientCA != "" {
		ca, err := dynamiccertificates.NewDynamicCAContentFromFile("client-ca", clientCA)
		if err != nil {
			return nil, err
		}
		authenticators = append(authenticators, x509.NewDynamic(ca.VerifyOptions, x509.CommonNameUserConversion))
	}

	return Combine(authenticators...), nil
}

func Combine(auths ...authenticator.Request) authenticator.Request {
	var authenticators []authenticator.Request
	for _, auth := range auths {
		if auth != nil {
			authenticators = append(authenticators, auth)
		}
	}
	return group.NewAuthenticatedGroupAdder(union.New(authenticators...))
}

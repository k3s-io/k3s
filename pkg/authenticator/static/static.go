package static

import (
	"context"
	"fmt"

	"github.com/k3s-io/k3s/pkg/nodepassword"

	"k8s.io/apiserver/pkg/authentication/authenticator"
	"k8s.io/apiserver/pkg/authentication/user"
)

// PasswordAuthenticator authenticates users by password
type PasswordAuthenticator struct {
	users map[string]*userPasswordInfo
}

type userPasswordInfo struct {
	info user.Info
	hash string
}

// NewStatic returns a PasswordAuthenticator, populated from a map of user:password entries.
func NewStatic(userpass map[user.Info]string) (*PasswordAuthenticator, error) {
	users := make(map[string]*userPasswordInfo, len(userpass))
	for user, pass := range userpass {
		hash, err := nodepassword.Hasher.CreateHash(pass)
		if err != nil {
			return nil, fmt.Errorf("failed to hash password for username '%s': %v", user.GetName(), err)
		}
		users[user.GetName()] = &userPasswordInfo{
			info: user,
			hash: hash,
		}
	}

	return &PasswordAuthenticator{users}, nil
}

// AuthenticatePassword returns user info if authentication is successful, nil otherwise
func (a *PasswordAuthenticator) AuthenticatePassword(ctx context.Context, username, password string) (*authenticator.Response, bool, error) {
	user, ok := a.users[username]
	if !ok {
		return nil, false, nil
	}
	if err := nodepassword.Hasher.VerifyHash(user.hash, password); err != nil {
		return nil, false, nil
	}
	return &authenticator.Response{User: user.info}, true, nil
}

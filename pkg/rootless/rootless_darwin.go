//go:build darwin

package rootless

import "errors"

var Sock = ""

func Rootless(stateDir string, enableIPv6 bool) error {
	return errors.New("rootless is not supported on darwin")
}

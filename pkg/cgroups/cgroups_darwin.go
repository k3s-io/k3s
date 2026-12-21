//go:build darwin

package cgroups

import "errors"

func Validate() error {
	return errors.New("cgroups are not supported on darwin")
}

func CheckCgroups() (kubeletRoot, runtimeRoot string, controllers map[string]bool) {
	return "", "", nil
}

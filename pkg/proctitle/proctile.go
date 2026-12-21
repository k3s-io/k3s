//go:build linux && cgo

package proctitle

import (
	"github.com/erikdubbelboer/gspt"
)

var SetProcTitle = gspt.SetProcTitle

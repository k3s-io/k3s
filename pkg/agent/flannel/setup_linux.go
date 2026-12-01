//go:build linux

package flannel

import "github.com/k3s-io/k3s/pkg/version"

var configDefaults = map[string]string{
	version.ProgramUpper + "_FLANNEL_VXLAN_VNI":            "1",
	version.ProgramUpper + "_FLANNEL_VXLAN_PORT":           "8472",
	version.ProgramUpper + "_FLANNEL_VXLAN_DIRECT_ROUTING": "false",
}

const (
	cniConf = `{
  "name":"cbr0",
  "cniVersion":"1.0.0",
  "plugins":[
    {
      "type":"flannel",
      "delegate":{
        "hairpinMode":true,
        "forceAddress":true,
        "isDefaultGateway":true
      }
    },
    {
      "type":"portmap",
      "capabilities":{
        "portMappings":true
      }
    },
    {
      "type":"bandwidth",
      "capabilities":{
        "bandwidth":true
      }
    }
  ]
}
`
)

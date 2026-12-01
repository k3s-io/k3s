//go:build windows

package flannel

import "github.com/k3s-io/k3s/pkg/version"

var configDefaults = map[string]string{
	version.ProgramUpper + "_FLANNEL_VXLAN_VNI":            "4096",
	version.ProgramUpper + "_FLANNEL_VXLAN_PORT":           "4789",
	version.ProgramUpper + "_FLANNEL_VXLAN_DIRECT_ROUTING": "false",
}

const (
	cniConf = `{
  "name":"flannel.4096",
  "cniVersion":"1.0.0",
  "plugins":[
    {
      "type":"flannel",
      "capabilities": {
        "portMappings": true,
        "dns": true
      },
      "delegate": {
        "type": "win-overlay",
        "apiVersion": 2,
        "Policies": [{
            "Name": "EndpointPolicy",
            "Value": {
                "Type": "OutBoundNAT",
                "Settings": {
                  "Exceptions": [
                    "%CLUSTER_CIDR%", "%SERVICE_CIDR%"
                  ]
                }
            }
        }, {
            "Name": "EndpointPolicy",
            "Value": {
                "Type": "SDNRoute",
                "Settings": {
                  "DestinationPrefix": "%SERVICE_CIDR%",
                  "NeedEncap": true
                }
            }
        }, {
            "name": "EndpointPolicy",
            "value": {
                "Type": "ProviderAddress",
                "Settings": {
                    "ProviderAddress": "%IPV4_ADDRESS%"
                }
            }
        }]
      }
    }
  ]
}
`
)

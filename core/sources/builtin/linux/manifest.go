package linux

import "github.com/playnux/core/plugins/api"

func (p *Provider) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion:  pluginapi.SupportedAPIVersion,
		ID:          "linux",
		Name:        "Local games",
		Version:     "1.0.0",
		Description: "System .desktop shortcuts and DRM-free folders.",
		Kind:        pluginapi.KindStore,
		Capabilities: []pluginapi.Capability{
			pluginapi.CapabilityLocalLibrary,
			pluginapi.CapabilityLibrary,
			pluginapi.CapabilityLaunch,
		},
	}
}

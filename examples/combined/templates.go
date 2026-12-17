// Package combined shares the reviewed single-host templates with the installer.
package combined

import "embed"

//go:embed agent.yaml starry-config.yaml kessoku-config.yaml
var Templates embed.FS

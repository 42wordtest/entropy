package experiments

import "embed"

//go:embed network-delay.yaml packet-loss.yaml cpu-stress.yaml
var Manifests embed.FS

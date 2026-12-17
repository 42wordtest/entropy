package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"text/tabwriter"
)

func init() {
	register(command{
		name: "experiments", summary: "Browse lab faults offline without injecting them",
		usage: "experiments [--json] [NAME]", run: runExperiments,
	})
}

type experiment struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Duration string `json:"duration"`
	Scope    string `json:"scope"`
	Risk     string `json:"risk"`
	Cleanup  string `json:"cleanup"`
}

const (
	checkTraffic = "Verify resource removal and successful payments after cleanup."
	checkPods    = "Verify resource removal and both account replicas Ready after cleanup."
)

var experimentCatalog = []experiment{
	{Name: "account-deny", Kind: "CiliumNetworkPolicy", Duration: "until deleted",
		Scope:   "Deny payment-service ingress to account-service",
		Risk:    "Other sources are broadly allowed. The deny has no expiry.",
		Cleanup: "Verify deletion of deny-payment-to-account in lab and confirm payments recover."},
	{Name: "cpu-stress", Kind: "StressChaos", Duration: "60s",
		Scope: "One account-service pod, two CPU workers at 100% load",
		Risk:  "CPU throttling can delay responses and probes.", Cleanup: checkPods},
	{Name: "dns", Kind: "DNSChaos", Duration: "60s",
		Scope: "All payment-service pods, DNS errors for account-service.lab.svc.cluster.local",
		Risk:  "New lookups can fail while reused connections mask the fault.", Cleanup: checkTraffic},
	{Name: "memory-pressure", Kind: "StressChaos", Duration: "60s",
		Scope: "One account-service pod, one 300MB allocation worker",
		Risk:  "An OOM kill is possible. Check termination reasons and events.", Cleanup: checkPods},
	{Name: "network-delay", Kind: "NetworkChaos", Duration: "60s",
		Scope: "All account-service pods, 2000ms outbound delay",
		Risk:  "All destinations can be affected, including probe responses.", Cleanup: checkTraffic},
	{Name: "packet-loss", Kind: "NetworkChaos", Duration: "60s",
		Scope: "All account-service pods, 20% outbound packet loss",
		Risk:  "Loss can affect unrelated clients and delay responses.", Cleanup: checkTraffic},
	{Name: "partition", Kind: "NetworkChaos", Duration: "60s",
		Scope: "All payment-service and account-service pods, both directions between services",
		Risk:  "All payments may fail. Circuit breakers can delay recovery.", Cleanup: checkTraffic},
	{Name: "pod-kill", Kind: "PodChaos", Duration: "one shot",
		Scope: "Terminate one account-service pod",
		Risk:  "In-flight requests can fail during replacement.", Cleanup: checkPods},
}

func runExperiments(_ context.Context, args []string, out, _ io.Writer) error {
	asJSON := len(args) > 0 && args[0] == "--json"
	if asJSON {
		args = args[1:]
	}
	if len(args) > 1 {
		return usageErrorf("expected experiments [--json] [NAME]")
	}
	items := experimentCatalog
	if len(args) == 1 {
		items = nil
		for _, e := range experimentCatalog {
			if e.Name == args[0] {
				items = []experiment{e}
				break
			}
		}
		if items == nil {
			return usageErrorf("unknown experiment %q. Run 'entropy experiments' to list names", args[0])
		}
	}
	if asJSON {
		return json.NewEncoder(out).Encode(items)
	}
	if len(args) == 1 {
		e := items[0]
		_, err := fmt.Fprintf(out, "%s (%s in lab)\nManifest  experiments/%s.yaml\nDuration  %s\nScope     %s\nRisk      %s\nCleanup   %s\n", e.Name, e.Kind, e.Name, e.Duration, e.Scope, e.Risk, e.Cleanup)
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tKIND\tDURATION\tSCOPE (lab)")
	for _, e := range items {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", e.Name, e.Kind, e.Duration, e.Scope)
	}
	return w.Flush()
}

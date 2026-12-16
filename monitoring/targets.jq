# Require every current replica to have a healthy scrape in its expected pool.
def active($pods):
  [$pods[0].items[] | select(.metadata.deletionTimestamp == null)];

def verify($pods; $pool):
  .data.activeTargets as $targets
  | $pods[] | .metadata.name as $pod
  | [$targets[] | select(.scrapePool == $pool and .labels.pod == $pod)] as $matches
  | if ($matches | length) == 0 then error("Missing scrape for \($pod) in \($pool)")
    elif any($matches[]; .health != "up") then
      error("Scrape failed for \($pod): \($matches | map(.lastError) | join(", "))")
    else "UP \($pod)" end;

if .status != "success" then error("Prometheus target request failed")
elif (active($agents) | length) == 0 then error("No Cilium agents found")
elif ([active($lab)[].metadata.labels.app] | unique) !=
     ["account-service","gateway","ledger-service","payment-service"] then
  error("Expected pods for all four lab services")
else
  verify(active($lab); "serviceMonitor/monitoring/lab-services/0"),
  verify(active($agents); "serviceMonitor/kube-system/hubble/0")
end

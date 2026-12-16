"""Check rendered lab releases and extract dashboard expressions for promtool."""
import json
from pathlib import Path
import sys

import jsonschema
import yaml


def documents(path):
    with path.open() as stream:
        return [doc for doc in yaml.safe_load_all(stream) if doc]


def require(condition, message):
    if not condition:
        raise ValueError(message)


def validate(directory):
    resources = {
        (doc["kind"], doc["metadata"]["name"]): doc
        for path in directory.glob("*.yaml")
        for doc in documents(path)
    }
    monitor = documents(Path("monitoring/service-monitor.yaml"))[0]
    selector = resources["Prometheus", "monitoring-kube-prometheus-prometheus"][
        "spec"
    ]["serviceMonitorSelector"]["matchLabels"]
    for target in [monitor, resources["ServiceMonitor", "hubble"]]:
        require(selector.items() <= target["metadata"]["labels"].items(),
                f"Unselected ServiceMonitor {target['metadata']['name']}")
    spec = monitor["spec"]
    require(spec["namespaceSelector"]["matchNames"] == ["lab"], "Unexpected namespace")
    endpoint = spec["endpoints"][0]
    require(endpoint["path"] == "/metrics", "Wrong metrics path")
    selector = spec["selector"]["matchExpressions"][0]
    services = {
        doc["metadata"]["labels"]["app"]: doc
        for path in Path("k8s").glob("*.yaml")
        for doc in documents(path) if doc["kind"] == "Service"
    }
    require(selector["key"] == "app" and selector["operator"] == "In"
            and set(selector["values"]) == services.keys(), "Service selector mismatch")
    for app, service in services.items():
        require(any(p["name"] == endpoint["port"] for p in service["spec"]["ports"]),
                f"Missing scrape port on {app}")
    print("Validated lab and Hubble ServiceMonitor selectors")

    for path in sorted(Path("experiments").glob("*.yaml")):
        fault = documents(path)[0]
        if fault["apiVersion"] != "chaos-mesh.org/v1alpha1":
            continue
        crd = resources["CustomResourceDefinition", fault["kind"].lower()+".chaos-mesh.org"]
        version = next(v for v in crd["spec"]["versions"] if v["name"] == "v1alpha1")
        jsonschema.Draft4Validator(version["schema"]["openAPIV3Schema"]).validate(fault)
        require(fault["metadata"]["namespace"] == "lab"
                and fault["spec"]["selector"]["namespaces"] == ["lab"],
                f"Unexpected fault scope in {path}")
        print(f"Validated {path} against rendered CRD")

    dashboard = json.loads(Path("monitoring/entropy.json").read_text())
    rules = [
        {"record": f"panel_{panel['id']}_{i}", "expr": target["expr"]}
        for panel in dashboard["panels"]
        for i, target in enumerate(panel["targets"])
    ]
    require(rules, "Empty dashboard")
    (directory / "dashboard-rules.yaml").write_text(
        yaml.safe_dump({"groups": [{"name": "entropy", "rules": rules}]}))


if __name__ == "__main__":
    validate(Path(sys.argv[1]))

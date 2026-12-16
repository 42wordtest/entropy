"""Render a reviewable Kustomize overlay from a GHCR release digest list."""
import re
import sys
from pathlib import Path

SERVICES = ("account-service", "gateway", "ledger-service", "payment-service")
REGISTRY = "ghcr.io/42wordtest/entropy/"
BASE = """apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: lab
resources:
  - ../../k8s
"""


def render(lines):
    images = {}
    for line in lines:
        if not line.strip():
            continue
        name, _, digest = line.strip().partition("@")
        service = name.removeprefix(REGISTRY)
        if (service not in SERVICES or name != REGISTRY + service or
                service in images or not re.fullmatch(r"sha256:[a-f0-9]{64}", digest)):
            raise ValueError(f"Unexpected or duplicate image: {name}")
        images[service] = digest
    if len(images) != len(SERVICES):
        raise ValueError("Expected one digest for each of the four services")
    return BASE + "images:\n" + "".join(
        f"  - name: {service}\n    newName: {REGISTRY}{service}\n    digest: {images[service]}\n"
        for service in SERVICES)


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("Usage: python3 scripts/gitops-release.py digests.txt")
    try:
        overlay = render(Path(sys.argv[1]).read_text().splitlines())
    except (OSError, ValueError) as err:
        sys.exit(str(err))
    Path("gitops/lab/Kustomization").write_text(overlay)

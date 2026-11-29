#!/usr/bin/env bash
# Scaffold a lab from labs/_template: hack/new-lab.sh <id> [track]
set -euo pipefail
id=${1:?usage: hack/new-lab.sh <id> [track]}
track=${2:-}; track=${track:-0-foundations}
cd "$(dirname "$0")/.."
[[ $id =~ ^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$ ]] || { echo "id must be 3-50 chars of a-z, 0-9 and '-'" >&2; exit 1; }
[ -e "labs/$id" ] && { echo "labs/$id already exists" >&2; exit 1; }
cp -R labs/_template "labs/$id"
sed -i.bak -e "s/^id: my-new-lab/id: $id/" -e "s/^track: 0-foundations /track: $track /" "labs/$id/lab.yaml"
rm -f "labs/$id/lab.yaml.bak"
echo "Created labs/$id. Next: edit labs/$id/lab.yaml, then run: make validate && make lab-test LAB=$id"
echo "First lab? Add your author page: cp labs/_authors/_template.yaml labs/_authors/<your-github-username>.yaml"

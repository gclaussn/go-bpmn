#!/usr/bin/env bash

set -e

if [ "$#" -ne 1 ]; then
  echo "arg #1 must be a release tag name" && exit 1
fi

RELEASE_TAG_NAME="$1"

# download release information
curl -L \
--create-dirs -o src/assets/release.json \
https://github.com/gclaussn/go-bpmn/releases/download/${RELEASE_TAG_NAME}/release.json

# download openapi.yaml
curl -L \
-o openapi.yaml \
https://github.com/gclaussn/go-bpmn/releases/download/${RELEASE_TAG_NAME}/go-bpmn-openapi.yaml

# build OpenAPI docs
npx --yes @redocly/cli@2.91.0 build-docs \
--title "go-bpmn HTTP API (${RELEASE_TAG_NAME})" \
--openapi.hidePropertiesPrefix=true \
--output openapi.html \
openapi.yaml

# generate CLI and daemon documentation
go run cmd/generate-docs/main.go

# build Github page
npm run build

# include OpenAPI docs
mv openapi.html ./.vitepress/dist/

# Docs

[VitePress](https://vitepress.dev/) based documentation.

## Develop

1. Fetch information about a go-bpmn release:

Specify the release tag:

```sh
export RELEASE_TAG_NAME="vX.Y.Z"
```

Run the following command to put a `release.json` file under `src/assets/`:

```sh
curl -L \
--create-dirs -o src/assets/release.json \
https://github.com/gclaussn/go-bpmn/releases/download/${RELEASE_TAG_NAME}/release.json
```

2. Generate CLI and daemon documentation:

```sh
go run cmd/generate-docs/main.go
```

3. Start the development server:

```sh
npm run dev
```

## Build

```sh
bash ./.github/workflows/build.sh ${RELEASE_TAG_NAME}
```

## Preview

To preview a built documentation, run:

```sh
npm run preview
```

## Release

- Update `GO_VERSION` in [publish.yml](.github/workflows/publish.yml)
- Update `GO_BPMN_VERSION` in [publish.yml](.github/workflows/publish.yml)
- Update go version in [go.mod](go.mod)
- Update `github.com/gclaussn/go-bpmn` version in [go.mod](go.mod)
- Run `go mod download`
- Run `go mod tidy`
- Update `go-bpmn-docs` version in [package.json](package.json) and [package-lock.json](package-lock.json)
- Merge changes into **gh-page** branch

---
title: "Installation"
description: "Install ss64 from a release, with go install, or from source."
weight: 20
---

## Prebuilt binaries

Every [release](https://github.com/tamnd/ss64-cli/releases) carries archives for Linux, macOS,
and Windows on amd64 and arm64, plus deb, rpm, and apk packages for Linux.
Download, unpack, put `ss64` on your `PATH`, done. The `checksums.txt`
on each release is signed with keyless [cosign](https://docs.sigstore.dev/) if
you want to verify before running.

## With Go

```bash
go install github.com/tamnd/ss64-cli/cmd/ss64@latest
```

That puts `ss64` in `$(go env GOPATH)/bin`, which is `~/go/bin` unless
you moved it. Make sure that directory is on your `PATH`.

## From source

```bash
git clone https://github.com/tamnd/ss64-cli
cd ss64-cli
make build        # produces ./bin/ss64
./bin/ss64 version
```

## Container image

```bash
docker run --rm ghcr.io/tamnd/ss64:latest --help
```

## Checking the install

```bash
ss64 version
```

prints the version and exits.

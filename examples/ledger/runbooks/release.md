---
title: "Svc release runbook"
type: runbook
status: active
created: 2026-12-09
updated: 2026-12-09
owners:
  - Pylos
applies_to: []
artifact: ""
components: [svc]
description: "Example runbook: the release flow for the example svc service."
tags: [runbook, example]
contract:
  stable:
    - kind: cli
      id: "go test svc"
      wrong_if: "the svc package fails go test, so no release may ship"
---

# Svc release runbook

## Overview

This example runbook ships the example `svc` service. One operator runs it in under ten minutes.

## Preconditions

- Go 1.27 or newer is on `PATH`.
- The `svc` project is registered in `manifests/pylos.yaml`.

## Steps

1. Prove the service builds and its tests pass: `go test svc`. The gate binds this command in frontmatter, so a renamed or removed test target trips `PYLON003` at lint time.

## Traps

- A gate id greps its last word inside the `svc` tree. `go test svc` greps `svc`; an id like `go test ./...` greps `./...` and matches nothing.

## Teardown

Record the release in the ledger: update the package doc `updated:` date, then run `pylos lint`.

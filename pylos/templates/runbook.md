---
title: "{{Runbook title}}"
type: runbook
status: active
created: YYYY-MM-DD
updated: YYYY-MM-DD
owners:
  - Pylos
ticket: []
applies_to: []
artifact: ""
components: []               # Registered project(s) the gates resolve against
description: ""
tags: [runbook]
contract:
  # stable entries are the machine-checkable gates: one per step that
  # must pass. kind: cli ids grep the last word inside the components
  # project tree; a renamed recipe trips PYLON003 before an execution does.
  stable: []
---

# {{Runbook title}}

## Overview

State what this procedure ships or changes, and when to run it. Name the operator and the expected duration.

## Preconditions

List the one-time machine state this procedure assumes: tools, paths, versions, credentials. Keep each item on one line.

## Steps

1. Do the first step. End the step with its gate: the command that proves it.

## Traps

Record only the traps that cost time and carry no ticket. Move traps that outlive the tool version into quirks/.

## Teardown

List what to stop, clean, or verify after the last step.

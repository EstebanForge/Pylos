---
title: "{{title}}"
type: stories
status: draft
created: YYYY-MM-DD
updated: YYYY-MM-DD
owners:
  - Pylos
source: ""
source_version: ""
source_updated: ""
description: ""
tags: [stories]
---

# {{title}}

## Source record

Name the upstream document this set mirrors: URL or repo path in `source:`, its published version in `source_version:`, and its last-updated date in `source_updated:`. PYLON085 asks for all three. The upstream stays the editing surface; this file is the published record. Bump `source_version` and `source_updated` after every upstream change, then reconcile the stories below.

## Global notes

Cross-cutting behavior requirements that every story inherits. Keep each note one sentence.

## Features

One section per feature. Number features in build order. Give every story a `feature.story` id, for example 3.2, and buildable acceptance criteria a developer can implement and QA can check off.

### 1. {{First feature}}

- **1.1 Story name**
  - As a user, I want ... so that ...
  - [ ] Acceptance criterion one.
  - [ ] Acceptance criterion two.

## Open questions

Unsettled points the source defers. Each question names its owner or the probe that answers it.

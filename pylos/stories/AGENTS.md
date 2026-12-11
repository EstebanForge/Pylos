---
title: "Stories"
type: reference
status: active
---

# Stories

This folder holds user-story sets: requested features written as stories with buildable acceptance criteria, kept as the published record of an upstream source.

## Rules

- Scaffold from `../templates/story-set.md`.
- Allowed `status:` values: `draft`, `published`, `superseded`.
- Every set carries provenance frontmatter: `source` (the upstream URL or path), `source_version`, and `source_updated`. PYLON085 asks for all three; the upstream stays the editing surface and this file is the published record.
- Bump `source_version` and `source_updated` when the upstream changes, then reconcile the stories with the upstream text before more code builds against stale criteria.
- Keep draft and published sets in this root folder. Move `superseded` sets to `archive/`.
- Link a story set from the `plan` that implements it, and link domain terms in story text the same way other zones do.
- Story ids are `feature.story`, for example 3.2. Acceptance criteria are checkboxes a QA pass can verify.

This file ships with Pylos and is overwritten on update. Do not edit it. Put your own instructions in AGENTS.custom.md instead; Pylos never overwrites that file.

Read the contents of @AGENTS.custom.md

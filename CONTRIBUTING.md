# Contributing to GoPHP

Thanks for your interest in GoPHP.

## License and sign-off

GoPHP is licensed under **AGPL-3.0-only** (see `LICENSE` and `NOTICE`).
By submitting a pull request you agree that:

- your contribution is licensed under AGPL-3.0-only,
- you have the right to submit it under those terms (the
  [Developer Certificate of Origin](https://developercertificate.org/)), and
- you grant the maintainer the relicensing right described below.

Please sign off your commits:

```sh
git commit -s -m "fix: ..."
```

## Relicensing

By submitting a contribution, you grant the GoPHP maintainer a perpetual,
worldwide, non-exclusive, royalty-free, irrevocable right to relicense your
contribution under any other license (including commercial licenses), in
addition to AGPL-3.0-only. You retain the copyright to your contribution.

This lets the project offer commercial or alternative licenses later without
having to contact every past contributor. **The community edition of GoPHP
will always remain AGPL-3.0-only**; the relicensing right is used only to
offer additional licensing options, never to take the existing code private.

There is no separate CLA document to sign -- this grant is part of the
contribution terms above. If you cannot grant it (for example because your
employer does not allow it), please open an issue to discuss it before
submitting a PR.

## Before you start

```sh
go test ./...
go build ./cmd/gophp
```

## Code conventions

- Comments are written in **English**; all files are UTF-8.
- Builtin functions live in `pkg/evaluator/builtins_*.go`, grouped by
  extension. The authoritative extension list is `loadedExtensions` in
  `pkg/evaluator/builtins.go`. **Search before adding a builtin** — most
  PHP functions are already registered:

  ```sh
  grep -rn '"function_name"' pkg/evaluator/builtins_*.go
  ```

- Prefer reusing existing helpers in `evaluator` and `object` over adding
  duplicate logic.
- New source files should carry an SPDX header, e.g.:

  ```go
  // SPDX-License-Identifier: AGPL-3.0-only
  ```

## What must not be committed

The repository intentionally tracks only Go sources and project docs
(the `.gitignore` is an allow-list). In particular, do **not** add:

- third-party PHP applications or their `vendor/` trees
  (WordPress, Laravel, MediaWiki, ...); they have their own licenses,
- compiled binaries (`*.exe`, `*.test`, `*.out`, profiles),
- debug logs, scratch `*.txt` / `*.json` captures, or local config
  containing credentials,
- backup files (`*.bak`, `*.new`, `*.tmp`).

If you need a PHP application to reproduce a bug, download it locally into
`www/` (which is ignored) and describe the repro steps in the issue instead.

## Reporting issues

A good report includes: the PHP snippet, expected PHP behavior (with a PHP
version), actual GoPHP output, and the GoPHP version (`gophp version`).
Real-world application reproductions (WordPress, Laravel, MediaWiki ...)
are especially valuable.

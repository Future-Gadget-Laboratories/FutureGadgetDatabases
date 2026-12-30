# FutureGadgetDatabases

FutureGadgetDatabases (FGDb) is a distributed SQL database that you can run yourself.

**Distributed** means the data is split across processes. Each piece is copied to more than one process. One process can stop, and the database can keep answering.

**SQL** is the language you use to create tables and ask questions. FGDb speaks the PostgreSQL wire protocol on port 26257. Many PostgreSQL clients can connect. Not every PostgreSQL feature exists. For the feature list at this version, use the CockroachDB v23.2 docs linked below. Those docs describe the code this tree started from.

Future Gadget Laboratories maintains this repository. Cockroach Labs wrote CockroachDB v23.2.15, which is the code this tree started from. The two projects are separate. The primary binary is `fgdb`. The `cockroach` and `cockroach-oss` names remain compatible aliases for existing tooling and release layouts.

CipherBank is a design partner and a supported consumer. FGDb is a public database project with its own docs, license rules, and release pins.

## What you can run today

The version pin is **v23.2.15**.

| Piece | Value |
| --- | --- |
| Upstream tree | [cockroachdb/cockroach](https://github.com/cockroachdb/cockroach) tag `v23.2.15`, commit `3497fb02dce0beb6fc2bbf76c1ed7ad69cc31344` |
| Import commit in this repo | `a72022ff42bbceb6f0865b3b07e6fd6a9e94a6e1` |
| Primary binary | `fgdb` (CCL-free). Bazel target `//pkg/cmd/fgdb:fgdb`; legacy `cockroach-oss` target remains available |
| Current release | [`v23.2.15-fgdb.1`](https://github.com/Future-Gadget-Laboratories/FutureGadgetDatabases/releases/tag/v23.2.15-fgdb.1). The tarball has `cockroach` and `fgdb-backup`. |
| Earlier release | [`v23.2.15-oss`](https://github.com/Future-Gadget-Laboratories/FutureGadgetDatabases/releases/tag/v23.2.15-oss). The tarball has `cockroach` and the GEOS libraries. It does not include `fgdb-backup`. |
| Current image | `ghcr.io/future-gadget-laboratories/futuregadgetdatabases:v23.2.15-fgdb.1` |
| Earlier image | `ghcr.io/future-gadget-laboratories/futuregadgetdatabases:v23.2.15-oss` |

**CCL** means the CockroachDB Community License. It covers enterprise features under `pkg/ccl`. CCL has no date when it becomes Apache-2.0. The official Docker Hub image `cockroachdb/cockroach:v23.2.15` includes that code. FGDb's release builds the open-source binary instead.

Both GitHub Releases and both images are already public. Download URLs, checksums, and the image digests are in [docs/fgdb/releases.md](docs/fgdb/releases.md). Maintainers cut a release with the workflow in [docs/fgdb/RELEASING.md](docs/fgdb/RELEASING.md). Pin the digest from that page. A tag can be pushed again. A digest names one image.

## License, in short

The core of v23.2.0 through v23.2.15 was under the Business Source License 1.1 (BSL). The BSL **Change Date** is 2026-10-01. On that date the Change License takes over. The Change License is Apache License 2.0. The text is in [licenses/BSL.txt](licenses/BSL.txt) and [licenses/APL.txt](licenses/APL.txt).

That conversion covers files that were under the BSL. It does not cover CCL files. It does not cover later patches. v23.2.16 and every newer CockroachDB line we have checked are under the CockroachDB Software License (CSL). CSL is proprietary. This project does not copy CSL code or Cockroach Enterprise code.

Read [docs/fgdb/license.md](docs/fgdb/license.md) before you ship a binary. The root [LICENSE](LICENSE) file is the notice imported with v23.2.15. [NOTICE](NOTICE) explains how to read it after the Change Date.

## Try it

A full build is heavy. A cold compile wants on the order of 32 GB of RAM, a large disk cache, and a few hours. For a laptop, unpack the `v23.2.15-fgdb.1` tarball from [docs/fgdb/releases.md](docs/fgdb/releases.md). To compile the open-source target yourself:

```bash
./dev doctor
./dev build
./bin/fgdb version
```

The `Distribution` line should say `FGDb`. The `cockroach` and `cockroach-oss` build names remain available as CCL-free compatibility aliases.

Then start one node on your own computer. `--insecure` means no encryption and no login. Use it only for a local lab. Run this from the repository root:

```bash
mkdir -p "$HOME/fgdb-lab"
./bin/fgdb start-single-node \
  --insecure \
  --store="$HOME/fgdb-lab/lab-single" \
  --listen-addr=localhost:26257 \
  --http-addr=localhost:8080
```

In a second terminal, from the same repository root:

```bash
./bin/fgdb sql --insecure --host=localhost:26257
```

[docs/fgdb/getting-started.md](docs/fgdb/getting-started.md) has the full lab, a three-node example, and a small schema. [docs/fgdb/operations.md](docs/fgdb/operations.md) shows how to turn telemetry off, what the license enforcer does in this tree, and what happens when you kill one node.

The admin web UI is the DB Console at <http://localhost:8080>. The open-source build serves the open-source UI (`pkg/ui/distoss`). Screens that need CCL code are absent from this binary.

## Docs written for this project

These pages were written by Future Gadget Laboratories. They are marked in the page banner.

| Page | Read it when you want to |
| --- | --- |
| [Product brief](docs/fgdb/PROJECT.md) | Paste a short description into chat or a design note |
| [Using FGDb](docs/fgdb/using-fgdb.md) | Feature status and common database tasks |
| [Getting started](docs/fgdb/getting-started.md) | Unpack `v23.2.15-fgdb.1` or build `cockroach-oss`, then run one node and three |
| [Testing](docs/fgdb/testing.md) | Run `fgdb/test/run.sh pr` and read what a 3-node run does and does not prove |
| [Architecture](docs/fgdb/architecture.md) | See how a query, a range, and a crash fit together |
| [License](docs/fgdb/license.md) | Decide what you are allowed to ship |
| [Releases and pins](docs/fgdb/releases.md) | Download a binary or pin an image by digest |
| [Logical backup command](docs/fgdb/backup-cli.md) | Flags, exit codes, and `prune` for `fgdb-backup`, checked against the source |
| [Logical backup files](docs/fgdb/backup.md) | What a backup directory contains |
| [Operations](docs/fgdb/operations.md) | Turn telemetry off, use certificates, practice a crash |
| [Contributing](CONTRIBUTING.md) | Send a fix |
| [Security](SECURITY.md) | Report a vulnerability in private |
| [Support](SUPPORT.md) | See what help this project does and does not offer |
| [Governance](GOVERNANCE.md) | See who accepts changes |
| [Roadmap](docs/fgdb/roadmap.md) | See the v23.2.15 pin, the cleanroom process, and later naming work |
| [Cleanroom](docs/fgdb/CLEANROOM.md) | See how newer behavior is rewritten without copying proprietary code |
| [Cleanroom sources](docs/fgdb/SOURCES.md) | Read the public sources for that process |
| [Agent rules](docs/agent/CLEANROOM-ENFORCEMENT.md) | See when to refuse contaminated work |
| [Release procedure](docs/fgdb/RELEASING.md) | See how `v23.2.15-oss` and `v23.2.15-fgdb.1` were published (maintainers) |
| [Build machine](docs/fgdb/RUNNER.md) | Set up the machine that builds the release (maintainers) |

> **Warning: restore load mode.** `--load=import` (`IMPORT INTO`) is the default and the supported loader. `--load=copy` is refused: the command exits 2 before it opens the backup or connects to the target, and `--plan` does the same. It has known bugs: `BYTES` values are stored as their literal escaped text, `STRING COLLATE` columns are not restored correctly, and `--force=in-place` with `--load=copy` fails with SQLSTATE 25P02. `v23.2.15-fgdb.1` still runs it, so do not use it there. A known `IMPORT` corruption bug is fixed: backup wrote array columns whose element type has a width with a cast that dropped the width, so `IMPORT` cut `CHAR(n)[]` values to their first character and rejected `BIT(n)[]` with n > 1. The cast is in the backup files, so a backup taken before the fix still restores those columns wrong. Take a new backup of tables with `CHAR(n)[]` or `BIT(n)[]` columns, and check tables restored from older backups. `verify` and `restore` print a warning for each column that may be affected. Details are in [Logical backup command](docs/fgdb/backup-cli.md).

Imported Cockroach Labs writing is still in the tree. The old root README is [docs/upstream/cockroach-v23.2.15-readme.md](docs/upstream/cockroach-v23.2.15-readme.md). The design note is [docs/design.md](docs/design.md). It still says RocksDB in places. This tree stores data with Pebble. Prefer [docs/fgdb/architecture.md](docs/fgdb/architecture.md) for a current sketch, and the [CockroachDB v23.2 architecture overview](https://www.cockroachlabs.com/docs/v23.2/architecture/overview.html) for the long upstream version. The "stable" docs on that site describe newer CockroachDB releases. Those releases are outside this pin.

## Roadmap

1. Stay on the Apache-2.0 core at v23.2.15 and publish CCL-free `cockroach-oss` builds.
2. Add newer behavior later through the cleanroom process in [docs/fgdb/CLEANROOM.md](docs/fgdb/CLEANROOM.md). One group writes down observable behavior. A different group implements that behavior without seeing proprietary source.
3. Clean up names so the project reads as FGDb in more places.

Details: [docs/fgdb/roadmap.md](docs/fgdb/roadmap.md).

## Project files

- [CONTRIBUTING.md](CONTRIBUTING.md)
- [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) (Contributor Covenant 2.1)
- [SECURITY.md](SECURITY.md)
- [SUPPORT.md](SUPPORT.md)
- [GOVERNANCE.md](GOVERNANCE.md)
- [NOTICE](NOTICE)

# FATE · Name Generation

Enter a surname and a birth time; FATE produces a shortlist of **explained, comparable, reproducible** names. Everything runs on your own machine — names and birth dates are never uploaded.

[![Latest release](https://img.shields.io/github/v/release/babyname/fate)](https://github.com/babyname/fate/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE) · [中文](README.md) · [Developer docs](docs/DEVELOPMENT.md)

---

## Screenshots

| Home | Results: featured and more recommendations |
| :---: | :---: |
| ![Home](docs/screenshots/home.png) | ![Results](docs/screenshots/results.png) |

| Candidate table: sorting, pagination and five-grid luck | Card view: meanings, elements and same-name lookup |
| :---: | :---: |
| ![Table](docs/screenshots/table.png) | ![Cards](docs/screenshots/cards.png) |

| Detail: Bazi reference and zodiac taboo characters | Detail: score breakdown and Zhouyi interpretation |
| :---: | :---: |
| ![Bazi and zodiac](docs/screenshots/detail.png) | ![Score and Zhouyi](docs/screenshots/detail-zhouyi.png) |

Captured from the running **v4.4.0** Web UI by the [capture script](scripts/capture-screenshots.mjs) using real browser automation, not mockups. See [capture notes](docs/screenshots/README.md).

---

## Features

| Capability | Description |
| --- | --- |
| **Fully local** | Chart calculation, scoring, candidate generation and same-name records all stay on your machine; no account or network required. |
| **Bazi and命理 reference** | Four pillars and elemental distribution from birth time; balance-method preference participates in scoring. Day-master strength, seasonal adjustment, useful god, hostile god and structure are shown in full with explicit **scoring / reference** labels. |
| **Zodiac character guidance** | Versioned read-only asset `zodiac-taboo-1` covering taboo characters for all 12 zodiacs; favored characters are provided only where verifiable sources exist (currently the Rat), with an explicit coverage notice instead of invented data. |
| **Explainable scoring** | Five weighted dimensions (cultural impression, Bazi elements, zodiac, five-grid numerology, phonetics) with two-decimal totals; half-lucky grids scored in their own tier; stable secondary tie-break so repeat reads and paging stay identical. |
| **Five grids, three talents and Zhouyi** | Luck ratings for all five grids plus three-talent configuration; detail view shows primary/transformed hexagram, great image, judgment and moving-line text. |
| **Comparable shortlist** | Table and card views, page navigation, batched "explore more" with an explicit exhausted state, and deterministic cache reuse for identical requests. |
| **Official same-name lookup** | Copy the full name, open an official query page, and optionally record the result locally in your browser. |

---

## Get started

### Web UI (recommended)

Requires **Go 1.22+**. The frontend is embedded; Bun/Node is not needed at runtime.

```bash
git clone https://github.com/babyname/fate.git
cd fate
go mod download
go run ./cmd/dbinit      # one-time local database setup
go run ./cmd/server      # start the service
```

Open **http://localhost:18080**, fill in surname, birth date/time and gender, then click "开始命名". Date format: `YYYY/MM/DD HH:MM`.

> All HTTP endpoints live under `/api/v1/*`; see the [developer docs](docs/DEVELOPMENT.md) for the full route and field reference.

### CLI (no Go toolchain required)

1. Download the archive for your OS from the [latest release](https://github.com/babyname/fate/releases/latest) and unpack it.
2. If the release includes a `fate-v*.zip` database bundle, unpack it next to the binary; otherwise initialise the database from source as shown above.
3. Run:

```bash
fate name -s 张 -b "2024/06/15 10:30" -g boy
```

Options: `-s` surname, `-b` birth date/time, `-g` gender (`boy`/`girl`), `-f` characters to avoid, `-o` output file.

---

## Fixed results and reproducibility

FATE treats "same input, same output" as an acceptance contract: generating 1000 candidates for the same surname, birth time and options is verified against frozen candidate and dependency baselines.

```bash
go run ./cmd/goldenctl -mode verify   # verify 1000 frozen candidates and dependencies
python scripts/check_repo.py          # full static repository gate
python scripts/accept_v4y.py          # automated acceptance (cross-build, HTTP, Web DOM, screenshots)
```

Evidence is written to `tests/acceptance/v4.4.0/evidence/`, including real status codes, response bodies, server logs and browser DOM assertions. Baseline updates require an approval record; silent overwrites are rejected.

---

## FAQ

**Is my data uploaded?** No. Generation and scoring run locally; the same-name feature only copies text and opens an official page. Records stay in browser storage.

**Why is birth time required?** It drives the four pillars, elemental distribution and balance-method preference used in scoring. Format: `YYYY/MM/DD HH:MM`.

**Which命理 fields actually affect the score?** The five weighted dimensions and the "喜（计分）／忌（计分）" elements participate in scoring; day-master strength, seasonal adjustment, useful god, hostile god and structure are reference only and do not change ordering.

**Why do some zodiacs have no favored characters?** Favored characters are included only where verifiable source data exists (currently the Rat). Other zodiacs use taboo characters and zodiac-element scoring, with an explicit coverage notice in the UI.

**Is the highest score always the best name?** The score is a weighted, explainable reference, not a verdict. Check the detail breakdown, grid luck, zodiac guidance, character meanings and your own preferences.

**Where are name scoring and poetry search?** Their backend endpoints are not implemented; the UI entry points were removed to avoid broken clicks. See [#146](https://github.com/babyname/fate/issues/146).

---

Architecture, directory layout, API reference, library usage and release engineering: [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md). Cleanup analysis: [#147](https://github.com/babyname/fate/issues/147).

## License

[MIT](LICENSE)

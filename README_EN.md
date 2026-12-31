# FATE · Name Generation

Enter a surname and a birth time to get a shortlist of **explained, comparable** names. Everything runs on your own computer — names and birth dates are never uploaded.

[![Latest release](https://img.shields.io/github/v/release/babyname/fate)](https://github.com/babyname/fate/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE) · [中文](README.md) · [Developer docs](docs/DEVELOPMENT.md)

---

## Get started

1. Open the [latest release](https://github.com/babyname/fate/releases/latest), download the archive for your system and unpack it.
2. **Double-click `fate`** (`fate.exe` on Windows).
3. Your browser opens **http://127.0.0.1:18080** automatically. Fill in surname, birth date/time and gender, then click "开始命名".

> On first launch the local character lexicon is initialised automatically; this takes about half a minute. Later launches start immediately. Close the program window to quit. If the browser does not open automatically, visit the address above manually.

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

---

## Features

| Feature | Description |
| --- | --- |
| **Explainable scoring** | Five weighted dimensions (cultural impression, Bazi elements, zodiac, five-grid numerology, phonetics) with two-decimal totals and stable ordering across pages. |
| **Bazi and命理 reference** | Four pillars and elemental distribution from birth time; the detail view shows preferences, day-master strength, seasonal adjustment, useful god, hostile god and structure, clearly labelled **scoring** or **reference**. |
| **Zodiac and constellation** | Taboo characters for all 12 zodiacs (favored characters only where verifiable sources exist, currently the Rat); the detail view also shows constellation dates, element and naming inspiration as reference only. |
| **Five grids, three talents and Zhouyi** | Luck ratings for all five grids and three-talent configuration; detail view shows primary/transformed hexagram, great image, judgment and moving-line text. |
| **Candidate catalogue and same-name lookup** | A single catalogue of all 9,993 candidates with table/card views, poetry-first filtering and pagination; one-click copy plus official same-name query pages (nationwide by default, provincial entries collapsible). |

---

## FAQ

**Is my data uploaded?** No. Generation, scoring and the lexicon all run locally; the same-name feature only copies text and opens an official page.

**Why is birth time required?** It drives the four pillars, elemental distribution and preferences used in scoring. Format: `YYYY/MM/DD HH:MM`.

**Do all命理 fields affect the score?** No. The "喜（计分）／忌（计分）" elements participate in scoring; day-master strength, seasonal adjustment, useful god, hostile god and structure are reference only and do not change ordering.

**Why do some zodiacs have no favored characters?** Favored characters are included only where verifiable source data exists (currently the Rat). Other zodiacs use taboo characters and zodiac-element scoring, with an explicit coverage notice.

**Is the highest score always the best name?** The score is a weighted, explainable reference, not a verdict. Check the detail breakdown, character meanings and your own preferences.

**Where are name scoring and poetry search?** Their backend endpoints are not implemented; the UI entry points were removed to avoid broken clicks. See [#146](https://github.com/babyname/fate/issues/146).

---

## More

For source builds, CLI usage, Web API and result-fixity details, see [Developer docs](docs/DEVELOPMENT.md) and [Repository conventions](AGENTS.md).

## License

[MIT](LICENSE)

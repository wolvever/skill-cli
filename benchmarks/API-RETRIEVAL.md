# API tool retrieval benchmark

```sh
skill-cli search "check video generation status" --match api --limit 5
skill-cli search "check video generation status" --match ranked --limit 5
```

`api` is optional. It infers action and resource from the same capability records that contain operation IDs, descriptions, HTTP method and path, and any available schema fields. It combines typed and lexical postings before reranking. The current Go runs use no preassigned intent labels. The persistent Runtime reuses the last eligible index by provider scope and trusted read-only scope. Each public catalog used to build it must still be present and within its TTL. Use a positive `--catalog-ttl` on the serving process to enable this reuse.

With a positive limit, the engine bounds the work on common postings and ranks a shortlist. `--limit 0` scans all relevant postings and can take longer.

## Results

Each cell shows **Hit@1 / Recall@5 / false returns / P95 in ms**. The first three values are percentages. Hit@1 counts positive queries whose first result is labeled relevant. Recall@5 averages the fraction of relevant IDs returned in the first five results per positive query. False returns count unsupported queries with one or more results.

| Measured implementation | 10 | 100 | 1,000 | 10,000 | 100,000 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Go ranked (current default) | 51.9 / 59.3 / 25.0 / 0.63 | 56.2 / 65.5 / 58.3 / 0.95 | 52.8 / 65.0 / 58.3 / 4.93 | 51.7 / 63.9 / 58.3 / 42.53 | 48.3 / 63.9 / 58.3 / 465.60 |
| SQLite FTS5 BM25 | 48.1 / 59.3 / 25.0 / 1.18 | 55.1 / 65.2 / 58.3 / 1.73 | 53.9 / 63.9 / 58.3 / 3.93 | 51.7 / 63.9 / 58.3 / 25.42 | 50.6 / 63.9 / 58.3 / 332.36 |
| Character trigram TF-IDF | 51.9 / 74.1 / 75.0 / 1.60 | 51.7 / 70.0 / 75.0 / 2.94 | 49.4 / 60.9 / 75.0 / 2.47 | 42.7 / 60.3 / 75.0 / 7.57 | 39.3 / 56.9 / 75.0 / 152.25 |
| V1 field weights and aliases | 85.2 / 100.0 / 50.0 / 3.01 | 84.3 / 98.5 / 66.7 / 3.56 | 80.9 / 92.1 / 66.7 / 5.40 | 80.9 / 92.1 / 66.7 / 31.91 | 80.9 / 91.0 / 66.7 / 413.84 |
| V2 API reranking | 92.6 / 100.0 / 50.0 / 2.90 | 91.0 / 99.3 / 66.7 / 5.00 | 93.3 / 99.6 / 66.7 / 6.46 | 93.3 / 98.5 / 66.7 / 40.31 | 92.1 / 98.5 / 66.7 / 379.03 |
| V3 SQLite candidate filter | 92.6 / 100.0 / 75.0 / 3.33 | 91.0 / 97.0 / 83.3 / 3.29 | 93.3 / 97.4 / 83.3 / 6.54 | 93.3 / 97.4 / 83.3 / 21.85 | 92.1 / 97.4 / 83.3 / 169.83 |
| V3 with confidence filter | 88.9 / 92.6 / 25.0 / 3.33 | 88.8 / 91.0 / 41.7 / 3.29 | 88.8 / 91.0 / 41.7 / 6.54 | 88.8 / 91.0 / 33.3 / 21.85 | 88.8 / 91.0 / 33.3 / 169.83 |
| V4 Python API postings | 96.3 / 100.0 / 50.0 / 1.99 | 94.4 / 98.9 / 66.7 / 4.38 | 94.4 / 98.9 / 66.7 / 4.33 | 95.5 / 98.9 / 66.7 / 4.40–6.98 | 95.5 / 98.9 / 66.7 / 3.75–9.46 |
| V4 Go `--match api` (current) | 100.0 / 100.0 / 50.0 / 0.11 | 96.6 / 100.0 / 50.0 / 0.11 | 92.1 / 97.6 / 50.0 / 0.43 | 92.1 / 95.9 / 50.0 / 0.99 | 92.1 / 95.9 / 50.0 / 0.27 |
| V4 Go warm Runtime | 100.0 / 100.0 / 50.0 / 0.17 | 96.6 / 100.0 / 50.0 / 0.24 | 92.1 / 97.6 / 50.0 / 0.44 | 92.1 / 95.9 / 50.0 / 0.90 | 92.1 / 95.9 / 50.0 / 0.68 |
| V4 Go with metadata removed | 100.0 / 100.0 / 50.0 / 0.05 | 96.6 / 100.0 / 50.0 / 0.12 | 92.1 / 97.6 / 50.0 / 0.57 | 92.1 / 95.9 / 50.0 / 0.86 | 92.1 / 95.9 / 50.0 / 0.43 |

At 10,000 tools, Go V4 improved Hit@1 by 40.4 percentage points and Recall@5 by 32.0 points. False returns fell from 7 of 12 to 6 of 12. The warm query P95 decreased from 42.53 ms to 0.99 ms. The two historical Python V4 latency ranges show the first run and a repeat.

Go V4 built the index in 0.97 s at 10,000 tools and 7.19 s at 100,000 tools. The current ranked index took 0.87 s and 5.54 s, respectively. A one-shot command pays the build cost. A warm Runtime reused the V4 index and returned the same top-five IDs as direct index search for every measured query.

The dropout run kept the aggregate quality scores at all five sizes. At 10,000 tools, seven query result lists changed across the full 116-query deck, including development queries. The fallback therefore preserves the reported quality on this corpus while allowing individual ranks to change.

## Corpus and timing

- The nested catalogs contain 10, 100, 1,000, 10,000 and 100,000 tools. They start with up to 70 [API-derived operation shapes](api_retrieval/operations.psv) from source control, text and media models, messaging, documents, storage and calendars. Synthetic distractors reuse action verbs and neighboring resource names across 257 synthetic provider prefixes and vary the operation ID, path, scope and parameter names.
- The [query judgments](api_retrieval/queries.psv) cover English and Chinese, exact IDs, paraphrases, typos, similar operations and unsupported requests. The 10-tool scores use 27 positive and 4 unsupported queries. The larger catalogs use 89 positive and 12 unsupported queries. One unsupported query changes the false-return rate by 25 or 8.3 percentage points, respectively. Development queries are excluded from all four reported metrics. This fixture measures tool retrieval.
- The current run builds each engine once per size, warms it with one query, and measures one query at a time. The Go API engine gets a limit of five. The ranked engine uses its existing search and then takes the first five. P95 uses nearest rank. Local index timing excludes startup, construction, network I/O and output encoding. The host uses an Intel Core i5-1335U and Windows with Go 1.25.0 amd64. Go runs with `GOMAXPROCS=1`. Timing uses Windows QueryPerformanceCounter.
- The Runtime row measures `Runtime.Execute` with a populated public catalog cache and a prebuilt index. It includes request handling and result shaping. It excludes transport serialization, network calls and catalog refresh. The test gives the serialized catalog a 128 MiB budget.
- The dropout row clears HTTP method, path and input schema for up to 16 API-derived operations. The IDs, descriptions, remaining catalog, and query judgments stay fixed. This checks that lexical candidates still compete with candidates that have structured metadata.
- The SQLite, trigram, and V1 through Python V4 rows are measurements from the earlier study at `7785141bd35fb1d028e672d77aadd846f30e80f6`. The catalog generator and judgment files are byte-identical to that study. Its typed prototypes received curated action and resource labels. The current Go ranked and Go API rows use the same input records.

## Reproduce

Use Go 1.25 or later, Python 3, and an existing scratch directory. The runner writes current Go measurements and per-query IDs to the requested JSON file. It uses the Python standard library and builds an isolated Go test binary with an overlay.

```powershell
$scratch = 'C:/Users/jucheng/tmp/skill-cli-v4-search'
python -B benchmarks/api_retrieval/run.py --scratch $scratch --output "$scratch/results.json" --modes ranked api runtime dropout
```

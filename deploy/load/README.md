# Load test

k6 against the compose stack with synthetic data: the targets of docs/design.md "Testing"
(search p95 < 300 ms, read API p95 < 200 ms with 1 million projects and 100 million events).

Everything runs in its own compose project, `modkitsu-load`, on top of `deploy/compose.yaml`.
The data is synthetic, for this test only: never load it into a database anyone uses.

## Run

Needs Docker, curl, jq, python3 (numpy is installed by pip if missing), 8 vCPU, 16 GB RAM and
about 45 GB of free disk. Stop the development stack first (same ports).

    deploy/load/run.sh up && deploy/load/run.sh seed && deploy/load/run.sh index && deploy/load/run.sh k6
    deploy/load/run.sh down    # removes the data

`PROJECTS`, `EVENTS`, `STATS_PROJECTS` and `DURATION` change the size and length. Seeding the full
size takes about 45 minutes.

On a smaller disk (the run below had 27 GB free) measure the halves one after the other, each at
full size:

    run.sh up; run.sh seed; ONLY=reads run.sh k6
    SMALL_DISK=1 run.sh index          # empties catalog and events to make room
    ONLY=search run.sh k6

27 GB is tight: in the recorded run Qdrant ran out of space while optimizing and finished only
after about 1 GB was freed and it was restarted.

## Data

| What | Rows |
| --- | --- |
| projects (95% public) | 1,000,000 |
| versions, files | 3,200,000 each (every 1000th project has 200 versions more) |
| version loaders / game versions | 4,066,598 / 6,400,000 |
| ClickHouse events (70M views, 30M downloads, 364 days) | 100,000,000 |
| daily_stats rollups (20,000 projects x 365 days) | 7,300,000 |
| Meilisearch documents, Qdrant points | about 950,000 |

- **Vectors are random unit vectors.** Embedding a million texts on CPU is too slow. Meaning
  search still embeds each query with the real model and searches the full HNSW index, so its cost
  is right and its results are meaningless.
- Text is drawn from 8000 words with a steep frequency curve; bodies are 30 to 80 words, much
  shorter than a real project page. Longer bodies make the Meilisearch index bigger.
- daily_stats is generated, not counted from the events.

## Limits and settings

Nothing in the product is tuned for the test: PostgreSQL, Meilisearch, Qdrant and ClickHouse run
with the settings of `deploy/compose.yaml`.

- Rate limits are the shipped ones (600 a minute per address, 300 per signed-in caller). The only
  change at the gateway (`use_remote_address: false`) lets k6 state the client address, so it
  stands for 10,000 visitors. Stats are read by 10 signed-in users.
- ClickHouse memory limit 3 GB instead of 2 GB; the embedder keeps its 4 GB.
- One replica of each service, database pools of 10, all on one machine with the load generator.

## Results (2026-12-25, 8 vCPU, 16 GB RAM)

Constant arrival rate, 1 minute warm-up, then 5 minutes measured through Envoy inside the machine.
Every request was answered 200, none was dropped, and no search fell back to keywords only.
A share of the requests also asks for the next page, so more requests are counted than the rate.

| Scenario | Requests/s | p95 | p99 | Target |
| --- | --- | --- | --- | --- |
| search with a typo | 10 | 56 ms | 70 ms | 300 ms |
| search with filters, or sorted browsing | 15 | 48 ms | 63 ms | 300 ms |
| search by meaning | 10 | 54 ms | 69 ms | 300 ms |
| project page API | 40 | 3 ms | 4 ms | 200 ms |
| version list | 25 | 5 ms | 7 ms | 200 ms |
| project list at deep cursors | 15 | 12 ms | 16 ms | 200 ms |
| file lookup by hash (1 to 30) | 10 | 5 ms | 6 ms | 200 ms |
| project stats | 5 | 7 ms | 9 ms | 200 ms |

The reads phase ran with 100 million events in ClickHouse; the search phase ran after that data was
removed to free disk. So the two halves were **not measured under each other's load** at full size.
A combined run at 100,000 projects and 10 million events passed with nearly the same numbers.

In the reads phase 3 of 3001 file lookups found nothing: the sample of hashes then included files of
unpublished versions, which lookup rightly leaves out. The sample takes published ones only now.

CPU (percent of one core, mean; 800 is the whole machine):

| | reads | search |
| --- | --- | --- |
| k6 (the generator) | 6 | 4 |
| embedding | 0 | 467 (max 577) |
| PostgreSQL | 12 | 3 |
| Meilisearch / Qdrant | - | 35 / 22 |
| ClickHouse | 13 | 9 |

Other numbers:

- Closing one day (about 274,000 events, 165,000 projects): 28 s; its largest ClickHouse query
  0.8 s and 48 MiB.
- On disk: catalog 5.7 GB, ClickHouse 5.4 GB, Meilisearch 13 GB, Qdrant 5 GB.

## What this shows about capacity

- **Query embedding is the limit of search.** At 35 searches a second it already takes about 4.7 of
  8 cores. Past roughly 1.5 times that, expect searches to lose meaning (150 ms budget) or slow
  down; give the embedder its own cores or cache query vectors then.
- A Meilisearch index of 14 KB a project is the largest thing on disk and wants page cache.
- Closing a day changes the download count of every project downloaded that day, and search then
  reindexes each of them, embedding included, one at a time. With 165,000 projects a day that is
  hours of work. It did not affect these measurements and is **not tested**.

## Not tested

Writes (publishing, uploads, downloads counting), pages rendered by the web server, the network
between machines, mTLS or Kubernetes overhead, and load for longer than 5 minutes.

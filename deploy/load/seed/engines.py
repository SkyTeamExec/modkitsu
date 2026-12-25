"""Bulk import of the search documents on stdin into Meilisearch and Qdrant.

The vectors are random unit vectors: embedding a million texts on a CPU would
take days. Meaning search therefore costs what it would, but finds nonsense.
"""
import json, os, sys, time, urllib.request
import numpy

MEILI, QDRANT = os.environ["MEILI_URL"], os.environ["QDRANT_URL"]
KEY = "dev-only-meili-master-key"  # DEV ONLY, as in deploy/compose.yaml
rng = numpy.random.default_rng(42)


def call(url, data=None, method=None, kind="application/json"):
    req = urllib.request.Request(url, data, {"Content-Type": kind, "Authorization": "Bearer " + KEY}, method=method)
    with urllib.request.urlopen(req, timeout=600) as res:
        return json.load(res)


def send(lines):
    task = call(MEILI + "/indexes/projects/documents", "".join(lines).encode(), "POST", "application/x-ndjson")
    for start in range(0, len(lines), 1000):
        docs = [json.loads(line) for line in lines[start : start + 1000]]
        vectors = rng.standard_normal((len(docs), 384)).astype("float32")
        vectors /= numpy.linalg.norm(vectors, axis=1, keepdims=True)
        points = {
            "ids": [d["id"] for d in docs],
            "vectors": numpy.round(vectors.astype("float64"), 5).tolist(),
            "payloads": [{k: d[k] for k in ("type", "game_versions", "loaders", "sides", "compat")} for d in docs],
        }
        call(QDRANT + "/collections/projects/points?wait=false", json.dumps({"batch": points}).encode(), "PUT")
    return task["taskUid"]


batch, count, last, started = [], 0, None, time.time()
for line in sys.stdin:
    batch.append(line)
    if len(batch) == 100_000:
        count, last, batch = count + len(batch), send(batch), []
        print(f"sent {count} in {time.time() - started:.0f}s", flush=True)
if batch:
    count, last = count + len(batch), send(batch)

while (status := call(f"{MEILI}/tasks/{last}")["status"]) in ("enqueued", "processing"):
    time.sleep(5)
failed = call(MEILI + "/tasks?statuses=failed&types=documentAdditionOrUpdate")["results"]
if status != "succeeded" or failed:
    sys.exit(f"meilisearch: {status} {failed[:1]}")
print(f"meilisearch indexed {count} in {time.time() - started:.0f}s", flush=True)
while True:
    info = call(QDRANT + "/collections/projects")["result"]
    if info["status"] == "green" and info["points_count"] >= count:
        break
    time.sleep(5)
print(f"qdrant {info['points_count']} points, {info['indexed_vectors_count']} in HNSW, green in {time.time() - started:.0f}s")

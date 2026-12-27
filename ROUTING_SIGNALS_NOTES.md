# Routing Signals & Heavy Work — Notes

Side notes on how real load balancers decide where to send traffic, and what happens when requests aren't all equal. Companion to `LOAD_BALANCER_CONCEPTS.md` (connections, multiple LB instances, rolling restarts) and Phase 4b in `PROJECT_GUIDE.md`.

---

## 1. Never collect load data on the request path

Asking backends "how busy are you?" on every request adds load to the busy backends and latency to every request.

- **Collect in the background, route from an in-memory cache.** The routing decision reads a number that's already there (nanoseconds). Collection runs on its own interval, independent of traffic.
- **The trade-off is staleness.** You route on data that may be seconds old. Every design here trades freshness against collection cost.

## 2. Prefer signals the balancer already has

The balancer sees every request start and finish, so some signals are free:

| Signal | How | Used by |
|---|---|---|
| **Open connections / in-flight requests** | increment on forward, decrement on finish | nginx `least_conn`, HAProxy `leastconn`, Envoy `LEAST_REQUEST` |
| **Response time** | time each forwarded request, keep a smoothed running average per backend (EWMA) | Linkerd (latency × in-flight count) |

**Multiple balancer replicas:** each only sees its *own* connections, so counts are approximate. Envoy's **power of two choices** (pick two backends at random, send to the less loaded) works well with partial or stale data and avoids every balancer piling onto the same "least loaded" backend.

## 3. CPU / memory from Kubernetes

- Kubernetes has a **Metrics API** (`metrics.k8s.io`), served by the **metrics-server** add-on — what `kubectl top pods` uses.
- Data comes from the kubelet measuring containers from the outside; the backend does nothing.
- A balancer can query it with client-go (needs RBAC for `pods.metrics.k8s.io`). kind doesn't install metrics-server by default.
- **Built for autoscaling, not routing:** scraped about every 15s and averaged — coarse and stale for per-request decisions. Its real job is feeding the Horizontal Pod Autoscaler.

**Key split:** resource metrics decide **how many** backends you have (autoscaling). Request-level signals decide **which** backend gets the next request (routing).

### Why CPU-based routing is rare
- Stale.
- High CPU ≠ struggling. A backend at 90% CPU may be serving fine. Open connections and response time measure what you actually care about.
- Backends can push back: an overloaded backend returns `503`/`429`, and the balancer retries elsewhere and temporarily ejects it (Envoy: **outlier detection**).

## 4. Backend-reported load: piggyback, don't poll

When backends do need to report load, they attach it to **normal responses** instead of answering separate requests. gRPC/Envoy standard: **ORCA** (Open Request Cost Aggregation) — load figures ride along in responses and drive weighted routing. Zero extra requests.

## 5. Uneven request cost

The weak spot of counting connections: it assumes requests cost about the same. One backend with 1 very heavy request can be busier than another with 5 fast ones.

Real-world answers, most to least common:

1. **Move heavy work out of the request path (queues).** See section 6. Pull-based: workers take work when free, so it balances itself with no load measurement.
2. **Route heavy endpoints by path to separate backend pools.** `/upload` and `/reports` go to one Deployment, everything else to another. Heavy work never competes with fast work, each pool scales on its own. In Kubernetes: Ingress rules or Gateway API `HTTPRoute`. The "smarts" are a few lines of routing config written by someone who knows which endpoints are heavy — not something the balancer learns.
3. **Response-time routing catches it anyway.** A backend busy with heavy work responds slower to *everything*, so its average rises and it gets less traffic — without knowing why.
4. **Backend-reported cost (ORCA).** The backend knows it's busy even with one connection open. This is where CPU-style signals earn their place — but options 1 and 2 usually remove the problem first.

## 6. Job queues

Flow:
1. API receives the request, puts a job on a queue, returns `202 Accepted` + a job ID.
2. Workers take jobs when free, do the work, write the result somewhere (database, object storage, cache).
3. Client checks a status endpoint (`/jobs/{id}`) or receives a callback (webhook).

Reliability:
- **Acknowledge after finishing.** A worker that crashes mid-job never acks, so the queue hands the job to another worker. Jobs can therefore run **twice** (at-least-once delivery) — write them to be safe to repeat (idempotent).
- **Scale workers on queue length.** In Kubernetes: **KEDA** adds worker pods when the queue grows, removes them when empty.

### Kafka vs job queues
- Kafka is an **event log**, not strictly a job queue: messages aren't removed on read; each consumer tracks its **offset**.
- Work is split by **partition**, one consumer per partition → max parallel workers = number of partitions.
- In-order processing within a partition: one slow job **holds up everything behind it** (head-of-line blocking — the uneven-cost problem again).
- For "hand tasks to whichever worker is free", typical tools are **RabbitMQ, AWS SQS, NATS JetStream, Redis** (lists with blocking pop, or Redis Streams with acks + consumer groups).
- Kafka fits streams of events many systems want to read ("user signed up", "order placed").

---

## Comparison for this project (Phase 4b)

| Approach | Extra cost | Freshness | What you'd learn |
|---|---|---|---|
| Open-call counting in the balancer | none | live | concurrency, `go test -race`, middleware |
| Response-time tracking in the balancer | none | live | smoothed averages (EWMA), timing in middleware |
| Piggybacked load header (backend sets it, balancer reads it) | tiny | every response | `ReverseProxy.ModifyResponse`, headers |
| Metrics API polling | one query every N seconds | ~15s stale | K8s metrics API, RBAC, background goroutine |
| Backend `/status` polling | a request to every backend every N seconds | N seconds stale | ticker goroutines |

## Demo idea: uneven cost

Using the planned load endpoints:
1. Send one long CPU-burn request to a backend, plus lots of fast `/ping`s.
2. **Least connections** sees "1 open" on the busy backend and keeps sending it traffic → its `/ping`s slow down. Shows the weakness.
3. **Response-time routing** notices slower responses and shifts traffic away.
4. Optional: **path-based pools** — put `/load` on its own Deployment and watch the problem disappear.

## Future extension: queue the heavy work

Phase 4c already plans Redis. Redis can act as the job queue: the backend's heavy `/load` work goes onto a Redis queue, a separate worker Deployment processes it, compare against routing the same work through the balancer. In Go, a worker is a natural fit for a pool of goroutines reading jobs from a channel.

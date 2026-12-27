# Go Load Balancer Learning Project - Your Guide

## Project Goal
Build a working load balancer in Go deployed to Kubernetes (kind) to learn:
- Go fundamentals and idioms
- HTTP servers and reverse proxying
- Kubernetes service discovery and networking
- Container orchestration

## Project Status

### Phase 1: Backend Service - COMPLETE
- Backend HTTP service with `/ping` endpoint (`/status` now provided by `pkg/server`)
- Config loaded from JSON file with env var overrides
- Pod metadata exposed via Downward API (POD_NAME, POD_IP, SERVICE_NAME from the `app` label)
- Deployed to kind with 3 replicas behind ClusterIP service
- Atomic request counter on `/ping`

### Phase 2a: Load Balancer Core - COMPLETE
- Config, discovery, strategy, handler, and proxy packages built
- Kubernetes endpoint discovery via SharedInformerFactory
- Round-robin strategy with `Strategy` interface for extensibility
- `httputil.ReverseProxy` with `Rewrite` closure for request forwarding
- RBAC (ServiceAccount, Role, RoleBinding) for endpoint access
- `/status` and `/next-backend` endpoints, everything else proxied

### Phase 2b: Deploy to Kubernetes - COMPLETE
- Both components containerized with multi-stage Docker builds
- Go workspace (`go.work`) for multi-module repo
- Balancer deployed with NodePort on 30081
- Backend accessible only through balancer (ClusterIP)
- Makefile targets for build, deploy, update, and test workflows

### Phase 3a: Shared Libraries - COMPLETE
- `pkg/logging/` — leveled logging (DEBUG, INFO, WARN, ERROR)
- `pkg/config/` — `ConfigLoader` interface, shared `Load()` orchestrator, `LoadJsonConfig` helper
- Both backend and balancer use shared packages
- 12-factor config pattern: file defaults, env var overrides

### Phase 3b: Shared Server & Status - COMPLETE
- `pkg/server/` — `Run(reg, port)` with standard timeouts, signal handling, graceful shutdown; serves `/status` for every service
- `pkg/responseutil/` — `WriteJSON`, `PodName`, `PodIP`, `ServiceName`
- Optional `StatusDetailer` interface lets a service add extra `/status` details (balancer does, backend doesn't)
- See Phase 3b section below for details and remaining cleanup

### Phase 2c: Testing - SHELVED
Deliberately deferred in favour of implementation work. Test files are currently broken in backend and balancer. See details below.

### Known Issues
- **Zero backends panics:** `RoundRobin.Next` does `requests % len(backends)` — divide by zero when no backends exist. `net/http` recovers per request, but every request drops its connection with a stack trace instead of returning `503`.
- **`Rewrite` can't fail:** URL parse error in `Rewrite` has a `TODO` and continues anyway. Same root cause as above: `Rewrite` has no way to say "no backend". Fix by choosing the backend before the proxy runs, in a wrapper that can return `503` itself — the same wrapper Phase 4b's open-call tracking needs.

---

## Current Architecture

```
go-balancer/
├── balancer/                          # Load balancer application
│   ├── cmd/balancer/main.go           # Entry point, wiring
│   ├── internal/
│   │   ├── config/config.go           # Config struct, LoadFromFile/Env/Validate
│   │   ├── config/config_test.go      # BROKEN — needs rewrite
│   │   ├── config/testdata/           # Test fixtures (valid + invalid JSON)
│   │   ├── discovery/discovery.go     # K8s endpoint watching, BackendList
│   │   ├── handlers/handlers.go       # BalanceHandler, proxy, routes, StatusDetails
│   │   ├── handlers/handlers_test.go  # BROKEN — needs rewrite
│   │   └── strategy/strategy.go       # Strategy interface, RoundRobin
│   ├── Dockerfile
│   ├── go.mod / go.sum
│   └── config.json
│
├── backend/                           # Backend HTTP service
│   ├── cmd/backend/main.go            # Entry point, wiring
│   ├── internal/
│   │   ├── config/config.go           # Config struct, LoadFromFile/Env/Validate
│   │   ├── config/config_test.go      # BROKEN — needs rewrite
│   │   ├── config/testdata/           # Test fixtures
│   │   ├── handlers/handlers.go       # ServiceHandler, /ping
│   │   └── handlers/handlers_test.go  # BROKEN — /status tests reference removed code
│   ├── Dockerfile
│   ├── go.mod / go.sum
│   └── config.json
│
├── pkg/                               # Shared packages
│   ├── config/config.go               # ConfigLoader interface, Load(), LoadJsonConfig
│   ├── logging/logging.go             # Leveled logging (Debug/Info/Warning/Error)
│   ├── responseutil/responseutil.go   # WriteJSON, PodName, PodIP, ServiceName
│   ├── server/server.go               # RouteRegistrar interface, Run()
│   ├── server/status.go               # /status: StatusResponse, StatusDetailer interface
│   └── go.mod
│
├── k8s/                               # Kubernetes manifests
│   ├── namespace.yaml                 # go-balancer namespace
│   ├── configmap.yaml                 # Backend config
│   ├── deployment.yaml                # Backend (3 replicas)
│   ├── service.yaml                   # Backend ClusterIP
│   ├── balancer-rbac.yaml             # ServiceAccount + Role + RoleBinding
│   ├── balancer-configmap.yaml        # Balancer config
│   ├── balancer-deployment.yaml       # Balancer (1 replica)
│   └── balancer-service.yaml          # Balancer NodePort (30081)
│
├── go.work                            # Go workspace (backend, balancer, pkg)
├── Makefile                           # Build, deploy, test targets
├── kind-config.yaml                   # Kind cluster with NodePort 30081
├── CLAUDE.md                          # Collaboration guidelines
├── PROJECT_GUIDE.md                   # This file
└── LOAD_BALANCER_CONCEPTS.md          # Load balancer theory
```

---

## Configuration

**Backend** (`/etc/backend/config.json`):
```json
{
  "loglevel": "debug",
  "port": 8080
}
```
Env overrides: `SERVICE_PORT`, `LOG_LEVEL`

**Balancer** (`/etc/balancer/config.json`):
```json
{
  "loglevel": "debug",
  "backendname": "backend-service",
  "backendport": 8080,
  "loadbalancerport": 8080,
  "loadbalancermethod": "RoundRobin"
}
```
Env overrides: `BACKEND_NAME`, `BACKEND_PORT`, `LOADBALANCER_PORT`, `LOADBALANCER_METHOD`, `LOG_LEVEL`

**Pod identity (both services, not config):** Downward API env vars read by `pkg/responseutil`:
- `POD_NAME` ← `metadata.name`
- `POD_IP` ← `status.podIP`
- `SERVICE_NAME` ← `metadata.labels['app']` (informational only, falls back to `unknown`)

Rule of thumb: config holds values the service needs to *work* (validated, fail fast). Identity the platform already knows comes from the platform.

---

## Key Design Patterns Used

### Strategy Interface (balancer/internal/strategy/)
```
Strategy interface → Next(backends, requests) → Backend
                     └── RoundRobin (counter % len)
                     └── (future: LeastConnections, Random, etc.)
```
Factory function `NewStrategy(method)` creates from config string.
`IsValid(method)` used by config validation.

### ConfigLoader Interface (pkg/config/)
```
ConfigLoader interface → LoadFromFile(path) / LoadFromEnv() / Validate()
                         └── backend Config implements it
                         └── balancer Config implements it
```
Shared `Load(conf, paths)` orchestrates: try files → env overrides → validate.

### RouteRegistrar + Run (pkg/server/)
```
Run(reg RouteRegistrar, port)
    ├── registers /status (common fields + optional details)
    ├── reg.Register(mux)        → service adds its own routes
    └── serve, wait for signal, graceful shutdown, return error
```
Interfaces are defined where they're used (in `pkg/server`), and satisfied implicitly — handlers don't import `pkg/server`.

### StatusDetailer — optional interface (pkg/server/status.go)
```
Run type-asserts once: detailer, ok := reg.(StatusDetailer)
    ok == true  → /status includes "details": StatusDetails()
    ok == false → /status has common fields only (details omitted via omitempty)
```
- Balancer implements `StatusDetails() any` (backend name, connected hosts, port, method); backend doesn't.
- Method signature must match *exactly* (return type `any`, not a concrete type) or the assertion silently fails.
- Guard: a compile-time interface satisfaction check in the balancer turns a silent mismatch into a build error.

### Request Flow (balancer)
```
Client → Balancer (port 30081)
         ├── /status        → pkg/server: common fields + balancer StatusDetails
         ├── /next-backend  → handler calls selectBackend(), returns JSON
         └── /*             → ReverseProxy
                                └── Rewrite closure calls selectBackend()
                                └── Sets pr.Out.URL to backend pod IP:port
                                └── Proxy forwards request, streams response back
```

### Discovery (balancer/internal/discovery/)
```
K8s API → SharedInformerFactory → Endpoint Informer
          └── OnAdd/OnUpdate → reconcile() → BackendList.Replace()
          └── OnDelete → BackendList.Replace([])
```
BackendList is thread-safe (RWMutex). `GetAll()` returns a copy of the slice.

---

## Phase 2c: Testing

### Current Test Status

| Package | File | Status | Notes |
|---------|------|--------|-------|
| backend/handlers | handlers_test.go | BROKEN | `NewServiceHandler` no longer takes a name; `/status` + `writeJSON` moved to pkg |
| backend/config | config_test.go | BROKEN | Calls `LoadFromFile()` as package function, not method |
| balancer/handlers | handlers_test.go | BROKEN | Copied from backend, references wrong types/functions |
| balancer/config | config_test.go | BROKEN | Same issue as backend config tests |
| balancer/strategy | (none) | MISSING | No tests yet |
| balancer/discovery | (none) | MISSING | No tests yet |
| pkg/config | (none) | MISSING | No tests yet |
| pkg/server | (none) | MISSING | Good `httptest` target: `/status` with and without `StatusDetailer` |
| pkg/responseutil | (none) | MISSING | Moved from backend handler tests (`WriteJSON`, pod helpers) |
| pkg/logging | (none) | MISSING | No tests yet |

**Why this matters even while shelved:** a test file that doesn't compile stops `go vet` and `golangci-lint` from checking the *whole package*, including non-test code. A broken balancer handler test file hid a real bug (`Register` with a value receiver copying the mutex) until the test file was moved aside.

### What Needs Doing

#### 1. Fix Backend Config Tests
The tests call `LoadFromFile(path)` as a standalone function, but it's now a method on `*Config`. Need to update tests to:
- Create a `&Config{}`, call `conf.LoadFromFile(path)`, check fields
- Create a `&Config{}`, set env vars, call `conf.LoadFromEnv()`, check fields
- Test `conf.Validate()` with missing required fields
- Test the shared `pkgconf.Load(conf, paths)` flow

Test data files already exist in `testdata/`.

#### 2. Fix Balancer Config Tests
Same pattern as backend config — update to use method receivers. Test:
- LoadFromFile with valid config (check all 5 fields)
- LoadFromEnv for each env var (BACKEND_NAME, BACKEND_PORT, etc.)
- Validate with invalid strategy name
- Validate with missing required fields

#### 3. Rewrite Balancer Handler Tests
These were copied from backend and reference `NewServiceHandler`, `ServiceName`, etc. Need fresh tests for `BalanceHandler`. Key things to test:

- **`/status` endpoint**: Returns correct metadata (BackendName, ports, method, connected hosts)
- **`/next-backend` endpoint**: Returns a backend from the list, rotates on subsequent calls
- **`selectBackend()`**: Uses the strategy to pick from the backend list
- **`writeJSON()`**: Same as backend (can reuse test pattern)

Challenge: `NewBalanceHandler` creates a real proxy and needs a `*discovery.BackendList`. You'll need to create a BackendList and populate it with test data. No real K8s needed — just `NewBackendList()` + `Replace()` with fake backends.

#### 4. Add Strategy Tests
Test the RoundRobin implementation:
- Returns backends in order (modulo rotation)
- Handles single backend
- Handles changing backend list sizes
- `NewStrategy("RoundRobin")` returns a RoundRobin
- `IsValid("RoundRobin")` returns true, `IsValid("invalid")` returns false

This is the most straightforward package to test — pure logic, no HTTP or K8s.

#### 5. Add pkg/config Tests
Test the shared config infrastructure:
- `LoadJsonConfig` with valid/invalid JSON files
- `Load()` orchestration: file found vs file not found vs env-only
- `Load()` calls Validate and returns validation errors

You'll need a test struct that implements `ConfigLoader` for this.

#### 6. Add Discovery Tests (stretch goal)
This is harder because it involves K8s client-go. Options:
- Use `fake.NewSimpleClientset()` from `k8s.io/client-go/kubernetes/fake`
- Test `BackendList` methods independently (Replace, GetAll, thread safety)
- Test `reconcile()` with mock endpoint objects

Start with BackendList tests (no K8s dependency), then tackle the informer tests if you're up for it.

### Suggested Order
1. **Strategy tests** — easiest, pure logic, good warm-up
2. **Backend config tests** — straightforward fix, familiar territory
3. **Balancer config tests** — same pattern as backend
4. **pkg/config tests** — tests the shared loader
5. **pkg/server + pkg/responseutil tests** — `/status` with and without details, `WriteJSON`, pod helpers with `t.Setenv`
6. **Balancer handler tests** — more involved, needs BackendList setup
7. **Discovery tests** — hardest, save for last

### Testing Patterns to Use

**Table-driven tests** (idiomatic Go):
```go
tests := []struct {
    name     string
    input    SomeType
    expected SomeType
}{
    {"description", input, expected},
    {"another case", input2, expected2},
}
for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
        result := functionUnderTest(tt.input)
        assert.Equal(t, tt.expected, result)
    })
}
```

**httptest for HTTP handlers**:
```go
req := httptest.NewRequest("GET", "/status", nil)
w := httptest.NewRecorder()
handler.status(w, req)
assert.Equal(t, http.StatusOK, w.Code)
```

**Environment variable cleanup**:
```go
t.Setenv("BACKEND_NAME", "test-service")  // auto-cleaned up after test
```

**Test fixtures**: Use `testdata/` directories for JSON files (Go ignores `testdata/` in builds).

---

## Phase 3b: Shared Server & Status — COMPLETE

**What was built:**
- `pkg/server.Run(reg, port)` — replaces duplicated server setup in both `main.go` files. Standard timeouts, `select` on server error vs shutdown signal, `Shutdown` waits for in-flight requests before returning. Both mains log the error and `os.Exit(1)`.
- `RouteRegistrar` interface — anything with `Register(*http.ServeMux)`. Handlers use pointer receivers (a value receiver copied the handler and its mutex, so `/next-backend` read a stale request count).
- `/status` served by `pkg/server` for every service: pod name, pod IP, service name, start time (recorded in `Run`), plus optional `details`.
- `StatusDetailer` optional interface + type assertion for service-specific details.
- `pkg/responseutil` — shared `WriteJSON` and Downward API helpers.
- Service name comes from the pod's `app` label (Downward API), not config.

**Design decisions (and why):**
- **No base handler / inheritance.** Go reuses code with shared functions (logic), shared structs (data), and interfaces (varying behavior). Embedding is composition, not inheritance: no `super()`, no overriding.
- **Shared routes are installed by the server**, like `healthz.InstallHandler` in Kubernetes or Prometheus `/metrics` — not by a base type.
- **Optional interface over required method**, so services with nothing extra (backend) implement nothing.
- **Functional options deferred.** No real need yet: `NewBalanceHandler` doesn't need them (all fields required, single caller — a params struct or passing config is simpler). The first real need is configurable `pkg/server` timeouts for long responses (Phase 4b).

**Remaining cleanup (optional):**
- Extract the `/status` closure from `Run` into `registerStatus(mux, reg, ...)` in `status.go`
- Move `PodName`/`PodIP`/`ServiceName` from `responseutil` into a `podinfo` package (they aren't response helpers)
- `NewBalanceHandler` still takes 5 positional args — consider a params struct

---

## Phase 4: Observability & Metrics

**Focus:** Instrument the system, make it observable, use metrics to drive load balancing decisions.

**Go topics introduced:** Prometheus client library, HTTP middleware, struct embedding for metric wrappers.

### 4a: Prometheus Metrics
- Add `prometheus/client_golang` dependency
- Instrument balancer with: request count (by backend), latency histogram, active connections gauge, backend health gauge
- Expose `/metrics` endpoint on the balancer
- Deploy Prometheus into kind cluster to scrape metrics
- Deploy Grafana for dashboards
- Builds on existing handler code — metrics are typically added via HTTP middleware wrapping

**How the pieces fit (pull model):**
1. **Record** — the client library keeps counters/histograms in process memory. Code updates them as requests happen.
2. **Expose** — `/metrics` is just another route on the mux (handler provided by the library, `promhttp`). It prints current values as plain text.
3. **Scrape** — the Prometheus server (running separately in kind) GETs `/metrics` every ~15s and stores the time series. Grafana graphs what Prometheus stored.
- The app never pushes metrics anywhere — Prometheus pulls. Prometheus finds pods using K8s service discovery, the same endpoint-watching idea the balancer already uses.

**Where each metric gets recorded:**
| Metric | Where | Why |
|---|---|---|
| Request count, latency histogram (per route/status) | Middleware wrapping the mux | Generic, applies to every request, same before/after shape as logging middleware |
| Request count by backend | In or near the proxy `Rewrite` closure | Middleware doesn't know which backend was picked — that decision happens inside `Rewrite` |
| Active connections gauge | Middleware (increment on entry, decrement on exit) | Wraps the whole request lifetime |
| Backend health gauge | Discovery informer callbacks | Changes when endpoints change, not per request |

**Gotchas:**
- Recording status code in middleware requires wrapping `http.ResponseWriter` — you can't read the status back after `WriteHeader`. A small struct that embeds `ResponseWriter` and records the code is the standard fix (this is the struct embedding topic).
- `promhttp` ships ready-made instrumentation middleware. Write the logging middleware by hand first (Phase 3b), then the library helpers will make sense instead of being magic.
- Keep label values low-cardinality: route patterns and backend addresses are fine, full URLs or request IDs are not (each unique label value is a separate time series).

**Prerequisites:** logging middleware + `pkg/server` from Phase 3b, so `/metrics` registration and the metrics middleware can be wired in one place for both services.

### 4b: Load Simulation & Smarter Strategies

**Goal:** Make one backend look busy on demand, then watch the balancer route around it.

**Go topics introduced:** concurrency-safe counters (`sync/atomic` / mutex), interface redesign, goroutines with `time.Ticker`, streaming with `io.Copy`.

**Suggested order:** load endpoints → simple strategies → open-call tracking + least connections → large transfers → resource polling.

#### 1. Load endpoints on the backend
Everything else depends on being able to make a single backend busy.
- **Slow responses** — e.g. `GET /load?delay=5s`, handler sleeps. Easiest, and the most useful for open-call routing (slow requests pile up as open connections).
- **CPU burn** — spin for a duration. Only meaningful with CPU `resources.limits` set in `deployment.yaml`, otherwise one pod can take the whole kind node.
- **Memory** — allocate and hold a chunk for a duration. Good for resource-based routing, and for watching K8s OOM-kill a pod that exceeds its memory limit.

#### 2. Simple strategies (warm-up)
- **Random** and **weighted round-robin** — new types implementing `Strategy`, plus entries in `IsValid` and `NewStrategy`.
- Low risk way to get comfortable with the `Strategy` interface before redesigning it.

#### 3. Open-call tracking + least connections
- **The current `Strategy` interface can't support this:** `Next(backends, requests)` only gets a global request count. Least connections needs open calls *per backend*. Redesign the interface so RoundRobin keeps working and LeastConnections gets what it needs.
- **Track open calls per backend:** increment when a request is proxied, decrement when it finishes. Requests run concurrently, so the counters must be safe for concurrent use (`sync/atomic` or a mutex).
- **The tricky part:** the backend is chosen inside `Rewrite`, but "request finished" happens elsewhere. Need to carry "which backend did I pick" from start to end of the request. One standard approach: choose the backend in a wrapper around the proxy (knows when the proxy call returns) instead of in `Rewrite` — the middleware pattern, used for real.
- **Bonus:** add open calls per backend to the balancer's `StatusDetails` so `/status` shows routing decisions live.

#### 4. Large file transfers
- Simulate non-JSON traffic: large downloads/uploads of configurable size.
- **Gotcha:** the server's 15s `WriteTimeout` (balancer *and* backend) will cut off long transfers. This is where configurable timeouts in `pkg/server` (e.g. `WithWriteTimeout` functional options) become genuinely needed, not just practice.
- **Streaming:** copy data in chunks with `io.Copy` rather than loading whole files into memory. `ReverseProxy` already streams.

#### 5. Resource-based routing
- The balancer needs to *learn* each backend's load. Hands-on approach: backends report load (e.g. in their own `/status` details), balancer polls every few seconds.
- Polling is a goroutine with a `time.Ticker`, stopped cleanly via `stopCh` or a `context.Context` — a stepping stone to the Phase 5 watcher goroutines.
- Prometheus metrics (4a) are the production version of the same idea.

#### Generating load
- Use a load tool such as `hey` (request count + concurrency) to send many requests at once.
- Add Makefile targets for demos, e.g. "hammer the balancer" and "make one backend slow", so each scenario is one command.

**Success criteria:**
- Make one backend slow, send concurrent traffic, and see least connections shift traffic away from it (visible in `/status` and backend `/ping` counts)
- Large transfers complete through the balancer without timeouts
- Strategy selectable via config: RoundRobin, Random, Weighted, LeastConnections

### 4c: Persistent State (Redis)
- Store request counts in Redis so they survive pod restarts
- Share counts across multiple balancer replicas
- Redis Go client (`go-redis`) uses `context.Context` on every call — natural introduction to threading context through your own code
- Deploy Redis into kind cluster
- Connection management, retries, timeouts

---

## Phase 5: Structured Logging & Config Watching

**Focus:** Production-grade logging and dynamic configuration.

**Go topics introduced:** `context.Context` propagation, `slog` structured logging, file watchers, goroutine lifecycle management with context cancellation.

### 5a: Structured Logging (slog)
- Migrate from `pkg/logging` to `slog` (stdlib since Go 1.21)
- JSON output for log aggregators
- Context-aware logging — attach request IDs to log lines via `r.Context()`
- Deploy Loki + Grafana into kind for log aggregation across pods
- Middleware that injects request ID into context, logger reads it back out

### 5b: Config File Watcher
- Watch config file for changes, reload without pod restart
- Use `fsnotify` or poll-based watcher running in a goroutine
- Goroutine needs a `context.Context` for lifecycle — when the balancer shuts down, the watcher goroutine needs to stop cleanly
- This is where you write your own context-aware code: `select` on context.Done() vs file change events
- Hot-reload strategy changes (switch from RoundRobin to LeastConnections without restart)

### 5c: Environment Watcher / Config Reconciliation
- Periodically check env vars or a config source for changes
- Reconcile current config vs desired config
- Use `context.WithCancel` to manage the watcher goroutine lifecycle
- Use channels to communicate config changes back to the handler
- Ties together: goroutines, channels for data (not just signals), context cancellation, select

---

## Phase 6: Resilience

**Focus:** Handle failure gracefully.

**Go topics introduced:** Custom error types (`errors.Is`/`errors.As`), retry patterns, state machines.

- **Request retry**: On backend failure, try a different backend (with configurable max attempts)
- **Circuit breaker**: Track failure rates per backend, temporarily remove failing backends from rotation, auto-recover after cooldown
- **Health checking**: Active health probes from balancer to backends, separate from K8s endpoint discovery
- **Graceful shutdown**: Drain in-flight requests before stopping, `context.WithTimeout` on shutdown
- **Custom error types**: `BackendUnavailableError`, `CircuitOpenError` — use `errors.Is`/`errors.As` for typed error handling

---

## Useful Commands

**Development:**
```bash
make help                    # Show all targets
make test                    # Run all tests
make lint                    # Run golangci-lint
make build                   # Build backend binary
```

**Docker + Kind:**
```bash
make docker-build            # Build both images
make kind                    # Create/use kind cluster
make k8s-deploy              # Deploy everything
make k8s-update              # Rebuild + redeploy everything
make k8s-update-backend      # Rebuild + redeploy backend only
make k8s-update-balancer     # Rebuild + redeploy balancer only
make k8s-status              # Show pods, services, deployments
make k8s-test                # Test balancer endpoints
```

**Kubernetes:**
```bash
kubectl get pods -n go-balancer
kubectl logs -f deployment/balancer -n go-balancer
kubectl get endpoints backend-service -n go-balancer
kubectl scale deployment/backend --replicas=5 -n go-balancer
```

**Testing:**
```bash
cd backend && go test -v ./...                    # All backend tests
cd backend && go test -v ./internal/config/       # Backend config tests only
cd balancer && go test -v ./...                   # All balancer tests
cd balancer && go test -v ./internal/strategy/    # Strategy tests only
```

---

## Common Go Gotchas (from Python)

1. **No exceptions** — check `err != nil` after every function call
2. **`append` returns a new slice** — `slice = append(slice, item)`, not `slice.append(item)`
3. **Constructors are functions, not methods** — `func NewThing()` not `func (t *Thing) NewThing()`
4. **Capitalization = visibility** — Uppercase = exported, lowercase = unexported
5. **Zero values exist** — `int` is `0`, `string` is `""`, `bool` is `false` (not nil)
6. **Interfaces are satisfied implicitly** — no `implements` keyword
7. **Don't pass pointer to interface** — `ConfigLoader` not `*ConfigLoader`
8. **`:=` is for new variables only** — use `=` for struct field assignment
9. **`fmt.Sprintf` not `fmt.SprintF`** — lowercase `f`, and `%w` only works in `fmt.Errorf`
10. **Method receivers must be consistent** — pointer receiver `(t *Thing)` vs value receiver `(t Thing)`

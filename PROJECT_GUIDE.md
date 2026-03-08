# Go Load Balancer Learning Project - Your Guide

## Project Goal
Build a working load balancer in Go deployed to Kubernetes (kind) to learn:
- Go fundamentals and idioms
- HTTP servers and reverse proxying
- Kubernetes service discovery and networking
- Container orchestration

## Project Status

### Phase 1: Backend Service - COMPLETE
- Backend HTTP service with `/status` and `/ping` endpoints
- Config loaded from JSON file with env var overrides
- Pod metadata exposed via Downward API (POD_NAME, POD_IP)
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

### Phase 2c: Testing - IN PROGRESS
Current focus. See details below.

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
│   │   ├── handlers/handlers.go       # BalanceHandler, proxy, routes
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
│   │   ├── handlers/handlers.go       # ServiceHandler, /status, /ping
│   │   └── handlers/handlers_test.go  # WORKING (5 tests passing)
│   ├── Dockerfile
│   ├── go.mod / go.sum
│   └── config.json
│
├── pkg/                               # Shared packages
│   ├── config/config.go               # ConfigLoader interface, Load(), LoadJsonConfig
│   ├── logging/logging.go             # Leveled logging (Debug/Info/Warning/Error)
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
  "port": 8080,
  "name": "backend"
}
```
Env overrides: `SERVICE_NAME`, `SERVICE_PORT`, `LOG_LEVEL`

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

### Request Flow (balancer)
```
Client → Balancer (port 30081)
         ├── /status        → handler returns balancer metadata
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
| backend/handlers | handlers_test.go | PASSING (5 tests) | Tests /status, /ping, writeJSON |
| backend/config | config_test.go | BROKEN | Calls `LoadFromFile()` as package function, not method |
| balancer/handlers | handlers_test.go | BROKEN | Copied from backend, references wrong types/functions |
| balancer/config | config_test.go | BROKEN | Same issue as backend config tests |
| balancer/strategy | (none) | MISSING | No tests yet |
| balancer/discovery | (none) | MISSING | No tests yet |
| pkg/config | (none) | MISSING | No tests yet |
| pkg/logging | (none) | MISSING | No tests yet |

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
5. **Shared handler package (pkg/handlers/)** — extract common code, add functional options (see Phase 3b below)
6. **Balancer handler tests** — more involved, needs BackendList setup. Do after shared handler refactor so tests target the final API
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

## Phase 3b: Shared Handler Package — PLANNED

**Focus:** Extract duplicated handler utilities into `pkg/handlers/`, introduce interfaces and functional options.

**Why now (after config/logging tests, before handler tests):**
Handler tests should target the final API. Refactoring handlers first means you write tests once against the clean version, instead of writing tests then immediately breaking them with a refactor.

**Duplicated code between backend and balancer handlers:**
- `writeJSON(w, status, data)` — identical in both
- `getPodName()` — identical in both
- JSON response pattern (set content-type, encode, handle errors)

**Extraction candidates for `pkg/handlers/`:**
- `WriteJSON(w, status, data)` — shared JSON response helper
- `GetPodName()` / `GetPodIP()` — Downward API helpers
- Handler interface — common `Register(mux)` pattern both handlers share

**Functional options pattern for constructors:**
`NewBalanceHandler` currently takes 5 positional args and growing. Refactor to:
```go
handler := handlers.NewBalanceHandler(
    handlers.WithBackendName("backend-service"),
    handlers.WithBackendPort(8080),
    handlers.WithStrategy("RoundRobin"),
    handlers.WithBackends(backendList),
)
```
Each `With...` function returns an `Option` type. The constructor applies defaults, then overrides with provided options. Benefits:
- Readable at the call site (named parameters instead of positional)
- Easy to add fields without breaking callers
- Sensible defaults for optional fields
- Cleaner test setup (only specify what matters for each test)

**Success criteria:**
- Both handlers use shared `WriteJSON`, `GetPodName`
- `NewBalanceHandler` uses functional options
- All existing functionality preserved
- Handler tests written against the final API

---

## Phase 3c: Future Enhancements

Ideas for after testing and refactoring are solid:

- **Additional strategies**: LeastConnections, Random, Weighted
- **Health checking**: Active health checks, remove unhealthy backends from rotation
- **Request retry**: Try different backend on failure
- **Circuit breaker**: Stop sending to failing backends, auto-recover
- **Metrics**: Prometheus `/metrics` endpoint, request counts, latency
- **Structured logging**: Migrate to `slog` (stdlib since Go 1.21)
- **Graceful shutdown improvements**: Drain in-flight requests
- **Multiple LB replicas**: Handle independent round-robin counters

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

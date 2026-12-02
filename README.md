# Probe

**A lightweight Go reconnaissance dashboard for authorized asset health checks.**

Probe is evolving from its original Python and shell scripts into a focused Go application with a modern browser interface. The dashboard checks HTTP availability for domains and URLs you own or are explicitly authorized to assess.

> Only assess systems you own or have clear written permission to test. You are responsible for complying with applicable laws and service policies.

## Features

- Go backend using the standard library; no third-party Go dependencies.
- Responsive dark dashboard with live progress and result metrics.
- Up to 10 concurrent HTTP checks.
- Response status, latency, page title and connection errors.
- HTTP/HTTPS validation, duplicate removal and a 100-target limit.
- JSON API and embedded UI served from one binary.
- Go unit tests.

## Requirements

- Go 1.23 or newer.

## Quick start

```bash
git clone https://github.com/abisecops/Probe.git
cd Probe
go run .
```

Open http://127.0.0.1:8080.

Build a standalone binary:

```bash
go build -o probe .
./probe
```

Or use Make:

```bash
make run
make test
make build
```

## Configuration

Probe listens on 127.0.0.1:8080 by default. Set PROBE_ADDR to change the bind address:

```bash
PROBE_ADDR=0.0.0.0:8080 ./probe
```

Only expose the dashboard on a trusted network. This version has no authentication; do not publish it directly to the internet.

## API

### Start an assessment

POST /api/scans

```json
{"targets":["example.com","https://api.example.com"]}
```

Accepts up to 100 unique HTTP or HTTPS targets and returns HTTP 202 with a scan ID.

### Read results

GET /api/scans/{id}

Returns status, progress and collected results.

### Health

GET /healthz

Returns a JSON health response.

## Scope and responsible use

Probe sends ordinary HTTP GET requests to supplied targets. It reports reachability and basic response metadata. It does not exploit vulnerabilities, brute-force subdomains, bypass access controls or perform intrusive testing. The UI authorization checkbox is an operator reminder, not a technical authorization mechanism.

## Development

```bash
go test ./...
gofmt -w .
```

## Project layout

```text
.
├── main.go
├── main_test.go
├── go.mod
├── Makefile
└── web/
    └── index.html
```

The original Python and shell implementation remains in the repository for reference while the Go dashboard is developed.

## Roadmap

- [ ] Export results as JSON and CSV
- [ ] Persistent scan history
- [ ] Configurable timeout and concurrency
- [ ] Authentication for shared deployments
- [ ] Optional DNS and TLS metadata checks

## License

The repository's existing MIT license applies. See LICENSE.md.

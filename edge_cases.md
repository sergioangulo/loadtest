# Edge Cases

Documented edge cases not yet implemented. These should be considered for future iterations.

## Config / Validation
- **Overlapping phases** — phases with overlapping time ranges (e.g., phase 0-10 and phase 5-15) are currently accepted without warning
- **Gaps between phases** — if phases have gaps (e.g., 0-10 then 15-20), seconds 10-15 produce no requests but no warning is given
- **Very high RPS** — no upper limit on RPS; could exhaust file descriptors or memory
- **Empty method** — an empty HTTP method string is accepted (defaults to whatever Go's http.NewRequest does)
- **Invalid URL schemes** — non-HTTP URLs (e.g., ftp://) are not explicitly rejected
- **Very large body** — no size limit on request body

## Execution
- **DNS resolution failures** — treated as generic errors, not distinguished from connection errors
- **Timeouts vs errors** — both are lumped into the error category; could separate timeout-specific stats
- **TLS certificate validation** — currently disabled (InsecureSkipVerify=true); should be configurable
- **Redirect following** — Go's http.Client follows redirects by default; should be configurable
- **Connection reuse** — connections are reused via keep-alive; may not represent real-world cold-start scenarios

## Statistics
- **Percentile with 0 results** — returns 0 duration (handled)
- **Percentile with 1 result** — works but p99 equals p50 (expected)
- **Clock skew in per-second stats** — if a request takes longer than 1 second, it still counts toward its start second
- **Concurrent access to collector** — thread-safe via mutex (handled)

## Report
- **Very large datasets** — generating an HTML report with >100k data points may produce a very large file and slow browser rendering
- **Status code 0** — connection errors produce status code 0, excluded from status code distribution chart
- **Chart.js CDN dependency** — report requires internet access to load Chart.js; could embed it

## Web UI
- **Concurrent test runs** — multiple simultaneous /api/run requests will run in parallel without queueing
- **Long-running tests** — HTTP timeout on the /api/run endpoint; browser may timeout before test completes
- **XSS in config** — user input in JSON editor is not sanitized before being used in the report template
- **No authentication** — web UI has no auth; should only be used on localhost/trusted networks

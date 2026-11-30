# Gobuster Modernization & Windows GUI Documentation

This document summarizes the bugs fixed, obsolete components modernized, backend enhancements added, and the new native Windows WPF GUI (**Gobuster Studio**) created while preserving full backward compatibility with the Gobuster CLI.

---

## 1. Bugs Fixed in the Go Core & CLI

| Component | Issue Found | Fix Applied |
| :--- | :--- | :--- |
| `gobusterdns/gobusterdns.go` | **Nil-pointer panic & inverted error logic** in CNAME lookup error handling: `!errors.As(err, &wErr) && !wErr.IsNotFound` dereferenced `nil` `wErr` whenever `err` was not `*net.DNSError` and silently swallowed non-NotFound DNS errors. | Changed condition to `!errors.As(err, &wErr) || !wErr.IsNotFound`. |
| `cli/options.go` | **Discover pattern broken without `-p`**: `ParseGlobalOptions` called `os.Stat(opts.PatternFile)` instead of `os.Stat(opts.DiscoverPatternFile)`, failing whenever `-pd` was used standalone. | Fixed to stat `opts.DiscoverPatternFile`, and skipped blank lines in pattern files. |
| `cli/options.go` | **`--local-ip` broken for IPv4**: Appended `:0` and passed `ip:0` to `net.ResolveIPAddr("ip", ...)`, which does not accept ports and failed for IPv4 addresses. | Added `parseLocalIP()` handling bare IPv4, bare IPv6, `host:port`, `[ipv6]:port`, and hostname fallback cleanly. |
| `cli/options.go` | **Missing `--threads` validation**: `--threads 0` caused an infinite hang; negative values panicked `sync.WaitGroup`. | Added validation in both `ParseGlobalOptions` and `libgobuster.NewGobuster` requiring `threads > 0`. |
| `cli/options.go` | **Copy-paste CLI help text bugs**: `--method` had usage `"the password to the p12 file"`; typos in PEM/P12 flag descriptions. | Fixed usage strings for `--method`, `--client-cert-pem`, and `--client-cert-p12`. |
| `cli/options.go` | **Dropped intermediate CA certs in PKCS#12**: `pkcs12.DecodeChain` discarded `caCerts`, breaking client TLS auth requiring intermediate chains. | Included all decoded `caCerts` in `tls.Certificate.Certificate`. |
| `libgobuster/libgobuster.go` | **Premature exit on slow STDIN (`-w -`)**: Completion check `RequestsExpected() == RequestsIssued()` fired every 200ms and exited with `0 == 0` if stdin paused >200ms before sending data. | Tracked `wordlistDone` via `atomic.Bool` so completion only triggers once the wordlist reader finishes and all requests complete. Also raised `bufio.Scanner` buffer limit to 1 MB. |
| `gobusterdir/gobusterdir.go` | **`--force` still aborted on wildcard errors**: When `--force` was set and wildcard check failed or matched a wildcard status, `PreRun` still returned `WildcardError`. | When `--force` is enabled, wildcard/precheck failures emit a warning and allow scanning to continue. |
| `gobustervhost`, `gobusterfuzz`, `gobusters3`, `gobustergcs` | **Dropped HTTP options**: All four plugins omitted `TLSRenegotiation` and `LocalAddr` when constructing `BasicHTTPOptions`, causing `--local-ip`, `--interface`, and `--tls-renegotiation` to be silently ignored. | Forwarded `TLSRenegotiation` and `LocalAddr` in all plugins. |
| `gobusterfuzz/gobusterfuzz.go` | **Empty POST body on retry & map mutation during iteration**: `strings.NewReader` was created once before the retry loop (sending an empty body on retries after EOF), and `url.Values` was mutated while iterating. | Recreated `strings.NewReader` per retry attempt and built a new `url.Values` map cleanly. |
| `gobusterdns/gobusterdns.go` & `cli/tftp/tftp.go` | **IPv6 address formatting**: Checking `!strings.Contains(addr, ":")` failed on bare IPv6 addresses and mutated captured `server` inside the dialer closure. | Switched to `net.SplitHostPort` / `net.JoinHostPort`, computed once outside the dialer closure. |
| `libgobuster/http.go` | **Case-sensitive `Host` header check & nil logger guard**: Only matched exact `"Host"` header casing. | Used `strings.EqualFold(h.Name, "Host")` and guarded `client.logger != nil`. |
| `cli/gobuster.go` | **Ticker leak**: `progressWorker` created `time.NewTicker` without `defer tick.Stop()`. | Added `defer tick.Stop()`. |

---

## 2. Modernizations & Backend Enhancements

- **Custom DNS Resolvers Enabled on Windows**: Removed the obsolete `runtime.GOOS == "windows"` block in `cli/dns/dns.go`. With Go 1.20+ (built with Go 1.26), `net.Resolver{PreferGo: true, Dial: ...}` works natively on Windows (verified with `--resolver 1.1.1.1:53`).
- **Modern Random User-Agents (`libgobuster/useragents.go`)**: Replaced the legacy 2008–2016 list (Firefox 3.5, Chrome 0.2, Windows XP/Vista) with current desktop & mobile Chrome, Edge, Firefox, and Safari User-Agents.
- **Structured NDJSON Output (`--json`)**: Added a global `--json` flag and `libgobuster.StructuredResult` interface implemented across all 7 modes (`dir`, `dns`, `vhost`, `fuzz`, `s3`, `gcs`, `tftp`). Emits clean newline-delimited JSON events (`start`, `progress`, `result`, `message`, `error`, `done`) with HTML escaping disabled — useful both for CLI automation/pipelines and real-time GUI telemetry. Traditional CLI output remains 100% unchanged when `--json` is omitted.
- **HTTPS S3 Result URLs**: Updated `gobusters3/result.go` to display `https://` matching the HTTPS requests actually sent.

---

## 3. Modern Windows WPF GUI (`gui/GobusterGUI`)

Built **Gobuster Studio**, a native **.NET 10 WPF** desktop application (`gui/GobusterGUI/`) featuring:

- **Full Coverage of All 7 Gobuster Modes**: `DIR`, `DNS`, `VHOST`, `FUZZ`, `S3`, `GCS`, and `TFTP`, with dedicated mode-specific forms plus a collapsible **Advanced HTTP, Auth, Proxy & TLS** section.
- **Wordlist Flexibility**: Browse wordlist files (auto-detecting `wordlist.txt` when present) or toggle **Inline Wordlist (STDIN)** to type/paste words directly without creating a file.
- **Real-Time Telemetry & Execution**: Live progress bar, Discovered count, Requests (`issued / expected`), Throughput (`req/s`), Elapsed time, Error counter, and instant Stop/Cancel (terminating the process tree cleanly).
- **Interactive Results Grid**: Sortable columns adapted per mode, color-coded HTTP status badges (`2xx` emerald, `3xx` cyan, `4xx` amber, `5xx` rose), instant search filter, status-code filter chips, double-click to open URLs in browser, and context menu actions.
- **CLI Command Preview**: Live, properly quoted `gobuster` command preview with one-click Copy so power users can seamlessly move between GUI and terminal.
- **Export & Profiles**: Export filtered results to **CSV**, **JSON**, or **TXT**; save and reload scan configurations as `.gobuster.json` profiles; browse past runs in the **History** tab.
- **Dark & Light Themes**: Modern Fluent-inspired Dark (default) and Light themes with native Windows DWM immersive dark title bar support.

### Building & Running

```powershell
# Build Windows gobuster.exe (via Go / WSL Go)
GOOS=windows GOARCH=amd64 go build -trimpath -o gobuster.exe .

# Build & run the Windows WPF GUI
dotnet build gui\GobusterGUI\GobusterGUI.csproj -c Release
.\gui\GobusterGUI\bin\Release\net10.0-windows\GobusterGUI.exe

# Run Go test suite
go test -v -race ./...

# Run C# GUI service & integration tests
dotnet run --project gui\GobusterGUI.Tests\GobusterGUI.Tests.csproj -c Release
```

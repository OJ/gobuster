using System.Diagnostics;
using System.Text;
using System.Text.Json;
using GobusterGUI.Models;

namespace GobusterGUI.Services;

public sealed record ScanProgressUpdate(int Issued, int Expected, double Percent);

public sealed record ScanDoneUpdate(int Issued, int Expected, double Percent, long ElapsedMs, string? Error, bool WasCancelled);

public sealed class GobusterRunner
{
    public event Action<string>? ConfigReceived;
    public event Action<ScanResultItem>? ResultReceived;
    public event Action<ScanProgressUpdate>? ProgressReceived;
    public event Action<LogEntry>? LogReceived;
    public event Action<ScanDoneUpdate>? Completed;

    private int _resultIndex;

    public async Task RunAsync(string binaryPath, ScanConfig config, CancellationToken ct)
    {
        _resultIndex = 0;
        var args = GobusterArgBuilder.BuildArgs(config, includeJsonFlag: true);

        var psi = new ProcessStartInfo
        {
            FileName = binaryPath,
            RedirectStandardOutput = true,
            RedirectStandardError = true,
            RedirectStandardInput = config.UseInlineWordlist,
            UseShellExecute = false,
            CreateNoWindow = true,
            StandardOutputEncoding = Encoding.UTF8,
            StandardErrorEncoding = Encoding.UTF8,
        };

        foreach (var a in args)
        {
            psi.ArgumentList.Add(a);
        }

        using var process = new Process { StartInfo = psi, EnableRaisingEvents = true };
        var sw = Stopwatch.StartNew();
        bool doneEmitted = false;
        string? lastStderrError = null;

        try
        {
            if (!process.Start())
            {
                Completed?.Invoke(new ScanDoneUpdate(0, 0, 0, 0, "Failed to start gobuster.exe process.", false));
                return;
            }

            using var cancelReg = ct.Register(() =>
            {
                try
                {
                    if (!process.HasExited)
                        process.Kill(entireProcessTree: true);
                }
                catch
                {
                    // Process already exited
                }
            });

            // Feed inline wordlist into STDIN if enabled
            Task stdinTask = Task.CompletedTask;
            if (config.UseInlineWordlist)
            {
                var inlineData = config.InlineWordlist ?? "";
                stdinTask = Task.Run(async () =>
                {
                    try
                    {
                        await process.StandardInput.WriteAsync(inlineData);
                        if (!inlineData.EndsWith('\n'))
                            await process.StandardInput.WriteLineAsync();
                        await process.StandardInput.FlushAsync();
                    }
                    catch
                    {
                        // Pipe closed early (e.g. PreRun failed or cancelled)
                    }
                    finally
                    {
                        try { process.StandardInput.Close(); } catch { }
                    }
                }, CancellationToken.None);
            }

            var stderrTask = Task.Run(async () =>
            {
                while (await process.StandardError.ReadLineAsync() is { } errLine)
                {
                    if (string.IsNullOrWhiteSpace(errLine)) continue;
                    lastStderrError = errLine.Trim();
                    LogReceived?.Invoke(new LogEntry { Level = "ERROR", Message = lastStderrError });
                }
            }, CancellationToken.None);

            while (await process.StandardOutput.ReadLineAsync() is { } line)
            {
                if (string.IsNullOrWhiteSpace(line)) continue;
                ProcessJsonLine(line, config.Mode, ref doneEmitted);
            }

            await Task.WhenAll(stdinTask, stderrTask, process.WaitForExitAsync(CancellationToken.None));
            sw.Stop();

            if (!doneEmitted)
            {
                string? err = ct.IsCancellationRequested
                    ? null
                    : (process.ExitCode != 0 ? (lastStderrError ?? $"Gobuster exited with code {process.ExitCode}") : null);
                Completed?.Invoke(new ScanDoneUpdate(0, 0, ct.IsCancellationRequested ? 0 : 100, sw.ElapsedMilliseconds, err, ct.IsCancellationRequested));
            }
        }
        catch (Exception ex)
        {
            sw.Stop();
            Completed?.Invoke(new ScanDoneUpdate(0, 0, 0, sw.ElapsedMilliseconds, ex.Message, ct.IsCancellationRequested));
        }
    }

    private void ProcessJsonLine(string line, ScanMode mode, ref bool doneEmitted)
    {
        try
        {
            using var doc = JsonDocument.Parse(line);
            var root = doc.RootElement;
            var type = GetString(root, "type");

            switch (type)
            {
                case "start":
                    var cfgText = GetString(root, "config");
                    ConfigReceived?.Invoke(cfgText);
                    LogReceived?.Invoke(new LogEntry { Level = "INFO", Message = $"Started {GetString(root, "mode")} (Gobuster v{GetString(root, "version")})" });
                    break;

                case "progress":
                    var issued = GetInt(root, "issued");
                    var expected = GetInt(root, "expected");
                    var pct = GetDouble(root, "percent");
                    ProgressReceived?.Invoke(new ScanProgressUpdate(issued, expected, pct));
                    break;

                case "result":
                    var item = ParseResult(root, mode);
                    ResultReceived?.Invoke(item);
                    break;

                case "message":
                    var level = GetString(root, "level").ToUpperInvariant();
                    if (string.IsNullOrEmpty(level)) level = "INFO";
                    LogReceived?.Invoke(new LogEntry { Level = level, Message = GetString(root, "message") });
                    break;

                case "error":
                    LogReceived?.Invoke(new LogEntry { Level = "ERROR", Message = GetString(root, "error") });
                    break;

                case "done":
                    doneEmitted = true;
                    var errMsg = GetString(root, "error");
                    Completed?.Invoke(new ScanDoneUpdate(
                        GetInt(root, "issued"),
                        GetInt(root, "expected"),
                        GetDouble(root, "percent"),
                        GetLong(root, "elapsed_ms"),
                        string.IsNullOrWhiteSpace(errMsg) ? null : errMsg,
                        false));
                    break;
            }
        }
        catch
        {
            // Non-JSON line (e.g. unexpected library log)
            LogReceived?.Invoke(new LogEntry { Level = "INFO", Message = line });
        }
    }

    private ScanResultItem ParseResult(JsonElement root, ScanMode mode)
    {
        var idx = Interlocked.Increment(ref _resultIndex);
        var raw = GetString(root, "raw");
        var item = new ScanResultItem
        {
            Index = idx,
            Mode = mode,
            Raw = raw,
            Timestamp = DateTime.Now,
        };

        if (!root.TryGetProperty("data", out var data) || data.ValueKind != JsonValueKind.Object)
        {
            item.Target = raw;
            return item;
        }

        switch (mode)
        {
            case ScanMode.Dir:
                var fullUrl = GetString(data, "url");
                var path = GetString(data, "path");
                item.Target = string.IsNullOrEmpty(fullUrl) ? path : fullUrl;
                item.Word = path;
                item.OpenableUrl = fullUrl;
                item.StatusCode = GetNullableInt(data, "status_code");
                item.Size = GetNullableLong(data, "size");
                item.Redirect = GetString(data, "location");
                item.Details = string.IsNullOrEmpty(item.Redirect) ? "" : $"--> {item.Redirect}";
                break;

            case ScanMode.Dns:
                var sub = GetString(data, "subdomain");
                var cname = GetString(data, "cname");
                var ips = new List<string>();
                if (data.TryGetProperty("ips", out var ipsEl) && ipsEl.ValueKind == JsonValueKind.Array)
                {
                    foreach (var ip in ipsEl.EnumerateArray())
                        if (ip.ValueKind == JsonValueKind.String) ips.Add(ip.GetString() ?? "");
                }
                item.Target = sub;
                item.OpenableUrl = string.IsNullOrEmpty(sub) ? "" : $"https://{sub}";
                item.Details = ips.Count > 0 ? string.Join(", ", ips) : "";
                if (!string.IsNullOrEmpty(cname))
                    item.Redirect = $"CNAME: {cname}";
                break;

            case ScanMode.Vhost:
                var vhost = GetString(data, "vhost");
                item.Target = vhost;
                item.OpenableUrl = string.IsNullOrEmpty(vhost) ? "" : $"http://{vhost}";
                item.StatusCode = GetNullableInt(data, "status_code");
                item.Size = GetNullableLong(data, "size");
                item.Redirect = GetString(data, "location");
                item.Details = string.IsNullOrEmpty(item.Redirect) ? "" : $"--> {item.Redirect}";
                break;

            case ScanMode.Fuzz:
                var fuzzPath = GetString(data, "path");
                var word = GetString(data, "word");
                item.Target = fuzzPath;
                item.Word = word;
                item.OpenableUrl = fuzzPath;
                item.StatusCode = GetNullableInt(data, "status_code");
                item.Size = GetNullableLong(data, "size");
                item.Redirect = GetString(data, "location");
                item.Details = $"Word: {word}" + (string.IsNullOrEmpty(item.Redirect) ? "" : $" | --> {item.Redirect}");
                break;

            case ScanMode.S3:
            case ScanMode.Gcs:
                var bucket = GetString(data, "bucket");
                var bUrl = GetString(data, "url");
                var bStatus = GetString(data, "status");
                item.Target = string.IsNullOrEmpty(bUrl) ? bucket : bUrl;
                item.Word = bucket;
                item.OpenableUrl = bUrl;
                item.Details = bStatus;
                break;

            case ScanMode.Tftp:
                item.Target = GetString(data, "filename");
                item.Size = GetNullableLong(data, "size");
                item.Details = GetString(data, "error");
                break;
        }

        return item;
    }

    private static string GetString(JsonElement el, string prop) =>
        el.TryGetProperty(prop, out var v) && v.ValueKind == JsonValueKind.String ? v.GetString() ?? "" : "";

    private static int GetInt(JsonElement el, string prop) =>
        el.TryGetProperty(prop, out var v) && v.TryGetInt32(out var n) ? n : 0;

    private static int? GetNullableInt(JsonElement el, string prop)
    {
        if (el.TryGetProperty(prop, out var v) && v.TryGetInt32(out var n) && n >= 0) return n;
        return null;
    }

    private static long GetLong(JsonElement el, string prop) =>
        el.TryGetProperty(prop, out var v) && v.TryGetInt64(out var n) ? n : 0;

    private static long? GetNullableLong(JsonElement el, string prop)
    {
        if (el.TryGetProperty(prop, out var v) && v.TryGetInt64(out var n) && n >= 0) return n;
        return null;
    }

    private static double GetDouble(JsonElement el, string prop) =>
        el.TryGetProperty(prop, out var v) && v.TryGetDouble(out var n) ? n : 0;
}

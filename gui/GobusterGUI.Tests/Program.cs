using System.IO;
using System.Net;
using System.Text;
using GobusterGUI.Models;
using GobusterGUI.Services;

int passed = 0;
int failed = 0;

void Assert(bool cond, string name)
{
    if (cond)
    {
        Console.WriteLine($"[PASS] {name}");
        passed++;
    }
    else
    {
        Console.WriteLine($"[FAIL] {name}");
        failed++;
    }
}

// 1. Binary Locator
var bin = GobusterBinaryLocator.FindBinary();
Assert(bin != null && File.Exists(bin), $"GobusterBinaryLocator found binary: {bin}");

// 2. ArgBuilder validation & argument generation across all 7 modes
{
    var cfg = new ScanConfig
    {
        Mode = ScanMode.Dir,
        Url = "http://127.0.0.1:8080",
        UseInlineWordlist = true,
        InlineWordlist = "admin\nlogin",
        DirStatusCodes = "200,301",
        DirExtensions = "php,html",
        Headers = "X-Test: 1\nAuthorization: Bearer abc"
    };
    Assert(GobusterArgBuilder.Validate(cfg) == null, "ArgBuilder validates DIR config");
    var cliArgs = GobusterArgBuilder.BuildArgs(cfg, includeJsonFlag: true);
    Assert(cliArgs[0] == "dir" && cliArgs.Contains("-s") && cliArgs.Contains("-b") && cliArgs.Contains("") && cliArgs.Contains("--json"),
        "ArgBuilder DIR clears -b when -s is set and appends --json");
    var preview = GobusterArgBuilder.BuildDisplayCommand(cfg);
    Assert(preview.StartsWith("gobuster dir ") && preview.Contains("-H \"X-Test: 1\""),
        "ArgBuilder produces clean quoted CLI preview");
}

{
    var cfg = new ScanConfig { Mode = ScanMode.Fuzz, Url = "http://127.0.0.1/no-keyword", UseInlineWordlist = true, InlineWordlist = "a" };
    Assert(GobusterArgBuilder.Validate(cfg) != null, "ArgBuilder rejects FUZZ without FUZZ keyword");
    cfg.Url = "http://127.0.0.1/FUZZ";
    Assert(GobusterArgBuilder.Validate(cfg) == null, "ArgBuilder accepts FUZZ with FUZZ keyword");
}

{
    var cfg = new ScanConfig { Mode = ScanMode.Dns, DnsDomain = "example.com", DnsProtocol = "tcp", UseInlineWordlist = true, InlineWordlist = "www" };
    Assert(GobusterArgBuilder.Validate(cfg) != null, "ArgBuilder rejects DNS tcp without resolver");
    cfg.DnsResolver = "1.1.1.1:53";
    Assert(GobusterArgBuilder.Validate(cfg) == null, "ArgBuilder accepts DNS tcp with custom resolver");
}

{
    var cfg = new ScanConfig { Mode = ScanMode.S3, UseInlineWordlist = true, InlineWordlist = "mybucket", CloudShowFiles = false, CloudMaxFiles = 10 };
    var cliArgs = GobusterArgBuilder.BuildArgs(cfg, includeJsonFlag: true);
    Assert(cliArgs[0] == "s3" && cliArgs.Contains("--show-files=false") && cliArgs.Contains("-m") && cliArgs.Contains("10"), "ArgBuilder builds S3 args");
}

{
    var cfg = new ScanConfig { Mode = ScanMode.Tftp, TftpServer = "127.0.0.1:69", UseInlineWordlist = true, InlineWordlist = "boot.bin" };
    var cliArgs = GobusterArgBuilder.BuildArgs(cfg, includeJsonFlag: true);
    Assert(cliArgs[0] == "tftp" && cliArgs.Contains("-s") && cliArgs.Contains("127.0.0.1:69"), "ArgBuilder builds TFTP args");
}

// 3. ExportService + Profile Save/Load round-trip
{
    var tmpDir = Directory.CreateTempSubdirectory("gobuster_gui_test_");
    try
    {
        var items = new List<ScanResultItem>
        {
            new() { Index = 1, Mode = ScanMode.Dir, Target = "http://127.0.0.1/admin", StatusCode = 200, Size = 42, Details = "ok", Raw = "/admin (Status: 200) [Size: 42]" },
            new() { Index = 2, Mode = ScanMode.Dir, Target = "http://127.0.0.1/redir", StatusCode = 302, Size = 0, Redirect = "/login", Details = "--> /login", Raw = "/redir (Status: 302) [Size: 0] [--> /login]" }
        };

        var csvPath = Path.Combine(tmpDir.FullName, "out.csv");
        var jsonPath = Path.Combine(tmpDir.FullName, "out.json");
        var txtPath = Path.Combine(tmpDir.FullName, "out.txt");
        var profPath = Path.Combine(tmpDir.FullName, "profile.gobuster.json");

        ExportService.ExportCsv(csvPath, items);
        ExportService.ExportJson(jsonPath, items);
        ExportService.ExportText(txtPath, items);

        Assert(File.ReadAllText(csvPath).Contains("http://127.0.0.1/admin,200,42"), "ExportService CSV writes structured rows");
        Assert(File.ReadAllText(jsonPath).Contains("\"StatusCode\": 302"), "ExportService JSON writes valid JSON");
        Assert(File.ReadAllText(txtPath).Contains("[--> /login]"), "ExportService TXT writes raw lines");

        var cfg = new ScanConfig { Mode = ScanMode.Vhost, Url = "http://10.0.0.1", VhostDomain = "corp.local", Threads = 25 };
        ExportService.SaveProfile(profPath, cfg);
        var loaded = ExportService.LoadProfile(profPath);
        Assert(loaded != null && loaded.Mode == ScanMode.Vhost && loaded.VhostDomain == "corp.local" && loaded.Threads == 25,
            "ExportService Profile Save/Load round-trip");
    }
    finally
    {
        tmpDir.Delete(true);
    }
}

// 4. Live GobusterRunner integration test against local HttpListener
{
    using var listener = new HttpListener();
    int port;
    using (var sock = new System.Net.Sockets.TcpListener(IPAddress.Loopback, 0))
    {
        sock.Start();
        port = ((IPEndPoint)sock.LocalEndpoint).Port;
        sock.Stop();
    }
    listener.Prefixes.Add($"http://127.0.0.1:{port}/");
    listener.Start();

    var srvCts = new CancellationTokenSource();
    var srvTask = Task.Run(async () =>
    {
        while (!srvCts.IsCancellationRequested)
        {
            try
            {
                var ctx = await listener.GetContextAsync();
                _ = Task.Run(() =>
                {
                    var path = ctx.Request.Url?.AbsolutePath ?? "/";
                    byte[] body;
                    if (path == "/secret")
                    {
                        ctx.Response.StatusCode = 200;
                        body = Encoding.UTF8.GetBytes("TOP_SECRET");
                    }
                    else if (path == "/go")
                    {
                        ctx.Response.StatusCode = 302;
                        ctx.Response.Headers["Location"] = "/secret";
                        body = [];
                    }
                    else
                    {
                        ctx.Response.StatusCode = 404;
                        body = Encoding.UTF8.GetBytes("nope");
                    }
                    ctx.Response.ContentLength64 = body.Length;
                    if (body.Length > 0) ctx.Response.OutputStream.Write(body, 0, body.Length);
                    ctx.Response.OutputStream.Close();
                });
            }
            catch { break; }
        }
    });

    var runner = new GobusterRunner();
    var results = new List<ScanResultItem>();
    ScanDoneUpdate? done = null;
    bool gotProgress = false;
    runner.ResultReceived += r => { lock (results) results.Add(r); };
    runner.ProgressReceived += _ => gotProgress = true;
    runner.Completed += d => done = d;

    var cfg = new ScanConfig
    {
        Mode = ScanMode.Dir,
        Url = $"http://127.0.0.1:{port}",
        UseInlineWordlist = true,
        InlineWordlist = "secret\nmissing\ngo",
        Threads = 3,
        DirExpanded = true
    };

    await runner.RunAsync(bin!, cfg, CancellationToken.None);
    srvCts.Cancel();
    listener.Stop();

    Assert(done != null && done.Error == null && !done.WasCancelled, $"GobusterRunner DIR scan completed cleanly (error={done?.Error})");
    Assert(gotProgress, "GobusterRunner received progress events");
    Assert(results.Count == 2 && results.Any(r => r.Word == "secret" && r.StatusCode == 200 && r.Size == 10)
                              && results.Any(r => r.Word == "go" && r.StatusCode == 302 && r.Redirect == "/secret"),
        $"GobusterRunner parsed structured DIR results accurately (found={results.Count})");
}

Console.WriteLine($"\nSummary: {passed} passed, {failed} failed");
return failed == 0 ? 0 : 1;

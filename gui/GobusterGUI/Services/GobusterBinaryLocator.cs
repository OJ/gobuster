using System.Diagnostics;
using System.IO;

namespace GobusterGUI.Services;

public static class GobusterBinaryLocator
{
    public static string? FindBinary()
    {
        var baseDir = AppContext.BaseDirectory;
        var candidates = new List<string>
        {
            Path.Combine(baseDir, "gobuster.exe"),
            Path.Combine(Environment.CurrentDirectory, "gobuster.exe"),
        };

        // Walk up parent directories (e.g., gui/GobusterGUI/bin/Debug/net10.0-windows -> repo root)
        var dir = new DirectoryInfo(baseDir);
        for (int i = 0; i < 6 && dir?.Parent != null; i++)
        {
            dir = dir.Parent;
            candidates.Add(Path.Combine(dir.FullName, "gobuster.exe"));
        }

        foreach (var candidate in candidates)
        {
            if (File.Exists(candidate))
                return Path.GetFullPath(candidate);
        }

        // Check PATH
        var pathEnv = Environment.GetEnvironmentVariable("PATH") ?? "";
        foreach (var segment in pathEnv.Split(Path.PathSeparator, StringSplitOptions.RemoveEmptyEntries))
        {
            try
            {
                var p = Path.Combine(segment.Trim(), "gobuster.exe");
                if (File.Exists(p))
                    return Path.GetFullPath(p);
            }
            catch
            {
                // Ignore malformed PATH entries
            }
        }

        return null;
    }

    public static string? FindDefaultWordlist()
    {
        var dir = new DirectoryInfo(AppContext.BaseDirectory);
        for (int i = 0; i < 6 && dir != null; i++)
        {
            var wl = Path.Combine(dir.FullName, "wordlist.txt");
            if (File.Exists(wl))
                return wl;
            dir = dir.Parent;
        }

        var cwdWl = Path.Combine(Environment.CurrentDirectory, "wordlist.txt");
        return File.Exists(cwdWl) ? cwdWl : null;
    }

    public static async Task<string> GetVersionAsync(string binaryPath, CancellationToken ct = default)
    {
        if (string.IsNullOrWhiteSpace(binaryPath) || !File.Exists(binaryPath))
            return "Not found";

        try
        {
            using var proc = new Process
            {
                StartInfo = new ProcessStartInfo
                {
                    FileName = binaryPath,
                    Arguments = "--version",
                    RedirectStandardOutput = true,
                    RedirectStandardError = true,
                    UseShellExecute = false,
                    CreateNoWindow = true,
                }
            };
            proc.Start();
            var line = await proc.StandardOutput.ReadLineAsync(ct);
            await proc.WaitForExitAsync(ct);
            return string.IsNullOrWhiteSpace(line) ? "Unknown" : line.Trim();
        }
        catch
        {
            return "Error reading version";
        }
    }
}

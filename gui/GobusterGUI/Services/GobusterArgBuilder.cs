using System.IO;
using System.Text;
using GobusterGUI.Models;

namespace GobusterGUI.Services;

public static class GobusterArgBuilder
{
    public static string? Validate(ScanConfig cfg)
    {
        if (cfg.Threads <= 0)
            return "Threads must be greater than 0.";

        if (cfg.UseInlineWordlist)
        {
            if (string.IsNullOrWhiteSpace(cfg.InlineWordlist))
                return "Inline wordlist is empty. Enter at least one word or switch to a wordlist file.";
            if (cfg.WordlistOffset > 0)
                return "Wordlist offset cannot be used with an inline (STDIN) wordlist.";
        }
        else
        {
            if (string.IsNullOrWhiteSpace(cfg.WordlistPath))
                return "Please select a wordlist file or switch to Inline Wordlist mode.";
            if (cfg.WordlistPath.Trim() != "-" && !File.Exists(cfg.WordlistPath.Trim()))
                return $"Wordlist file not found: {cfg.WordlistPath}";
        }

        if (cfg.WordlistOffset < 0)
            return "Wordlist offset must be 0 or greater.";

        if (!string.IsNullOrWhiteSpace(cfg.ClientCertPem) && !string.IsNullOrWhiteSpace(cfg.ClientCertP12))
            return "Specify either a PEM client certificate or a P12 file, not both.";

        if (!string.IsNullOrWhiteSpace(cfg.NetworkInterface) && !string.IsNullOrWhiteSpace(cfg.LocalIp))
            return "Cannot set both Network Interface and Local IP.";

        switch (cfg.Mode)
        {
            case ScanMode.Dir:
                if (string.IsNullOrWhiteSpace(cfg.Url))
                    return "Target URL is required for DIR mode.";
                if (string.IsNullOrWhiteSpace(cfg.DirStatusCodes) && string.IsNullOrWhiteSpace(cfg.DirStatusCodesBlacklist))
                    return "Set either Positive Status Codes or Blacklist Status Codes in DIR mode.";
                break;

            case ScanMode.Dns:
                if (string.IsNullOrWhiteSpace(cfg.DnsDomain))
                    return "Target domain is required for DNS mode.";
                if (!string.Equals(cfg.DnsProtocol, "udp", StringComparison.OrdinalIgnoreCase) &&
                    !string.Equals(cfg.DnsProtocol, "tcp", StringComparison.OrdinalIgnoreCase))
                    return "DNS protocol must be either 'udp' or 'tcp'.";
                if (string.Equals(cfg.DnsProtocol, "tcp", StringComparison.OrdinalIgnoreCase) &&
                    string.IsNullOrWhiteSpace(cfg.DnsResolver))
                    return "TCP protocol can only be used when a custom DNS resolver is specified.";
                break;

            case ScanMode.Vhost:
                if (string.IsNullOrWhiteSpace(cfg.Url))
                    return "Target URL is required for VHOST mode.";
                if (cfg.VhostExcludeHostnameLength && string.IsNullOrWhiteSpace(cfg.VhostExcludeLength))
                    return "Exclude Hostname Length requires Exclude Length to be set.";
                break;

            case ScanMode.Fuzz:
                if (string.IsNullOrWhiteSpace(cfg.Url))
                    return "Target URL is required for FUZZ mode.";
                bool hasFuzz = cfg.Url.Contains("FUZZ", StringComparison.Ordinal) ||
                               cfg.FuzzRequestBody.Contains("FUZZ", StringComparison.Ordinal) ||
                               cfg.Headers.Contains("FUZZ", StringComparison.Ordinal) ||
                               cfg.Username.Contains("FUZZ", StringComparison.Ordinal) ||
                               cfg.Password.Contains("FUZZ", StringComparison.Ordinal);
                if (!hasFuzz)
                    return "FUZZ mode requires the keyword 'FUZZ' in the URL, Headers, Request Body, or Basic Auth credentials.";
                break;

            case ScanMode.Tftp:
                if (string.IsNullOrWhiteSpace(cfg.TftpServer))
                    return "Target TFTP server is required for TFTP mode.";
                break;
        }

        return null;
    }

    public static List<string> BuildArgs(ScanConfig cfg, bool includeJsonFlag)
    {
        var args = new List<string> { GetSubcommand(cfg.Mode) };

        // Mode-specific flags
        switch (cfg.Mode)
        {
            case ScanMode.Dir:
                AddCommonHttpArgs(args, cfg);
                AddIfNotEmpty(args, "-x", cfg.DirExtensions);
                AddIfNotEmpty(args, "-X", cfg.DirExtensionsFile);
                if (!string.IsNullOrWhiteSpace(cfg.DirStatusCodes))
                {
                    // Gobuster sets -b 404 by default, so explicitly clear -b when -s is provided
                    args.Add("-s");
                    args.Add(cfg.DirStatusCodes.Trim());
                    args.Add("-b");
                    args.Add("");
                }
                else if (!string.IsNullOrWhiteSpace(cfg.DirStatusCodesBlacklist) &&
                         cfg.DirStatusCodesBlacklist.Trim() != "404")
                {
                    args.Add("-b");
                    args.Add(cfg.DirStatusCodesBlacklist.Trim());
                }
                AddIfNotEmpty(args, "--exclude-length", cfg.DirExcludeLength);
                if (cfg.DirExpanded) args.Add("-e");
                if (cfg.DirNoStatus) args.Add("-n");
                if (cfg.DirHideLength) args.Add("--hide-length");
                if (cfg.DirAddSlash) args.Add("-f");
                if (cfg.DirDiscoverBackup) args.Add("--discover-backup");
                if (cfg.DirForce) args.Add("--force");
                break;

            case ScanMode.Dns:
                AddIfNotEmpty(args, "-do", cfg.DnsDomain);
                AddIfNotEmpty(args, "--resolver", cfg.DnsResolver);
                if (!string.IsNullOrWhiteSpace(cfg.DnsResolver) &&
                    !string.Equals(cfg.DnsProtocol, "udp", StringComparison.OrdinalIgnoreCase))
                {
                    args.Add("--protocol");
                    args.Add(cfg.DnsProtocol.Trim().ToLowerInvariant());
                }
                AddIfNotEmpty(args, "--timeout", cfg.DnsTimeout);
                if (cfg.DnsCheckCname) args.Add("-c");
                if (cfg.DnsWildcard) args.Add("--wildcard");
                if (cfg.DnsNoFqdn) args.Add("--no-fqdn");
                break;

            case ScanMode.Vhost:
                AddCommonHttpArgs(args, cfg);
                AddIfNotEmpty(args, "--domain", cfg.VhostDomain);
                if (cfg.VhostAppendDomain) args.Add("--append-domain");
                AddIfNotEmpty(args, "--exclude-status", cfg.VhostExcludeStatus);
                AddIfNotEmpty(args, "--exclude-length", cfg.VhostExcludeLength);
                if (cfg.VhostExcludeHostnameLength) args.Add("--exclude-hostname-length");
                if (cfg.VhostForce) args.Add("--force");
                break;

            case ScanMode.Fuzz:
                AddCommonHttpArgs(args, cfg);
                AddIfNotEmpty(args, "-b", cfg.FuzzExcludeStatusCodes);
                AddIfNotEmpty(args, "--exclude-length", cfg.FuzzExcludeLength);
                AddIfNotEmpty(args, "-B", cfg.FuzzRequestBody);
                break;

            case ScanMode.S3:
            case ScanMode.Gcs:
                AddBasicHttpArgs(args, cfg);
                if (!cfg.CloudShowFiles)
                {
                    args.Add("--show-files=false");
                }
                if (cfg.CloudMaxFiles != 5 && cfg.CloudMaxFiles > 0)
                {
                    args.Add("-m");
                    args.Add(cfg.CloudMaxFiles.ToString());
                }
                break;

            case ScanMode.Tftp:
                AddIfNotEmpty(args, "-s", cfg.TftpServer);
                AddIfNotEmpty(args, "--timeout", cfg.TftpTimeout);
                break;
        }

        // Global flags
        args.Add("-w");
        args.Add(cfg.UseInlineWordlist ? "-" : cfg.WordlistPath.Trim());

        if (cfg.Threads != 10)
        {
            args.Add("-t");
            args.Add(cfg.Threads.ToString());
        }

        AddIfNotEmpty(args, "-d", cfg.Delay);
        if (!cfg.UseInlineWordlist && cfg.WordlistOffset > 0)
        {
            args.Add("--wordlist-offset");
            args.Add(cfg.WordlistOffset.ToString());
        }
        AddIfNotEmpty(args, "-o", cfg.OutputFilename);
        AddIfNotEmpty(args, "-p", cfg.PatternFile);
        AddIfNotEmpty(args, "-pd", cfg.DiscoverPatternFile);

        if (cfg.Quiet && !includeJsonFlag) args.Add("-q");
        if (cfg.NoProgress && !includeJsonFlag) args.Add("--no-progress");
        if (cfg.NoError) args.Add("--no-error");
        if (cfg.Debug) args.Add("--debug");

        if (includeJsonFlag)
        {
            args.Add("--json");
        }

        return args;
    }

    public static string BuildDisplayCommand(ScanConfig cfg)
    {
        var args = BuildArgs(cfg, includeJsonFlag: false);
        var sb = new StringBuilder("gobuster");
        foreach (var a in args)
        {
            sb.Append(' ');
            if (a.Length == 0 || a.Any(c => char.IsWhiteSpace(c) || c == '"' || c == '&' || c == '|'))
            {
                sb.Append('"').Append(a.Replace("\"", "\\\"")).Append('"');
            }
            else
            {
                sb.Append(a);
            }
        }
        return sb.ToString();
    }

    private static void AddCommonHttpArgs(List<string> args, ScanConfig cfg)
    {
        AddIfNotEmpty(args, "-u", cfg.Url);
        if (!string.IsNullOrWhiteSpace(cfg.Method) &&
            !string.Equals(cfg.Method.Trim(), "GET", StringComparison.OrdinalIgnoreCase))
        {
            args.Add("-m");
            args.Add(cfg.Method.Trim().ToUpperInvariant());
        }
        AddIfNotEmpty(args, "-c", cfg.Cookies);
        AddIfNotEmpty(args, "-U", cfg.Username);
        AddIfNotEmpty(args, "-P", cfg.Password);
        if (cfg.FollowRedirect) args.Add("-r");
        if (cfg.NoCanonicalizeHeaders) args.Add("--no-canonicalize-headers");

        if (!string.IsNullOrWhiteSpace(cfg.Headers))
        {
            var lines = cfg.Headers.Split(['\r', '\n'], StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries);
            foreach (var line in lines)
            {
                if (line.Contains(':'))
                {
                    args.Add("-H");
                    args.Add(line);
                }
            }
        }

        AddBasicHttpArgs(args, cfg);
    }

    private static void AddBasicHttpArgs(List<string> args, ScanConfig cfg)
    {
        if (cfg.RandomAgent)
        {
            args.Add("--random-agent");
        }
        else
        {
            AddIfNotEmpty(args, "-a", cfg.UserAgent);
        }

        AddIfNotEmpty(args, "--proxy", cfg.Proxy);
        if (!string.IsNullOrWhiteSpace(cfg.HttpTimeout) && cfg.HttpTimeout.Trim() != "10s")
        {
            args.Add("--timeout");
            args.Add(cfg.HttpTimeout.Trim());
        }
        if (cfg.NoTlsValidation) args.Add("-k");
        if (cfg.RetryOnTimeout)
        {
            args.Add("--retry");
            if (cfg.RetryAttempts != 3 && cfg.RetryAttempts > 0)
            {
                args.Add("--retry-attempts");
                args.Add(cfg.RetryAttempts.ToString());
            }
        }
        AddIfNotEmpty(args, "--client-cert-pem", cfg.ClientCertPem);
        AddIfNotEmpty(args, "--client-cert-pem-key", cfg.ClientCertPemKey);
        AddIfNotEmpty(args, "--client-cert-p12", cfg.ClientCertP12);
        AddIfNotEmpty(args, "--client-cert-p12-password", cfg.ClientCertP12Password);
        if (cfg.TlsRenegotiation) args.Add("--tls-renegotiation");
        AddIfNotEmpty(args, "--interface", cfg.NetworkInterface);
        AddIfNotEmpty(args, "--local-ip", cfg.LocalIp);
    }

    private static void AddIfNotEmpty(List<string> args, string flag, string? value)
    {
        if (!string.IsNullOrWhiteSpace(value))
        {
            args.Add(flag);
            args.Add(value.Trim());
        }
    }

    public static string GetSubcommand(ScanMode mode) => mode switch
    {
        ScanMode.Dir => "dir",
        ScanMode.Dns => "dns",
        ScanMode.Vhost => "vhost",
        ScanMode.Fuzz => "fuzz",
        ScanMode.S3 => "s3",
        ScanMode.Gcs => "gcs",
        ScanMode.Tftp => "tftp",
        _ => "dir"
    };

    public static string GetTargetSummary(ScanConfig cfg) => cfg.Mode switch
    {
        ScanMode.Dir or ScanMode.Vhost or ScanMode.Fuzz => cfg.Url,
        ScanMode.Dns => cfg.DnsDomain,
        ScanMode.Tftp => cfg.TftpServer,
        ScanMode.S3 => "AWS S3 Buckets",
        ScanMode.Gcs => "Google Cloud Storage",
        _ => ""
    };
}

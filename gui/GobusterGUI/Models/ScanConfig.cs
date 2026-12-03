using System.Text.Json.Serialization;

namespace GobusterGUI.Models;

public sealed class ScanConfig
{
    [JsonConverter(typeof(JsonStringEnumConverter))]
    public ScanMode Mode { get; set; } = ScanMode.Dir;

    // Global options
    public bool UseInlineWordlist { get; set; }
    public string WordlistPath { get; set; } = "";
    public string InlineWordlist { get; set; } = "admin\nlogin\napi\nrobots.txt\nindex.html\nconfig\nbackup";
    public int Threads { get; set; } = 10;
    public string Delay { get; set; } = "";
    public int WordlistOffset { get; set; }
    public string OutputFilename { get; set; } = "";
    public string PatternFile { get; set; } = "";
    public string DiscoverPatternFile { get; set; } = "";
    public bool Quiet { get; set; }
    public bool NoProgress { get; set; }
    public bool NoError { get; set; }
    public bool Debug { get; set; }

    // Common HTTP options (dir, vhost, fuzz)
    public string Url { get; set; } = "http://127.0.0.1:8080";
    public string Method { get; set; } = "GET";
    public string Cookies { get; set; } = "";
    public string Username { get; set; } = "";
    public string Password { get; set; } = "";
    public string Headers { get; set; } = ""; // One "Key: Value" per line
    public bool FollowRedirect { get; set; }
    public bool NoCanonicalizeHeaders { get; set; }

    // Basic HTTP options (dir, vhost, fuzz, s3, gcs)
    public string UserAgent { get; set; } = "";
    public bool RandomAgent { get; set; }
    public string Proxy { get; set; } = "";
    public string HttpTimeout { get; set; } = "10s";
    public bool NoTlsValidation { get; set; }
    public bool RetryOnTimeout { get; set; }
    public int RetryAttempts { get; set; } = 3;
    public string ClientCertPem { get; set; } = "";
    public string ClientCertPemKey { get; set; } = "";
    public string ClientCertP12 { get; set; } = "";
    public string ClientCertP12Password { get; set; } = "";
    public bool TlsRenegotiation { get; set; }
    public string NetworkInterface { get; set; } = "";
    public string LocalIp { get; set; } = "";

    // DIR mode options
    public string DirStatusCodes { get; set; } = "";
    public string DirStatusCodesBlacklist { get; set; } = "404";
    public string DirExtensions { get; set; } = "";
    public string DirExtensionsFile { get; set; } = "";
    public string DirExcludeLength { get; set; } = "";
    public bool DirExpanded { get; set; } = true;
    public bool DirNoStatus { get; set; }
    public bool DirHideLength { get; set; }
    public bool DirAddSlash { get; set; }
    public bool DirDiscoverBackup { get; set; }
    public bool DirForce { get; set; }

    // DNS mode options
    public string DnsDomain { get; set; } = "example.com";
    public string DnsResolver { get; set; } = "";
    public string DnsProtocol { get; set; } = "udp";
    public string DnsTimeout { get; set; } = "1s";
    public bool DnsCheckCname { get; set; }
    public bool DnsWildcard { get; set; }
    public bool DnsNoFqdn { get; set; }

    // VHOST mode options
    public string VhostDomain { get; set; } = "";
    public bool VhostAppendDomain { get; set; } = true;
    public string VhostExcludeStatus { get; set; } = "";
    public string VhostExcludeLength { get; set; } = "";
    public bool VhostExcludeHostnameLength { get; set; }
    public bool VhostForce { get; set; }

    // FUZZ mode options
    public string FuzzExcludeStatusCodes { get; set; } = "404";
    public string FuzzExcludeLength { get; set; } = "";
    public string FuzzRequestBody { get; set; } = "";

    // S3 & GCS mode options
    public bool CloudShowFiles { get; set; } = true;
    public int CloudMaxFiles { get; set; } = 5;

    // TFTP mode options
    public string TftpServer { get; set; } = "127.0.0.1:69";
    public string TftpTimeout { get; set; } = "1s";

    public ScanConfig Clone()
    {
        var json = System.Text.Json.JsonSerializer.Serialize(this);
        return System.Text.Json.JsonSerializer.Deserialize<ScanConfig>(json) ?? new ScanConfig();
    }
}

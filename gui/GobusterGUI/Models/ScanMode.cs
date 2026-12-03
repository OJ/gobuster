namespace GobusterGUI.Models;

public enum ScanMode
{
    Dir,
    Dns,
    Vhost,
    Fuzz,
    S3,
    Gcs,
    Tftp
}

public sealed record ScanModeInfo(
    ScanMode Mode,
    string Command,
    string DisplayName,
    string ShortTitle,
    string Subtitle,
    string Glyph,
    bool UsesCommonHttp,
    bool UsesBasicHttp)
{
    public static IReadOnlyList<ScanModeInfo> All { get; } =
    [
        new(ScanMode.Dir,   "dir",   "Directory / File",  "DIR",   "Enumerate hidden web directories & files",       "\uE8B7", true,  true),
        new(ScanMode.Dns,   "dns",   "DNS Subdomains",    "DNS",   "Discover subdomains via DNS resolution",         "\uE774", false, false),
        new(ScanMode.Vhost, "vhost", "Virtual Hosts",     "VHOST", "Identify virtual hosts on target web servers",   "\uE968", true,  true),
        new(ScanMode.Fuzz,  "fuzz",  "Custom Fuzzer",     "FUZZ",  "Replace FUZZ in URL, headers, body, or auth",    "\uE943", true,  true),
        new(ScanMode.S3,    "s3",    "AWS S3 Buckets",    "S3",    "Discover public Amazon S3 storage buckets",      "\uE753", false, true),
        new(ScanMode.Gcs,   "gcs",   "GCS Buckets",       "GCS",   "Discover public Google Cloud Storage buckets",   "\uE753", false, true),
        new(ScanMode.Tftp,  "tftp",  "TFTP Files",        "TFTP",  "Enumerate files hosted on a TFTP server",        "\uE896", false, false),
    ];
}

namespace GobusterGUI.Models;

public sealed class ScanResultItem
{
    public int Index { get; set; }
    public ScanMode Mode { get; set; }
    public string Target { get; set; } = "";
    public int? StatusCode { get; set; }
    public string StatusDisplay => StatusCode is > 0 ? StatusCode.Value.ToString() : "—";
    public string StatusCategory => StatusCode switch
    {
        >= 200 and < 300 => "2xx",
        >= 300 and < 400 => "3xx",
        >= 400 and < 500 => "4xx",
        >= 500 and < 600 => "5xx",
        _ => "Other"
    };
    public long? Size { get; set; }
    public string SizeDisplay => Size is >= 0 ? FormatBytes(Size.Value) : "—";
    public string Redirect { get; set; } = "";
    public string Word { get; set; } = "";
    public string Details { get; set; } = "";
    public string OpenableUrl { get; set; } = "";
    public string Raw { get; set; } = "";
    public DateTime Timestamp { get; set; } = DateTime.Now;
    public string TimeDisplay => Timestamp.ToString("HH:mm:ss");

    private static string FormatBytes(long bytes)
    {
        if (bytes < 1024) return $"{bytes} B";
        if (bytes < 1024 * 1024) return $"{bytes / 1024.0:0.#} KB";
        return $"{bytes / (1024.0 * 1024.0):0.##} MB";
    }
}

namespace GobusterGUI.Models;

public sealed class ScanHistoryItem
{
    public DateTime StartedAt { get; set; } = DateTime.Now;
    public string TimeDisplay => StartedAt.ToString("yyyy-MM-dd HH:mm:ss");
    public ScanMode Mode { get; set; }
    public string ModeLabel => Mode.ToString().ToUpperInvariant();
    public string Target { get; set; } = "";
    public int FoundCount { get; set; }
    public int RequestsIssued { get; set; }
    public int RequestsExpected { get; set; }
    public string DurationDisplay { get; set; } = "0.0s";
    public string Status { get; set; } = "Completed";
    public ScanConfig ConfigSnapshot { get; set; } = new();
    public List<ScanResultItem> ResultsSnapshot { get; set; } = [];
}

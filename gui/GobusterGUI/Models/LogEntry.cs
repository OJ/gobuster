namespace GobusterGUI.Models;

public sealed class LogEntry
{
    public DateTime Timestamp { get; set; } = DateTime.Now;
    public string TimeDisplay => Timestamp.ToString("HH:mm:ss.fff");
    public string Level { get; set; } = "INFO";
    public string Message { get; set; } = "";
}

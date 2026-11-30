using System.IO;
using System.Text;
using System.Text.Json;
using GobusterGUI.Models;

namespace GobusterGUI.Services;

public static class ExportService
{
    private static readonly JsonSerializerOptions JsonOpts = new() { WriteIndented = true };

    public static void ExportCsv(string filePath, IEnumerable<ScanResultItem> items)
    {
        var sb = new StringBuilder();
        sb.AppendLine("Index,Mode,Target,Status,SizeBytes,Word,Redirect,Details,Timestamp");
        foreach (var item in items)
        {
            sb.Append(item.Index).Append(',')
              .Append(Csv(item.Mode.ToString())).Append(',')
              .Append(Csv(item.Target)).Append(',')
              .Append(item.StatusCode?.ToString() ?? "").Append(',')
              .Append(item.Size?.ToString() ?? "").Append(',')
              .Append(Csv(item.Word)).Append(',')
              .Append(Csv(item.Redirect)).Append(',')
              .Append(Csv(item.Details)).Append(',')
              .AppendLine(Csv(item.Timestamp.ToString("O")));
        }
        File.WriteAllText(filePath, sb.ToString(), Encoding.UTF8);
    }

    public static void ExportJson(string filePath, IEnumerable<ScanResultItem> items)
    {
        var json = JsonSerializer.Serialize(items.ToList(), JsonOpts);
        File.WriteAllText(filePath, json, Encoding.UTF8);
    }

    public static void ExportText(string filePath, IEnumerable<ScanResultItem> items)
    {
        var lines = items.Select(i => string.IsNullOrWhiteSpace(i.Raw) ? $"{i.Target} (Status: {i.StatusDisplay}) [Size: {i.SizeDisplay}] {i.Details}" : i.Raw);
        File.WriteAllLines(filePath, lines, Encoding.UTF8);
    }

    public static void SaveProfile(string filePath, ScanConfig config)
    {
        var json = JsonSerializer.Serialize(config, JsonOpts);
        File.WriteAllText(filePath, json, Encoding.UTF8);
    }

    public static ScanConfig? LoadProfile(string filePath)
    {
        var json = File.ReadAllText(filePath, Encoding.UTF8);
        return JsonSerializer.Deserialize<ScanConfig>(json);
    }

    private static string Csv(string? value)
    {
        if (string.IsNullOrEmpty(value)) return "";
        if (value.Contains(',') || value.Contains('"') || value.Contains('\n') || value.Contains('\r'))
            return $"\"{value.Replace("\"", "\"\"")}\"";
        return value;
    }
}

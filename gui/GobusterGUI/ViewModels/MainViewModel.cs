using System.Collections.ObjectModel;
using System.ComponentModel;
using System.Diagnostics;
using System.IO;
using System.Windows;
using System.Windows.Data;
using System.Windows.Input;
using System.Windows.Threading;
using GobusterGUI.Models;
using GobusterGUI.Services;
using Microsoft.Win32;

namespace GobusterGUI.ViewModels;

public sealed class MainViewModel : ObservableObject
{
    private readonly Dispatcher _dispatcher;
    private readonly DispatcherTimer _elapsedTimer;
    private readonly Stopwatch _scanStopwatch = new();
    private CancellationTokenSource? _scanCts;
    private DateTime _scanStartedAt;

    public IReadOnlyList<ScanModeInfo> Modes { get; } = ScanModeInfo.All;
    public IReadOnlyList<string> HttpMethods { get; } = ["GET", "POST", "HEAD", "PUT", "DELETE", "PATCH", "OPTIONS"];
    public IReadOnlyList<string> DnsProtocols { get; } = ["udp", "tcp"];

    public ObservableCollection<ScanResultItem> Results { get; } = [];
    public ICollectionView FilteredResults { get; }
    public ObservableCollection<LogEntry> Logs { get; } = [];
    public ObservableCollection<ScanHistoryItem> History { get; } = [];

    private ScanConfig _config = new();
    public ScanConfig Config
    {
        get => _config;
        set
        {
            if (SetProperty(ref _config, value))
            {
                OnPropertyChanged(nameof(SelectedMode));
                OnPropertyChanged(nameof(SelectedModeInfo));
                OnPropertyChanged(nameof(IsHttpCommonMode));
                OnPropertyChanged(nameof(IsHttpBasicMode));
                OnPropertyChanged(nameof(UseInlineWordlist));
                OnPropertyChanged(nameof(RandomAgent));
                RefreshCommandPreview();
            }
        }
    }

    public bool UseInlineWordlist
    {
        get => _config.UseInlineWordlist;
        set
        {
            if (_config.UseInlineWordlist != value)
            {
                _config.UseInlineWordlist = value;
                OnPropertyChanged();
                RefreshCommandPreview();
            }
        }
    }

    public bool RandomAgent
    {
        get => _config.RandomAgent;
        set
        {
            if (_config.RandomAgent != value)
            {
                _config.RandomAgent = value;
                OnPropertyChanged();
                RefreshCommandPreview();
            }
        }
    }

    public ScanMode SelectedMode
    {
        get => _config.Mode;
        set
        {
            if (_config.Mode != value)
            {
                _config.Mode = value;
                OnPropertyChanged();
                OnPropertyChanged(nameof(SelectedModeInfo));
                OnPropertyChanged(nameof(IsHttpCommonMode));
                OnPropertyChanged(nameof(IsHttpBasicMode));
                OnPropertyChanged(nameof(PrimaryColumnHeader));
                OnPropertyChanged(nameof(DetailsColumnHeader));
                if (value == ScanMode.Fuzz && !_config.Url.Contains("FUZZ", StringComparison.Ordinal))
                {
                    _config.Url = _config.Url.TrimEnd('/') + "/FUZZ";
                    OnPropertyChanged(nameof(Config));
                }
                RefreshCommandPreview();
            }
        }
    }

    public ScanModeInfo SelectedModeInfo => Modes.First(m => m.Mode == SelectedMode);
    public bool IsHttpCommonMode => SelectedModeInfo.UsesCommonHttp;
    public bool IsHttpBasicMode => SelectedModeInfo.UsesBasicHttp;

    public string PrimaryColumnHeader => SelectedMode switch
    {
        ScanMode.Dir => "URL / Path",
        ScanMode.Dns => "Subdomain",
        ScanMode.Vhost => "Virtual Host",
        ScanMode.Fuzz => "Fuzzed URL",
        ScanMode.S3 or ScanMode.Gcs => "Bucket URL",
        ScanMode.Tftp => "Filename",
        _ => "Target"
    };

    public string DetailsColumnHeader => SelectedMode switch
    {
        ScanMode.Dns => "Resolved IPs",
        ScanMode.S3 or ScanMode.Gcs => "Bucket Status / Files",
        ScanMode.Fuzz => "Matched Word / Redirect",
        _ => "Redirect / Info"
    };

    // Binary & Theme State
    private string _binaryPath = "";
    public string BinaryPath
    {
        get => _binaryPath;
        set
        {
            if (SetProperty(ref _binaryPath, value))
            {
                OnPropertyChanged(nameof(HasValidBinary));
                _ = RefreshBinaryVersionAsync();
            }
        }
    }

    public bool HasValidBinary => !string.IsNullOrWhiteSpace(BinaryPath) && File.Exists(BinaryPath);

    private string _binaryVersion = "Checking...";
    public string BinaryVersion
    {
        get => _binaryVersion;
        private set => SetProperty(ref _binaryVersion, value);
    }

    private bool _isDarkTheme = true;
    public bool IsDarkTheme
    {
        get => _isDarkTheme;
        set
        {
            if (SetProperty(ref _isDarkTheme, value))
            {
                ThemeChanged?.Invoke(value);
                OnPropertyChanged(nameof(ThemeToggleLabel));
            }
        }
    }

    public string ThemeToggleLabel => IsDarkTheme ? "Light Mode" : "Dark Mode";
    public event Action<bool>? ThemeChanged;

    // Live Scan Telemetry
    private bool _isRunning;
    public bool IsRunning
    {
        get => _isRunning;
        private set
        {
            if (SetProperty(ref _isRunning, value))
            {
                OnPropertyChanged(nameof(IsIdle));
                RelayCommand.RaiseCanExecuteChanged();
            }
        }
    }
    public bool IsIdle => !IsRunning;

    private string _statusText = "Ready";
    public string StatusText
    {
        get => _statusText;
        private set => SetProperty(ref _statusText, value);
    }

    private string _errorBanner = "";
    public string ErrorBanner
    {
        get => _errorBanner;
        private set
        {
            if (SetProperty(ref _errorBanner, value))
                OnPropertyChanged(nameof(HasErrorBanner));
        }
    }
    public bool HasErrorBanner => !string.IsNullOrWhiteSpace(ErrorBanner);

    private int _requestsIssued;
    public int RequestsIssued
    {
        get => _requestsIssued;
        private set
        {
            if (SetProperty(ref _requestsIssued, value))
                OnPropertyChanged(nameof(RequestsDisplay));
        }
    }

    private int _requestsExpected;
    public int RequestsExpected
    {
        get => _requestsExpected;
        private set
        {
            if (SetProperty(ref _requestsExpected, value))
                OnPropertyChanged(nameof(RequestsDisplay));
        }
    }

    public string RequestsDisplay => RequestsExpected > 0 ? $"{RequestsIssued:N0} / {RequestsExpected:N0}" : $"{RequestsIssued:N0}";

    private double _progressPercent;
    public double ProgressPercent
    {
        get => _progressPercent;
        private set
        {
            if (SetProperty(ref _progressPercent, value))
                OnPropertyChanged(nameof(ProgressDisplay));
        }
    }
    public string ProgressDisplay => $"{ProgressPercent:0.0}%";

    private int _foundCount;
    public int FoundCount
    {
        get => _foundCount;
        private set => SetProperty(ref _foundCount, value);
    }

    private int _errorCount;
    public int ErrorCount
    {
        get => _errorCount;
        private set => SetProperty(ref _errorCount, value);
    }

    private string _speedDisplay = "0 req/s";
    public string SpeedDisplay
    {
        get => _speedDisplay;
        private set => SetProperty(ref _speedDisplay, value);
    }

    private string _elapsedDisplay = "00:00";
    public string ElapsedDisplay
    {
        get => _elapsedDisplay;
        private set => SetProperty(ref _elapsedDisplay, value);
    }

    private string _commandPreview = "";
    public string CommandPreview
    {
        get => _commandPreview;
        private set => SetProperty(ref _commandPreview, value);
    }

    private string _searchFilter = "";
    public string SearchFilter
    {
        get => _searchFilter;
        set
        {
            if (SetProperty(ref _searchFilter, value))
                FilteredResults.Refresh();
        }
    }

    private string _statusFilter = "All";
    public string StatusFilter
    {
        get => _statusFilter;
        set
        {
            if (SetProperty(ref _statusFilter, value))
                FilteredResults.Refresh();
        }
    }

    private int _selectedOutputTab;
    public int SelectedOutputTab
    {
        get => _selectedOutputTab;
        set => SetProperty(ref _selectedOutputTab, value);
    }

    private ScanResultItem? _selectedResult;
    public ScanResultItem? SelectedResult
    {
        get => _selectedResult;
        set => SetProperty(ref _selectedResult, value);
    }

    private ScanHistoryItem? _selectedHistoryItem;
    public ScanHistoryItem? SelectedHistoryItem
    {
        get => _selectedHistoryItem;
        set => SetProperty(ref _selectedHistoryItem, value);
    }

    // Commands
    public ICommand SelectModeCommand { get; }
    public ICommand StartScanCommand { get; }
    public ICommand StopScanCommand { get; }
    public ICommand ClearResultsCommand { get; }
    public ICommand ClearLogsCommand { get; }
    public ICommand CopyCommandPreviewCommand { get; }
    public ICommand ToggleThemeCommand { get; }
    public ICommand BrowseBinaryCommand { get; }
    public ICommand BrowseWordlistCommand { get; }
    public ICommand BrowseOutputFileCommand { get; }
    public ICommand BrowsePatternFileCommand { get; }
    public ICommand BrowseDiscoverPatternFileCommand { get; }
    public ICommand BrowseExtensionsFileCommand { get; }
    public ICommand BrowseCertPemCommand { get; }
    public ICommand BrowseCertPemKeyCommand { get; }
    public ICommand BrowseCertP12Command { get; }
    public ICommand ExportCsvCommand { get; }
    public ICommand ExportJsonCommand { get; }
    public ICommand ExportTextCommand { get; }
    public ICommand SaveProfileCommand { get; }
    public ICommand LoadProfileCommand { get; }
    public ICommand SetStatusFilterCommand { get; }
    public ICommand OpenSelectedUrlCommand { get; }
    public ICommand CopySelectedTargetCommand { get; }
    public ICommand CopySelectedRawCommand { get; }
    public ICommand LoadHistoryConfigCommand { get; }
    public ICommand ViewHistoryResultsCommand { get; }
    public ICommand DismissErrorCommand { get; }

    public MainViewModel()
    {
        _dispatcher = Application.Current?.Dispatcher ?? Dispatcher.CurrentDispatcher;

        FilteredResults = CollectionViewSource.GetDefaultView(Results);
        FilteredResults.Filter = FilterResultPredicate;

        _elapsedTimer = new DispatcherTimer { Interval = TimeSpan.FromMilliseconds(250) };
        _elapsedTimer.Tick += (_, _) => UpdateTimingMetrics();

        // Auto-detect gobuster.exe and default wordlist
        _binaryPath = GobusterBinaryLocator.FindBinary() ?? "";
        var defaultWl = GobusterBinaryLocator.FindDefaultWordlist();
        if (!string.IsNullOrEmpty(defaultWl))
        {
            _config.WordlistPath = defaultWl;
        }
        else
        {
            _config.UseInlineWordlist = true;
        }

        SelectModeCommand = new RelayCommand(p => { if (p is ScanMode m) SelectedMode = m; });
        StartScanCommand = new RelayCommand(() => _ = StartScanAsync(), () => !IsRunning);
        StopScanCommand = new RelayCommand(StopScan, () => IsRunning);
        ClearResultsCommand = new RelayCommand(ClearResults);
        ClearLogsCommand = new RelayCommand(() => Logs.Clear());
        CopyCommandPreviewCommand = new RelayCommand(CopyCommandPreview);
        ToggleThemeCommand = new RelayCommand(() => IsDarkTheme = !IsDarkTheme);
        BrowseBinaryCommand = new RelayCommand(BrowseBinary);
        BrowseWordlistCommand = new RelayCommand(() => BrowseFile("Select Wordlist File", "Text & Wordlists (*.txt;*.lst;*.dic)|*.txt;*.lst;*.dic|All Files (*.*)|*.*", p => { Config.WordlistPath = p; UseInlineWordlist = false; NotifyConfigChanged(); }));
        BrowseOutputFileCommand = new RelayCommand(() => SaveFile("Select Output File", "Text Files (*.txt)|*.txt|All Files (*.*)|*.*", "gobuster-results.txt", p => { Config.OutputFilename = p; NotifyConfigChanged(); }));
        BrowsePatternFileCommand = new RelayCommand(() => BrowseFile("Select Pattern File", "Text Files (*.txt)|*.txt|All Files (*.*)|*.*", p => { Config.PatternFile = p; NotifyConfigChanged(); }));
        BrowseDiscoverPatternFileCommand = new RelayCommand(() => BrowseFile("Select Discover Pattern File", "Text Files (*.txt)|*.txt|All Files (*.*)|*.*", p => { Config.DiscoverPatternFile = p; NotifyConfigChanged(); }));
        BrowseExtensionsFileCommand = new RelayCommand(() => BrowseFile("Select Extensions File", "Text Files (*.txt)|*.txt|All Files (*.*)|*.*", p => { Config.DirExtensionsFile = p; NotifyConfigChanged(); }));
        BrowseCertPemCommand = new RelayCommand(() => BrowseFile("Select Client Certificate (PEM)", "PEM Files (*.pem;*.crt)|*.pem;*.crt|All Files (*.*)|*.*", p => { Config.ClientCertPem = p; NotifyConfigChanged(); }));
        BrowseCertPemKeyCommand = new RelayCommand(() => BrowseFile("Select Client Private Key (PEM)", "Key Files (*.key;*.pem)|*.key;*.pem|All Files (*.*)|*.*", p => { Config.ClientCertPemKey = p; NotifyConfigChanged(); }));
        BrowseCertP12Command = new RelayCommand(() => BrowseFile("Select Client Certificate (PKCS#12)", "P12/PFX Files (*.p12;*.pfx)|*.p12;*.pfx|All Files (*.*)|*.*", p => { Config.ClientCertP12 = p; NotifyConfigChanged(); }));
        ExportCsvCommand = new RelayCommand(ExportCsv, () => Results.Count > 0);
        ExportJsonCommand = new RelayCommand(ExportJson, () => Results.Count > 0);
        ExportTextCommand = new RelayCommand(ExportText, () => Results.Count > 0);
        SaveProfileCommand = new RelayCommand(SaveProfile);
        LoadProfileCommand = new RelayCommand(LoadProfile);
        SetStatusFilterCommand = new RelayCommand(p => { if (p is string s) StatusFilter = s; });
        OpenSelectedUrlCommand = new RelayCommand(OpenSelectedUrl, () => !string.IsNullOrWhiteSpace(SelectedResult?.OpenableUrl));
        CopySelectedTargetCommand = new RelayCommand(() => CopyToClipboard(SelectedResult?.Target), () => SelectedResult != null);
        CopySelectedRawCommand = new RelayCommand(() => CopyToClipboard(SelectedResult?.Raw), () => SelectedResult != null);
        LoadHistoryConfigCommand = new RelayCommand(p => { if (p is ScanHistoryItem h) LoadHistoryConfig(h); });
        ViewHistoryResultsCommand = new RelayCommand(p => { if (p is ScanHistoryItem h) ViewHistoryResults(h); });
        DismissErrorCommand = new RelayCommand(() => ErrorBanner = "");

        RefreshCommandPreview();
        _ = RefreshBinaryVersionAsync();
    }

    public void NotifyConfigChanged()
    {
        OnPropertyChanged(nameof(Config));
        RefreshCommandPreview();
    }

    public void RefreshCommandPreview()
    {
        CommandPreview = GobusterArgBuilder.BuildDisplayCommand(Config);
    }

    private async Task RefreshBinaryVersionAsync()
    {
        if (!HasValidBinary)
        {
            BinaryVersion = "gobuster.exe not found";
            return;
        }
        BinaryVersion = await GobusterBinaryLocator.GetVersionAsync(BinaryPath);
    }

    private bool FilterResultPredicate(object obj)
    {
        if (obj is not ScanResultItem item) return false;

        if (StatusFilter != "All" && item.StatusCategory != StatusFilter)
            return false;

        if (!string.IsNullOrWhiteSpace(SearchFilter))
        {
            var q = SearchFilter.Trim();
            return item.Target.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                   item.Details.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                   item.Word.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                   item.StatusDisplay.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                   item.Redirect.Contains(q, StringComparison.OrdinalIgnoreCase);
        }

        return true;
    }

    private async Task StartScanAsync()
    {
        ErrorBanner = "";

        if (!HasValidBinary)
        {
            ErrorBanner = "gobuster.exe was not found. Click 'Binary' in the top bar to select gobuster.exe.";
            return;
        }

        var validationError = GobusterArgBuilder.Validate(Config);
        if (validationError != null)
        {
            ErrorBanner = validationError;
            return;
        }

        RefreshCommandPreview();
        ClearResults();
        Logs.Clear();
        SelectedOutputTab = 0;

        IsRunning = true;
        StatusText = $"Scanning ({SelectedModeInfo.ShortTitle})...";
        _scanStartedAt = DateTime.Now;
        _scanStopwatch.Restart();
        _elapsedTimer.Start();

        _scanCts?.Dispose();
        _scanCts = new CancellationTokenSource();
        var configSnapshot = Config.Clone();
        var runner = new GobusterRunner();

        runner.ConfigReceived += cfgText => _dispatcher.BeginInvoke(() =>
        {
            foreach (var line in cfgText.Split(['\r', '\n'], StringSplitOptions.RemoveEmptyEntries))
                Logs.Add(new LogEntry { Level = "INFO", Message = line });
        });

        runner.ResultReceived += item => _dispatcher.BeginInvoke(() =>
        {
            Results.Add(item);
            FoundCount = Results.Count;
            RelayCommand.RaiseCanExecuteChanged();
        });

        runner.ProgressReceived += prog => _dispatcher.BeginInvoke(() =>
        {
            RequestsIssued = prog.Issued;
            RequestsExpected = prog.Expected;
            ProgressPercent = Math.Clamp(prog.Percent, 0, 100);
            UpdateTimingMetrics();
        });

        runner.LogReceived += entry => _dispatcher.BeginInvoke(() =>
        {
            Logs.Add(entry);
            if (entry.Level == "ERROR")
                ErrorCount++;
        });

        ScanDoneUpdate? finalDone = null;
        runner.Completed += done => finalDone = done;

        await runner.RunAsync(BinaryPath, configSnapshot, _scanCts.Token);

        _elapsedTimer.Stop();
        _scanStopwatch.Stop();

        await _dispatcher.InvokeAsync(() =>
        {
            IsRunning = false;
            if (finalDone != null)
            {
                if (finalDone.Expected > 0)
                {
                    RequestsIssued = finalDone.Issued;
                    RequestsExpected = finalDone.Expected;
                    ProgressPercent = Math.Clamp(finalDone.Percent, 0, 100);
                }
                UpdateTimingMetrics();

                if (finalDone.WasCancelled)
                {
                    StatusText = "Cancelled";
                    Logs.Add(new LogEntry { Level = "WARN", Message = "Scan cancelled by user." });
                }
                else if (!string.IsNullOrWhiteSpace(finalDone.Error))
                {
                    StatusText = "Completed with error";
                    ErrorBanner = finalDone.Error;
                    Logs.Add(new LogEntry { Level = "ERROR", Message = finalDone.Error });
                }
                else
                {
                    ProgressPercent = 100;
                    StatusText = $"Finished ({FoundCount} found in {_scanStopwatch.Elapsed.TotalSeconds:0.0}s)";
                    Logs.Add(new LogEntry { Level = "INFO", Message = $"Scan finished. Found {FoundCount} items in {_scanStopwatch.Elapsed.TotalSeconds:0.00}s." });
                }

                History.Insert(0, new ScanHistoryItem
                {
                    StartedAt = _scanStartedAt,
                    Mode = configSnapshot.Mode,
                    Target = GobusterArgBuilder.GetTargetSummary(configSnapshot),
                    FoundCount = Results.Count,
                    RequestsIssued = RequestsIssued,
                    RequestsExpected = RequestsExpected,
                    DurationDisplay = $"{_scanStopwatch.Elapsed.TotalSeconds:0.0}s",
                    Status = finalDone.WasCancelled ? "Cancelled" : (string.IsNullOrWhiteSpace(finalDone.Error) ? "Completed" : "Error"),
                    ConfigSnapshot = configSnapshot,
                    ResultsSnapshot = [.. Results]
                });
            }
            else
            {
                StatusText = "Stopped";
            }
        });
    }

    private void StopScan()
    {
        if (!IsRunning) return;
        StatusText = "Stopping...";
        _scanCts?.Cancel();
    }

    private void UpdateTimingMetrics()
    {
        var elapsed = _scanStopwatch.Elapsed;
        ElapsedDisplay = elapsed.TotalHours >= 1
            ? elapsed.ToString(@"hh\:mm\:ss")
            : elapsed.ToString(@"mm\:ss");

        var secs = Math.Max(elapsed.TotalSeconds, 0.05);
        var rate = RequestsIssued / secs;
        SpeedDisplay = rate >= 1000 ? $"{rate / 1000.0:0.0}k req/s" : $"{rate:0.0} req/s";
    }

    private void ClearResults()
    {
        Results.Clear();
        FoundCount = 0;
        ErrorCount = 0;
        RequestsIssued = 0;
        RequestsExpected = 0;
        ProgressPercent = 0;
        SpeedDisplay = "0 req/s";
        ElapsedDisplay = "00:00";
        RelayCommand.RaiseCanExecuteChanged();
    }

    private void CopyCommandPreview()
    {
        RefreshCommandPreview();
        CopyToClipboard(CommandPreview);
        StatusText = "CLI command copied to clipboard";
    }

    private static void CopyToClipboard(string? text)
    {
        if (!string.IsNullOrEmpty(text))
        {
            try { Clipboard.SetText(text); } catch { }
        }
    }

    private void OpenSelectedUrl()
    {
        var url = SelectedResult?.OpenableUrl;
        if (string.IsNullOrWhiteSpace(url)) return;
        try
        {
            Process.Start(new ProcessStartInfo(url) { UseShellExecute = true });
        }
        catch (Exception ex)
        {
            ErrorBanner = $"Could not open URL: {ex.Message}";
        }
    }

    private void BrowseBinary()
    {
        BrowseFile("Select gobuster.exe", "Executable (*.exe)|*.exe|All Files (*.*)|*.*", path => BinaryPath = path);
    }

    private static void BrowseFile(string title, string filter, Action<string> onSelected)
    {
        var dlg = new OpenFileDialog { Title = title, Filter = filter, CheckFileExists = true };
        if (dlg.ShowDialog() == true)
            onSelected(dlg.FileName);
    }

    private static void SaveFile(string title, string filter, string defaultName, Action<string> onSelected)
    {
        var dlg = new SaveFileDialog { Title = title, Filter = filter, FileName = defaultName };
        if (dlg.ShowDialog() == true)
            onSelected(dlg.FileName);
    }

    private void ExportCsv() => SaveFile("Export Results as CSV", "CSV Files (*.csv)|*.csv", $"gobuster-{SelectedModeInfo.Command}-{DateTime.Now:yyyyMMdd-HHmmss}.csv", p =>
    {
        ExportService.ExportCsv(p, FilteredResults.Cast<ScanResultItem>());
        StatusText = $"Exported CSV to {Path.GetFileName(p)}";
    });

    private void ExportJson() => SaveFile("Export Results as JSON", "JSON Files (*.json)|*.json", $"gobuster-{SelectedModeInfo.Command}-{DateTime.Now:yyyyMMdd-HHmmss}.json", p =>
    {
        ExportService.ExportJson(p, FilteredResults.Cast<ScanResultItem>());
        StatusText = $"Exported JSON to {Path.GetFileName(p)}";
    });

    private void ExportText() => SaveFile("Export Results as Plain Text", "Text Files (*.txt)|*.txt", $"gobuster-{SelectedModeInfo.Command}-{DateTime.Now:yyyyMMdd-HHmmss}.txt", p =>
    {
        ExportService.ExportText(p, FilteredResults.Cast<ScanResultItem>());
        StatusText = $"Exported TXT to {Path.GetFileName(p)}";
    });

    private void SaveProfile() => SaveFile("Save Scan Profile", "Gobuster Profile (*.gobuster.json)|*.gobuster.json|JSON Files (*.json)|*.json", $"profile-{SelectedModeInfo.Command}.gobuster.json", p =>
    {
        ExportService.SaveProfile(p, Config);
        StatusText = $"Saved profile {Path.GetFileName(p)}";
    });

    private void LoadProfile() => BrowseFile("Load Scan Profile", "Gobuster Profile (*.gobuster.json;*.json)|*.gobuster.json;*.json|All Files (*.*)|*.*", p =>
    {
        try
        {
            var loaded = ExportService.LoadProfile(p);
            if (loaded != null)
            {
                Config = loaded;
                StatusText = $"Loaded profile {Path.GetFileName(p)}";
            }
        }
        catch (Exception ex)
        {
            ErrorBanner = $"Failed to load profile: {ex.Message}";
        }
    });

    private void LoadHistoryConfig(ScanHistoryItem h)
    {
        Config = h.ConfigSnapshot.Clone();
        StatusText = $"Loaded settings from {h.TimeDisplay} ({h.ModeLabel})";
    }

    private void ViewHistoryResults(ScanHistoryItem h)
    {
        if (IsRunning) return;
        ClearResults();
        foreach (var r in h.ResultsSnapshot)
            Results.Add(r);
        FoundCount = Results.Count;
        RequestsIssued = h.RequestsIssued;
        RequestsExpected = h.RequestsExpected;
        ProgressPercent = 100;
        SelectedOutputTab = 0;
        StatusText = $"Viewing {h.ResultsSnapshot.Count} archived results from {h.TimeDisplay}";
        RelayCommand.RaiseCanExecuteChanged();
    }
}

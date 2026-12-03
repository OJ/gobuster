using System.Globalization;
using System.Windows;
using System.Windows.Data;
using System.Windows.Media;

namespace GobusterGUI.Converters;

public sealed class InverseBoolConverter : IValueConverter
{
    public object Convert(object value, Type targetType, object parameter, CultureInfo culture) =>
        value is bool b ? !b : true;

    public object ConvertBack(object value, Type targetType, object parameter, CultureInfo culture) =>
        value is bool b ? !b : false;
}

public sealed class BoolToVisibilityConverter : IValueConverter
{
    public object Convert(object value, Type targetType, object parameter, CultureInfo culture)
    {
        bool b = value is bool flag && flag;
        bool invert = string.Equals(parameter?.ToString(), "Invert", StringComparison.OrdinalIgnoreCase);
        if (invert) b = !b;
        return b ? Visibility.Visible : Visibility.Collapsed;
    }

    public object ConvertBack(object value, Type targetType, object parameter, CultureInfo culture) =>
        value is Visibility.Visible;
}

public sealed class EnumToVisibilityConverter : IValueConverter
{
    public object Convert(object value, Type targetType, object parameter, CultureInfo culture)
    {
        if (value == null || parameter == null) return Visibility.Collapsed;
        var targets = parameter.ToString()!.Split('|', StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries);
        var current = value.ToString();
        return targets.Any(t => string.Equals(t, current, StringComparison.OrdinalIgnoreCase))
            ? Visibility.Visible
            : Visibility.Collapsed;
    }

    public object ConvertBack(object value, Type targetType, object parameter, CultureInfo culture) =>
        Binding.DoNothing;
}

public sealed class StringEqualsToBoolConverter : IValueConverter
{
    public object Convert(object value, Type targetType, object parameter, CultureInfo culture) =>
        string.Equals(value?.ToString(), parameter?.ToString(), StringComparison.OrdinalIgnoreCase);

    public object ConvertBack(object value, Type targetType, object parameter, CultureInfo culture) =>
        value is true ? parameter?.ToString() ?? "" : Binding.DoNothing;
}

public sealed class StatusCategoryToBrushConverter : IValueConverter
{
    private static readonly SolidColorBrush Green = new(Color.FromRgb(16, 185, 129));
    private static readonly SolidColorBrush Cyan = new(Color.FromRgb(56, 189, 248));
    private static readonly SolidColorBrush Amber = new(Color.FromRgb(245, 158, 11));
    private static readonly SolidColorBrush Red = new(Color.FromRgb(239, 68, 68));
    private static readonly SolidColorBrush Neutral = new(Color.FromRgb(100, 116, 139));

    public object Convert(object value, Type targetType, object parameter, CultureInfo culture) =>
        value?.ToString() switch
        {
            "2xx" => Green,
            "3xx" => Cyan,
            "4xx" => Amber,
            "5xx" => Red,
            _ => Neutral
        };

    public object ConvertBack(object value, Type targetType, object parameter, CultureInfo culture) =>
        Binding.DoNothing;
}

public sealed class LogLevelToBrushConverter : IValueConverter
{
    private static readonly SolidColorBrush ErrorBrush = new(Color.FromRgb(248, 113, 113));
    private static readonly SolidColorBrush WarnBrush = new(Color.FromRgb(251, 191, 36));
    private static readonly SolidColorBrush DebugBrush = new(Color.FromRgb(148, 163, 184));
    private static readonly SolidColorBrush InfoBrush = new(Color.FromRgb(56, 189, 248));

    public object Convert(object value, Type targetType, object parameter, CultureInfo culture) =>
        value?.ToString()?.ToUpperInvariant() switch
        {
            "ERROR" => ErrorBrush,
            "WARN" => WarnBrush,
            "DEBUG" => DebugBrush,
            _ => InfoBrush
        };

    public object ConvertBack(object value, Type targetType, object parameter, CultureInfo culture) =>
        Binding.DoNothing;
}

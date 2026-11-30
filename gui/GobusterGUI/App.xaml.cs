using System.Windows;

namespace GobusterGUI;

public partial class App : Application
{
    public static void ApplyTheme(bool dark)
    {
        if (Current?.Resources.MergedDictionaries is not { Count: > 0 } dicts)
            return;

        var themeUri = new Uri(dark ? "Themes/DarkTheme.xaml" : "Themes/LightTheme.xaml", UriKind.Relative);
        dicts[0] = new ResourceDictionary { Source = themeUri };
    }
}

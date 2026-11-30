using System.ComponentModel;
using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Input;
using System.Windows.Interop;
using GobusterGUI.ViewModels;

namespace GobusterGUI;

public partial class MainWindow : Window
{
    private readonly MainViewModel _vm;

    private const int DwmwaUseImmersiveDarkMode = 20;

    [DllImport("dwmapi.dll", PreserveSig = true)]
    private static extern int DwmSetWindowAttribute(IntPtr hwnd, int attr, ref int attrValue, int attrSize);

    public MainWindow()
    {
        InitializeComponent();
        _vm = new MainViewModel();
        DataContext = _vm;

        _vm.ThemeChanged += dark =>
        {
            App.ApplyTheme(dark);
            ApplyTitleBarTheme(dark);
        };

        _vm.PropertyChanged += OnViewModelPropertyChanged;
        Loaded += (_, _) =>
        {
            ApplyTitleBarTheme(_vm.IsDarkTheme);
            UpdateDynamicColumnHeaders();
        };
    }

    private void OnViewModelPropertyChanged(object? sender, PropertyChangedEventArgs e)
    {
        if (e.PropertyName is nameof(MainViewModel.SelectedMode) or nameof(MainViewModel.Config))
        {
            UpdateDynamicColumnHeaders();
        }
    }

    private void UpdateDynamicColumnHeaders()
    {
        PrimaryTargetColumn.Header = _vm.PrimaryColumnHeader;
        DetailsColumn.Header = _vm.DetailsColumnHeader;
    }

    private void OnConfigInputChanged(object sender, RoutedEventArgs e)
    {
        _vm.RefreshCommandPreview();
    }

    private void OnResultRowDoubleClick(object sender, MouseButtonEventArgs e)
    {
        if (_vm.OpenSelectedUrlCommand.CanExecute(null))
        {
            _vm.OpenSelectedUrlCommand.Execute(null);
        }
    }

    private void ApplyTitleBarTheme(bool dark)
    {
        try
        {
            var hwnd = new WindowInteropHelper(this).Handle;
            if (hwnd == IntPtr.Zero) return;
            int value = dark ? 1 : 0;
            _ = DwmSetWindowAttribute(hwnd, DwmwaUseImmersiveDarkMode, ref value, sizeof(int));
        }
        catch
        {
            // Ignore on older Windows versions
        }
    }
}

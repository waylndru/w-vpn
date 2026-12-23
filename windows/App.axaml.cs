using Avalonia;
using Avalonia.Controls;
using Avalonia.Controls.ApplicationLifetimes;
using Avalonia.Markup.Xaml;
using Avalonia.Platform;
using Avalonia.Styling;
using Avalonia.Threading;
using WVpn.Core;
using WVpn.ViewModels;
using WVpn.Views;

namespace WVpn;

public partial class App : Application
{
    IClassicDesktopStyleApplicationLifetime? life;
    Shell shell = null!;
    MainWindow? window;
    TrayIcon? tray;
    bool handing;

    public override void Initialize() => AvaloniaXamlLoader.Load(this);

    public override void OnFrameworkInitializationCompleted()
    {
        if (ApplicationLifetime is IClassicDesktopStyleApplicationLifetime l)
        {
            life = l;
            l.ShutdownMode = ShutdownMode.OnExplicitShutdown; // closing the window leaves the tray icon
            var prefs = Prefs.Load();
            Look(prefs);
            shell = new Shell(new Api(), prefs) { HandOver = HandOver };
            shell.Settings.LookChanged = () =>
            {
                Look(prefs);
                // the texts are fixed when a window is made
                Dispatcher.UIThread.Post(() =>
                {
                    var old = window;
                    window = null;
                    Show(old);
                    if (old != null) { old.Closing -= Hide; old.Close(); }
                    MakeTray();
                });
            };
            shell.PropertyChanged += (_, e) => { if (e.PropertyName is nameof(Shell.State) or nameof(Shell.ServerName)) ShowTray(); };
            MakeTray();
            Program.Asked += () => Dispatcher.UIThread.Post(() => Show());
            Program.MustQuit += () => Dispatcher.UIThread.Post(Quit);
            shell.Start();
            DispatcherTimer.RunOnce(() => Task.Run(Program.LoadAll), TimeSpan.FromSeconds(2));
            if (!(l.Args ?? []).Contains("--tray")) Show();
        }
        base.OnFrameworkInitializationCompleted();
    }

    void Look(Prefs p)
    {
        L.Use(p.Language);
        RequestedThemeVariant = p.Theme switch { "dark" => ThemeVariant.Dark, "light" => ThemeVariant.Light, _ => ThemeVariant.Default };
    }

    void Show(MainWindow? like = null)
    {
        if (window == null)
        {
            window = new MainWindow { DataContext = shell };
            window.Closing += Hide;
            window.PropertyChanged += (s, e) =>
            {
                if (e.Property == Window.WindowStateProperty || e.Property == Visual.IsVisibleProperty)
                    shell.Visible = s == window && window is { IsVisible: true } w && w.WindowState != WindowState.Minimized;
            };
            if (like != null)
            {
                window.WindowStartupLocation = WindowStartupLocation.Manual;
                (window.Position, window.Width, window.Height) = (like.Position, like.Width, like.Height);
            }
        }
        window.Show();
        if (window.WindowState == WindowState.Minimized) window.WindowState = WindowState.Normal;
        window.Activate();
        if (shell.HasService) _ = shell.Reload();
        _ = shell.Poll();
    }

    void Hide(object? sender, WindowClosingEventArgs e)
    {
        if (e.CloseReason is WindowCloseReason.OSShutdown or WindowCloseReason.ApplicationShutdown) return;
        // a closed window is let go, with its pictures and lists: in the tray the app stays small
        if (ReferenceEquals(sender, window)) window = null;
        shell.Visible = false;
        shell.Dialog = null;
        Dispatcher.UIThread.Post(() => GC.Collect(2, GCCollectionMode.Aggressive), DispatcherPriority.Background);
    }

    void MakeTray()
    {
        tray?.Dispose();
        tray = new TrayIcon { ToolTipText = "w-vpn", Menu = [] };
        tray.Clicked += (_, _) => Show();
        TrayIcon.SetIcons(this, [tray]);
        ShowTray();
    }

    string? shownIcon;

    void ShowTray()
    {
        if (tray == null) return;
        var name = shell.State switch { VpnState.On => "on", VpnState.Blocked or VpnState.NoService => "bad", _ => "off" };
        if (shownIcon != name || tray.Icon == null)
            tray.Icon = new WindowIcon(AssetLoader.Open(new Uri($"avares://w-vpn/Assets/tray-{shownIcon = name}.ico")));
        tray.ToolTipText = shell.IsWanted ? $"w-vpn: {shell.StateText}\n{shell.ServerName}" : "w-vpn: " + (shell.StateText != "" ? shell.StateText : "…");
        var menu = tray.Menu!;
        menu.Items.Clear();
        void Add(string text, Action run)
        {
            var i = new NativeMenuItem(text);
            i.Click += (_, _) => run();
            menu.Items.Add(i);
        }
        Add(L.Open, () => Show());
        if (shell.HasService) Add(shell.ToggleText, () => shell.ToggleCommand.Execute(null));
        menu.Items.Add(new NativeMenuItemSeparator());
        if (shell.IsWanted)
        {
            Add(L.QuitOff, async () => { if (await shell.TurnOff()) Quit(); });
            Add(L.QuitKeep, Quit);
        }
        else Add(L.Quit, Quit);
    }

    void Quit()
    {
        tray?.Dispose();
        life?.Shutdown();
    }

    /// <summary>
    /// The installed copy takes over: after installing from an unpacked archive and after an update of the files.
    /// service is the service's version that called for it, "" after installing. If this copy was started for the
    /// same one and still differs from it, the files do not match the service, and trying again is no use.
    /// </summary>
    async Task<bool> HandOver(string service)
    {
        if (handing || service != "" && Program.TookOverFor == service) return false;
        handing = true;
        var tray = window == null;
        // Windows checks a program it has not seen before for some seconds: not on the window's thread
        handing = await Task.Run(() => Program.StartInstalled(service, tray));
        if (!handing) return false;
        Quit();
        return true;
    }
}

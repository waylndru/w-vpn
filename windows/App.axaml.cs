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
    Hub hub = null!;
    Shell shell = null!; // this PC: the tray is about it only
    MainWindow? window;
    TrayIcon? tray;
    bool handing;

    IStyle motion = null!;

    public override void Initialize()
    {
        AvaloniaXamlLoader.Load(this);
        motion = Styles[^1]; // Motion.axaml
        Move();
    }

    /// <summary>"Animation effects" in Windows may be switched at any time.</summary>
    void Move()
    {
        if (Controls.Motion.Allowed == Styles.Contains(motion)) return;
        if (!Styles.Remove(motion)) Styles.Add(motion);
    }

    public override void OnFrameworkInitializationCompleted()
    {
        if (ApplicationLifetime is IClassicDesktopStyleApplicationLifetime l)
        {
            life = l;
            l.ShutdownMode = ShutdownMode.OnExplicitShutdown; // closing the window leaves the tray icon
            var prefs = Prefs.Load();
            Look(prefs);
            hub = new Hub(new Api(), prefs);
            shell = hub.Pc;
            shell.HandOver = HandOver;
            Dispatcher.UIThread.UnhandledException += Fault;
            hub.PropertyChanged += (_, e) => { if (e.PropertyName == nameof(Hub.Current) && window != null) window.DataContext = hub.Current; };
            // later: the choice comes from a list of the very view that may be replaced
            shell.Settings.LookChanged = texts => Dispatcher.UIThread.Post(() =>
            {
                if (window != null) window.Blend(() => Look(prefs), texts);
                else Look(prefs);
                if (!texts) return;
                MakeTray();
                if (hub.Current.HasService) _ = hub.Current.Reload();
            });
            shell.PropertyChanged += (_, e) => { if (e.PropertyName is nameof(Shell.State) or nameof(Shell.ServerName)) ShowTray(); };
            MakeTray();
            Program.Asked += () => Dispatcher.UIThread.Post(Show);
            Program.MustQuit += () => Dispatcher.UIThread.Post(Quit);
            hub.Start();
            DispatcherTimer.RunOnce(() => Task.Run(Program.LoadAll), TimeSpan.FromSeconds(2));
            if (!(l.Args ?? []).Contains("--tray")) Show();
        }
        base.OnFrameworkInitializationCompleted();
    }

    string fault = "";
    long faultAt = -60_000;

    /// <summary>The last net: a mistake in one place must not take the whole window down.</summary>
    void Fault(object sender, DispatcherUnhandledExceptionEventArgs e)
    {
        e.Handled = true;
        var what = Program.Where(e.Exception);
        // one that comes back with every frame is told once a minute
        if (Environment.TickCount64 - faultAt < (what == fault ? 60_000 : 1000)) return;
        (fault, faultAt) = (what, Environment.TickCount64);
        Program.Note("window: " + what);
        hub.Say(L.T("Something went wrong in the window. It goes on working.", "В окне что-то пошло не так. Оно продолжает работать."), true);
    }

    void Look(Prefs p)
    {
        L.Use(p.Language);
        RequestedThemeVariant = p.Theme switch { "dark" => ThemeVariant.Dark, "light" => ThemeVariant.Light, _ => ThemeVariant.Default };
    }

    void Show()
    {
        if (window == null)
        {
            window = new MainWindow { DataContext = hub.Current };
            window.Closing += Hide;
            window.Activated += (_, _) => Move();
            window.PropertyChanged += (s, e) =>
            {
                if (e.Property == Window.WindowStateProperty || e.Property == Visual.IsVisibleProperty)
                    hub.Visible = s == window && window is { IsVisible: true } w && w.WindowState != WindowState.Minimized;
            };
        }
        window.Show();
        if (window.WindowState == WindowState.Minimized) window.WindowState = WindowState.Normal;
        window.Activate();
        if (hub.Current.HasService) _ = hub.Current.Reload();
        foreach (var d in hub.Devices) _ = d.Poll();
        if (hub.Prefs.Trouble() is { Length: > 0 } t) hub.Say(t, true);
    }

    void Hide(object? sender, WindowClosingEventArgs e)
    {
        if (e.CloseReason is WindowCloseReason.OSShutdown or WindowCloseReason.ApplicationShutdown) return;
        // a closed window is let go, with its pictures and lists: in the tray the app stays small
        if (ReferenceEquals(sender, window)) window = null;
        hub.Visible = false;
        hub.Current.Dialog = null;
        foreach (var d in hub.Devices)
        {
            // these held its list, and with that the whole window
            d.Servers.Clock = null;
            d.Servers.RowHeight = () => 54;
        }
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
        Add(L.Open, Show);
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

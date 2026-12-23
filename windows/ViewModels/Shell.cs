using System.Collections.ObjectModel;
using Avalonia.Threading;
using CommunityToolkit.Mvvm.ComponentModel;
using CommunityToolkit.Mvvm.Input;
using WVpn.Core;

namespace WVpn.ViewModels;

public enum Page { Servers, Subscriptions, Routes, Logs, Settings }

/// <summary>What the tray icon and the power button show.</summary>
public enum VpnState { Unknown, NoService, Off, Starting, On, Blocked }

public sealed record Toast(string Text, bool Bad);

/// <summary>A question or a form over the whole window; Accept keeps it open while it throws.</summary>
public abstract partial class Dialog : ObservableObject
{
    public required string Title { get; init; }
    public required string AcceptText { get; init; }
    public bool Danger { get; init; }
    public double Width { get; init; } = 480;
    public required Func<Task> Accept { get; init; }
    [ObservableProperty] string error = "";
    [ObservableProperty] bool busy;
}

public sealed class ConfirmDialog : Dialog { public required string Text { get; init; } }
public sealed partial class NameDialog : Dialog { [ObservableProperty] string name = ""; }
public sealed partial class JsonDialog : Dialog { [ObservableProperty] string text = ""; }
public sealed partial class AddDialog : Dialog
{
    [ObservableProperty] string text = "";
    [ObservableProperty] string name = "";
}
public sealed partial class SubscriptionDialog : Dialog
{
    [ObservableProperty] string name = "";
    [ObservableProperty] string url = "";
    [ObservableProperty] bool autoUpdate = true;
    [ObservableProperty] decimal? hours = 0;
    public string UserAgent { get; init; } = "";
}

/// <summary>The whole app: one status poll, the pages, dialogs and messages.</summary>
public sealed partial class Shell : ObservableObject
{
    public Api Api { get; }
    public Prefs Prefs { get; }
    public ServersPage Servers { get; }
    public SubscriptionsPage Subscriptions { get; }
    public RoutesPage Routes { get; }
    public LogsPage Logs { get; }
    public SettingsPage Settings { get; }
    public ObservableCollection<Toast> Toasts { get; } = [];
    public ObservableCollection<Sample> Speed { get; } = [];

    [ObservableProperty, NotifyPropertyChangedFor(nameof(PageModel))] Page page;
    [ObservableProperty] Dialog? dialog;
    [ObservableProperty] bool busy;
    [ObservableProperty] bool installing;
    [ObservableProperty] Status? status;
    [ObservableProperty] SystemInfo? system;
    [ObservableProperty]
    [NotifyPropertyChangedFor(nameof(StateText), nameof(StateHint), nameof(IsOn), nameof(IsBlocked), nameof(IsWanted),
        nameof(IsStarting), nameof(NoService), nameof(HasService), nameof(ToggleText))]
    VpnState state;

    [ObservableProperty] string serverName = "";
    [ObservableProperty] string error = "";
    [ObservableProperty] string downRate = "", upRate = "", downTotal = "", upTotal = "", uptime = "";
    [ObservableProperty] string otherVersion = "";

    public object PageModel => Page switch
    {
        Page.Subscriptions => Subscriptions,
        Page.Routes => Routes,
        Page.Logs => Logs,
        Page.Settings => Settings,
        _ => Servers,
    };

    public bool IsOn => State == VpnState.On;
    public bool IsBlocked => State == VpnState.Blocked;
    public bool IsStarting => State is VpnState.Starting or VpnState.Blocked;
    public bool IsWanted => State is VpnState.On or VpnState.Starting or VpnState.Blocked;
    public bool NoService => State == VpnState.NoService;
    public bool HasService => State is not (VpnState.NoService or VpnState.Unknown);
    public string ToggleText => IsWanted ? L.Disconnect : L.Connect;

    public string StateText => State switch
    {
        VpnState.On => L.T("Connected", "Подключено"),
        VpnState.Starting => L.T("Connecting…", "Подключение…"),
        VpnState.Blocked => L.T("Internet is blocked", "Интернет заблокирован"),
        VpnState.Off => L.T("Disconnected", "Отключено"),
        _ => "",
    };

    public string StateHint => State == VpnState.Blocked
        ? L.T("The VPN is down and is being started again. The kill switch keeps traffic from going around it.",
              "VPN упал и запускается заново. Kill switch не пускает трафик в обход.")
        : "";

    public string ServiceTitle => Installed.HasService
        ? L.T("The w-vpn service does not answer", "Служба w-vpn не отвечает")
        : L.T("One step left: install w-vpn", "Остался один шаг: установить w-vpn");
    public string ServiceText => Installed.HasService
        ? L.T("It runs the VPN. Windows will ask for permission to start it again.",
              "Она отвечает за VPN. Windows спросит разрешение запустить её снова.")
        : L.T("The VPN runs as a Windows service, so it starts with the PC. Windows will ask for permission once.",
              "VPN работает как служба Windows и включается вместе с компьютером. Windows один раз спросит разрешение.");
    public string ServiceButton => Installed.HasService ? L.T("Start the service", "Запустить службу") : L.T("Install", "Установить");

    /// <summary>Set by the app: hands over to the installed copy, true if there is one to hand over to.</summary>
    public Func<string, Task<bool>>? HandOver { get; set; }
    /// <summary>Whether the window is on the screen; in the tray only the state is asked for.</summary>
    public bool Visible { get; set; }

    readonly DispatcherTimer timer;
    bool polling, seen;
    DateTime switchingUntil, downSince;

    public Shell(Api api, Prefs prefs)
    {
        Api = api;
        Prefs = prefs;
        Servers = new(this);
        Subscriptions = new(this);
        Routes = new(this);
        Logs = new(this);
        Settings = new(this);
        timer = new DispatcherTimer(TimeSpan.FromSeconds(1), DispatcherPriority.Background, (_, _) => Tick());
    }

    public void Start()
    {
        timer.Start();
        _ = Poll();
    }

    int ticks;

    void Tick()
    {
        ticks++;
        if (Visible && Status?.Xray is { Running: true } x) Uptime = Format.Duration(x.StartedAt);
        // quick while something changes, slow in the tray
        var every = IsStarting || State == VpnState.NoService || Busy ? 1 : Visible ? 2 : 4;
        if (ticks % every == 0) _ = Poll();
        if (Visible && HasService)
        {
            if (Page == Page.Servers) Servers.Tick(ticks);
            if (Page == Page.Logs) _ = Logs.Load();
        }
    }

    public async Task Poll()
    {
        if (polling) return;
        polling = true;
        try
        {
            var back = downSince != default;
            var st = await Api.Get("status", Json.Default.Status);
            Show(st);
            // an update may restart the service between two polls
            if (!seen || back || System != null && st.Version != null && st.Version != System.Version)
            {
                seen = true;
                await Reload();
            }
        }
        catch (NoServiceException)
        {
            // a restart of the service takes a moment: no alarm for that
            if (downSince == default) downSince = DateTime.UtcNow;
            if (!seen && !Installed.HasService || DateTime.UtcNow - downSince > TimeSpan.FromSeconds(5))
            {
                seen = false;
                State = VpnState.NoService;
                OnPropertyChanged(nameof(ServiceTitle));
                OnPropertyChanged(nameof(ServiceText));
                OnPropertyChanged(nameof(ServiceButton));
            }
        }
        catch (ApiException) { }
        finally { polling = false; }
    }

    void Show(Status st)
    {
        downSince = default;
        Status = st;
        var up = st.Enabled && st.Xray.Running;
        // changing the server restarts Xray: that is not a disconnect
        var steady = IsOn && st.Enabled && DateTime.UtcNow < switchingUntil;
        State = up || steady ? VpnState.On : !st.Enabled ? VpnState.Off : st.Guarded && Settled ? VpnState.Blocked : VpnState.Starting;
        if (up) switchingUntil = default;
        ServerName = st.Selected?.Name ?? L.T("No server chosen", "Сервер не выбран");
        Error = st.Xray.LastError ?? "";
        if (up)
        {
            var t = st.Traffic?.Total ?? new Counter(0, 0, 0, 0);
            DownRate = Format.Speed(t.DownRate);
            UpRate = Format.Speed(t.UpRate);
            DownTotal = Format.Bytes(t.Down);
            UpTotal = Format.Bytes(t.Up);
            Uptime = Format.Duration(st.Xray.StartedAt);
            Speed.Add(new Sample(DateTimeOffset.UtcNow.ToUnixTimeMilliseconds(), t.DownRate, t.UpRate));
            while (Speed.Count > 150) Speed.RemoveAt(0);
        }
        else if (!steady) Speed.Clear();
        Servers.Mark(st.Selected?.Id, IsOn);
    }

    DateTime turnedOn;
    // right after the button the VPN is starting, not down
    bool Settled => DateTime.UtcNow - turnedOn > TimeSpan.FromSeconds(6);

    /// <summary>Everything anew: on start, after the service came back, when the window is shown again.</summary>
    public async Task Reload() => await Try(async () =>
    {
        System = await Api.Get("system", Json.Default.SystemInfo);
        var mine = Version;
        OtherVersion = !Installed.IsThis && mine != "" && System.Version != mine
            ? L.T($"Version {System.Version} is installed, this is {mine}.", $"Установлена версия {System.Version}, а это {mine}.") : "";
        // the files were updated under a running window: the new one takes over
        if (Installed.IsThis && System.Version != mine && HandOver != null && await HandOver(System.Version)) return;
        await Servers.Load();
        await Subscriptions.Load();
        await Settings.Load();
        if (IsOn && Speed.Count < 2)
        {
            var h = await Api.Get("traffic/history", Json.Default.SpeedHistory);
            var shift = DateTimeOffset.UtcNow.ToUnixTimeMilliseconds() - h.Now;
            Speed.Clear();
            foreach (var s in (h.Samples ?? []).TakeLast(150)) Speed.Add(s with { T = s.T + shift });
        }
    });

    public static string Version =>
        typeof(Shell).Assembly.GetCustomAttributes(typeof(global::System.Reflection.AssemblyInformationalVersionAttribute), false)
            is [global::System.Reflection.AssemblyInformationalVersionAttribute a, ..] ? a.InformationalVersion.Split('+')[0] : "";

    public string UpdateText => L.T("Update", "Обновить");

    [RelayCommand]
    async Task Toggle()
    {
        if (Busy || !HasService) return;
        Busy = true;
        var on = !IsWanted;
        if (on) { turnedOn = DateTime.UtcNow; State = VpnState.Starting; }
        await Try(() => Api.Post("connect", new EnabledBody(on), Json.Default.EnabledBody));
        Busy = false;
        await Poll();
    }

    /// <summary>For the tray's "Disconnect and quit".</summary>
    public Task<bool> TurnOff() => Try(() => Api.Post("connect", new EnabledBody(false), Json.Default.EnabledBody));

    public async Task Select(ServerRow s)
    {
        if (Busy || s.IsSelected && IsWanted) return;
        Busy = true;
        if (IsOn) switchingUntil = DateTime.UtcNow.AddSeconds(4);
        else { turnedOn = DateTime.UtcNow; State = VpnState.Starting; }
        Servers.Mark(s.Id, false);
        await Try(() => Api.Post($"servers/{s.Id}/select"));
        Busy = false;
        await Poll();
    }

    [RelayCommand]
    void Go(string to) => Page = Enum.Parse<Page>(to);

    partial void OnPageChanged(Page value)
    {
        if (!HasService) return;
        _ = value switch
        {
            Page.Subscriptions => Try(Subscriptions.Load),
            Page.Routes => Try(Routes.Load),
            Page.Logs => Logs.Load(),
            Page.Settings => Settings.Open(),
            _ => Try(Servers.Load),
        };
    }

    [RelayCommand]
    async Task Install()
    {
        if (Installing) return;
        Installing = true;
        var ok = await Installed.Install();
        if (ok && !Installed.IsThis && HandOver != null && await HandOver("")) return;
        downSince = default;
        await Poll();
        Installing = false;
    }

    /// <summary>Runs an action; what goes wrong is shown, not thrown.</summary>
    public async Task<bool> Try(Func<Task> action)
    {
        try
        {
            await action();
            return true;
        }
        catch (NoServiceException) { Say(L.T("The service does not answer", "Служба не отвечает"), true); }
        catch (Exception e) when (e is ApiException or TaskCanceledException or global::System.Text.Json.JsonException) { Say(e.Message, true); }
        return false;
    }

    public async void Say(string text, bool bad = false)
    {
        var t = new Toast(text, bad);
        Toasts.Add(t);
        if (Toasts.Count > 3) Toasts.RemoveAt(0);
        await Task.Delay(bad ? 7000 : 3000);
        Toasts.Remove(t);
    }

    [RelayCommand]
    void Dismiss() { if (Dialog is { Busy: false }) Dialog = null; }

    [RelayCommand]
    async Task Accept()
    {
        if (Dialog is not { Busy: false } d) return;
        d.Busy = true;
        d.Error = "";
        try
        {
            await d.Accept();
            Dialog = null;
        }
        catch (NoServiceException) { d.Error = L.T("The service does not answer", "Служба не отвечает"); }
        catch (Exception e) when (e is ApiException or TaskCanceledException or global::System.Text.Json.JsonException) { d.Error = e.Message; }
        finally { d.Busy = false; }
    }
}

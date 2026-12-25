using System.Collections.ObjectModel;
using System.Text.Json.Nodes;
using Avalonia.Threading;
using CommunityToolkit.Mvvm.ComponentModel;
using CommunityToolkit.Mvvm.Input;
using WVpn.Core;

namespace WVpn.ViewModels;

public enum Page { Servers, Subscriptions, Routes, Logs, Settings, System }

/// <summary>What the tray icon and the power button show.</summary>
public enum VpnState { Unknown, NoService, Off, Starting, On, Blocked }

public sealed partial class Toast(string text, bool bad) : ObservableObject
{
    public string Text => text;
    public bool Bad => bad;
    [ObservableProperty] bool leaving; // it fades out
}

/// <summary>A question or a form over the whole window; Accept keeps it open while it throws.</summary>
public abstract partial class Dialog : ObservableObject
{
    public required string Title { get; init; }
    public required string AcceptText { get; init; }
    public bool Danger { get; init; }
    /// <summary>Only to read: closing is all there is to do.</summary>
    public bool ReadOnly { get; init; }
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
    [ObservableProperty] string userAgent = "";
    [ObservableProperty] bool autoUpdate = true;
    [ObservableProperty] decimal? hours = 0;
}

/// <summary>One device, this PC or a router: its status poll, pages and dialogs.</summary>
public sealed partial class Shell : ObservableObject
{
    public Hub Hub { get; }
    public Api Api { get; }
    public Prefs Prefs => Hub.Prefs;
    /// <summary>Null for this PC.</summary>
    public Router? Router { get; }
    readonly RouterLink? link;
    public bool IsRouter => Router != null;
    public bool IsPc => Router == null;
    public string Name => Router?.Name ?? L.ThisPc;
    [ObservableProperty] bool isCurrent;
    // what a router said instead of its status
    string problem = "";
    bool wrongPassword;
    public ServersPage Servers { get; }
    public SubscriptionsPage Subscriptions { get; }
    public RoutesPage Routes { get; }
    public LogsPage Logs { get; }
    public SettingsPage Settings { get; }
    readonly SystemPage systemPage;
    public ObservableCollection<Sample> Speed { get; } = [];

    [ObservableProperty, NotifyPropertyChangedFor(nameof(PageModel), nameof(HasPage), nameof(HasProblem))] Page page;
    [ObservableProperty] Dialog? dialog;
    [ObservableProperty] bool busy;
    [ObservableProperty] int switches;
    [ObservableProperty] bool installing;
    [ObservableProperty] Status? status;
    [ObservableProperty] SystemInfo? system;
    [ObservableProperty]
    [NotifyPropertyChangedFor(nameof(StateText), nameof(StateHint), nameof(IsOn), nameof(IsLit), nameof(IsBlocked), nameof(IsWanted),
        nameof(IsStarting), nameof(NoService), nameof(HasService), nameof(IsWaiting), nameof(HasPage), nameof(HasProblem), nameof(ToggleText))]
    VpnState state;

    [ObservableProperty] string serverName = "";
    [ObservableProperty] string error = "";
    [ObservableProperty] double downRate, upRate, cpuLoad;
    [ObservableProperty] bool hasCpu;
    [ObservableProperty] string since = "", cpuXray = "";
    public Balancer Balancer { get; } = new();
    [ObservableProperty] string downTotal = "", upTotal = "", uptime = "";
    [ObservableProperty] string otherVersion = "";
    /// <summary>A router with the password everyone knows; this PC has none.</summary>
    [ObservableProperty] bool defaultPass;

    public object PageModel => Page switch
    {
        Page.Subscriptions => Subscriptions,
        Page.Routes => Routes,
        Page.Logs => Logs,
        Page.Settings => Settings,
        Page.System => systemPage,
        _ => Servers,
    };

    public bool IsOn => State == VpnState.On;
    /// <summary>The power button is lit from the press on.</summary>
    public bool IsLit => State is VpnState.On or VpnState.Starting;
    public bool IsBlocked => State == VpnState.Blocked;
    public bool IsStarting => State is VpnState.Starting or VpnState.Blocked;
    public bool IsWanted => State is VpnState.On or VpnState.Starting or VpnState.Blocked;
    public bool NoService => State == VpnState.NoService;
    /// <summary>A router that has not answered yet.</summary>
    public bool IsWaiting => IsRouter && State == VpnState.Unknown;
    public bool HasService => State is not (VpnState.NoService or VpnState.Unknown);
    /// <summary>The look of the window can be changed without the service, too.</summary>
    public bool HasPage => HasService || Page == Page.System;
    public bool HasProblem => NoService && Page != Page.System;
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

    public string ServiceTitle => IsRouter ? wrongPassword
        ? L.T($"{Name} does not accept the password", $"{Name} не принимает пароль")
        : L.T($"{Name} does not answer", $"{Name} не отвечает") : Installed.HasService
        ? L.T("The w-vpn service does not answer", "Служба w-vpn не отвечает")
        : L.T("One step left: install w-vpn", "Остался один шаг: установить w-vpn");
    public string ServiceText => IsRouter ? wrongPassword
        ? L.T("It was changed, or belongs to another Windows user.", "Его сменили, или он сохранён под другим пользователем Windows.")
        : problem != "" ? problem : L.T($"{Router!.Address}. The window keeps trying.", $"{Router!.Address}. Окно продолжает пробовать.") : Installed.HasService
        ? L.T("It runs the VPN. Windows will ask for permission to start it again.",
              "Она отвечает за VPN. Windows спросит разрешение запустить её снова.")
        : L.T("The VPN runs as a Windows service, so it starts with the PC. Windows will ask for permission once.",
              "VPN работает как служба Windows и включается вместе с компьютером. Windows один раз спросит разрешение.");
    public string ServiceButton => IsRouter ? wrongPassword ? L.T("Enter the password", "Ввести пароль") : L.Edit : Installed.HasService ? L.T("Start the service", "Запустить службу") : L.T("Install", "Установить");

    /// <summary>Set by the app: hands over to the installed copy, true if there is one to hand over to.</summary>
    public Func<string, Task<bool>>? HandOver { get; set; }
    public string NoAnswer => IsRouter ? L.T($"{Name} does not answer", $"{Name} не отвечает") : L.T("The service does not answer", "Служба не отвечает");

    /// <summary>Whether this device is on the screen; otherwise only its state is asked for.</summary>
    public bool Visible
    {
        get;
        set
        {
            if (field == value) return;
            field = value;
            if (value && seen) _ = CatchUp();
        }
    }

    /// <summary>Back on the screen: what the window gathered itself has a hole.</summary>
    async Task CatchUp()
    {
        await Poll();
        await LoadSpeed();
    }

    /// <summary>The last 5 minutes from the service, whole.</summary>
    async Task LoadSpeed()
    {
        if (!IsOn) return;
        try
        {
            var h = await Api.Get("traffic/history", Json.Default.SpeedHistory);
            if (!IsOn) return;
            var shift = DateTimeOffset.UtcNow.ToUnixTimeMilliseconds() - h.Now;
            Speed.Clear();
            foreach (var s in (h.Samples ?? []).TakeLast(150)) Speed.Add(s with { T = s.T + shift });
        }
        catch (Exception e) when (e is ApiException or NoServiceException or OperationCanceledException or global::System.Text.Json.JsonException) { }
    }

    readonly SemaphoreSlim turn = new(1, 1);

    /// <summary>For what writes the settings of this device: one after another, or one undoes the other.</summary>
    public async Task<T> InTurn<T>(Func<Task<T>> write)
    {
        await turn.WaitAsync();
        try { return await write(); }
        finally { turn.Release(); }
    }

    /// <summary>Changes the settings on top of what is in force now, and gives them back whole.</summary>
    public Task<JsonObject> ChangeSettings(Action<JsonObject> change) => InTurn(async () =>
    {
        var s = await Api.Get("settings", Json.Default.JsonObject);
        change(s);
        await Api.Put("settings", s, Json.Default.JsonObject);
        return s;
    });

    /// <summary>A drop of Xray seen for less than this is no disconnect; the same as in the web interface.</summary>
    static readonly TimeSpan Grace = TimeSpan.FromSeconds(1.5);

    readonly DispatcherTimer timer;
    bool polling, seen, stopped;
    bool dropped; // the VPN went down by itself, and its chart with it
    DateTime switchingUntil, downSince, xrayDownSince;

    public Shell(Hub hub, Api api, Router? router = null, RouterLink? link = null)
    {
        (Hub, Api, Router, this.link) = (hub, api, router, link);
        Servers = new(this);
        Subscriptions = new(this);
        Routes = new(this);
        Logs = new(this);
        Settings = new(this);
        systemPage = new(this);
        timer = new DispatcherTimer(TimeSpan.FromSeconds(1), DispatcherPriority.Background, (_, _) => Tick());
    }

    public void Start()
    {
        timer.Start();
        _ = Poll();
    }

    public void Stop()
    {
        stopped = true;
        timer.Stop();
        link?.Dispose(); // what still runs on it ends quietly
    }

    /// <summary>The window has turned to this device.</summary>
    public void Shown()
    {
        Speed.Clear();
        _ = seen ? Reload() : Poll();
        if (seen) OnPageChanged(Page);
    }

    int ticks;

    void Tick()
    {
        ticks++;
        if (IsRouter && !Visible)
        {
            // the dot in the list, now and then
            if (Hub.Visible && ticks % 15 == 0) _ = Poll();
            return;
        }
        if (Visible && Status?.Xray is { Running: true } x) Uptime = Format.Duration(x.StartedAt);
        // quick while something changes, slow in the tray
        var every = IsStarting || State == VpnState.NoService || Busy || xrayDownSince != default ? 1 : Visible ? 2 : 4;
        if (ticks % every == 0) _ = Poll();
        if (Visible && HasService)
        {
            if (Page == Page.Servers) Servers.Tick(ticks);
            if (Page == Page.Logs) _ = Logs.Load();
        }
    }

    int presses; // of the power button and of servers
    bool pressed; // the service has not answered to it yet

    void Press(bool begin) => (pressed, presses) = (begin, presses + 1);

    public int Presses => presses;
    /// <summary>Whether nothing was pressed since this count of presses, so that an answer asked for then still holds.</summary>
    public bool IsFresh(int asked) => !pressed && asked == presses;

    public async Task Poll()
    {
        if (polling || stopped) return;
        polling = true;
        try
        {
            var back = downSince != default;
            // an answer from before a press of the button is out of date
            Status st;
            int asked;
            do
            {
                asked = presses;
                st = await Api.Get("status", Json.Default.Status);
            } while (asked != presses);
            if (stopped) return;
            if (IsRouter) Answered();
            if (pressed) return;
            Show(st);
            if (IsRouter && !Visible) return;
            var returned = dropped && IsOn;
            if (returned) dropped = false;
            // an update may restart the service between two polls
            if (!seen || back || System != null && st.Version != null && st.Version != System.Version)
            {
                seen = true;
                await Reload();
                if (Speed.Count < 2) await LoadSpeed();
                if (Page is Page.Routes or Page.Settings) OnPageChanged(Page);
            }
            else if (returned) await LoadSpeed(); // the service still has what was before the drop
        }
        catch (Exception) when (stopped) { }
        catch (Exception e) when (IsRouter && e is ApiException or global::System.Text.Json.JsonException)
        {
            Refused(e is ApiException ? e.Message : L.T("Something answers there, but it is not w-vpn", "По этому адресу отвечает не w-vpn"), e is SignInException);
        }
        catch (Exception e) when (e is NoServiceException or OperationCanceledException)
        {
            // a restart of the service takes a moment: no alarm for that
            if (downSince == default) downSince = DateTime.UtcNow;
            if (!seen && (IsRouter || !Installed.HasService) || DateTime.UtcNow - downSince > TimeSpan.FromSeconds(5))
            {
                Refused("", false);
            }
        }
        catch (ApiException) { }
        finally { polling = false; }
    }

    void Refused(string why, bool password)
    {
        (seen, problem, wrongPassword) = (false, why, password);
        State = VpnState.NoService;
        Speed.Clear(); // the service knows what is missing: asked for when it is back
        OnPropertyChanged(nameof(ServiceTitle));
        OnPropertyChanged(nameof(ServiceText));
        OnPropertyChanged(nameof(ServiceButton));
    }

    void Answered()
    {
        if (link is not { Ip: not "" } l || Router!.LastIp == l.Ip) return;
        Router.LastIp = l.Ip;
        Prefs.Save();
    }

    void Show(Status st)
    {
        downSince = default;
        Status = st;
        DefaultPass = IsRouter && st.DefaultPass;
        var up = st.Enabled && st.Xray.Running;
        // changing the server restarts Xray, and it may restart by itself: that is not a disconnect
        var now = DateTime.UtcNow;
        if (up || !IsOn || !st.Enabled) xrayDownSince = default;
        else if (xrayDownSince == default) xrayDownSince = now;
        var steady = xrayDownSince != default && (now < switchingUntil || now - xrayDownSince < Grace);
        if (!st.Enabled) dropped = false;
        else if (xrayDownSince != default && !steady) (dropped, xrayDownSince) = (true, default);
        State = up || steady ? VpnState.On : !st.Enabled ? VpnState.Off : st.Guarded && Settled ? VpnState.Blocked : VpnState.Starting;
        if (up) switchingUntil = default;
        ServerName = st.Selected?.Name ?? L.T("No server chosen", "Сервер не выбран");
        Error = st.Xray.LastError ?? "";
        if (up)
        {
            var t = st.Traffic?.Total ?? new Counter(0, 0, 0, 0);
            DownRate = t.DownRate;
            UpRate = t.UpRate;
            DownTotal = Format.Bytes(t.Down);
            UpTotal = Format.Bytes(t.Up);
            Uptime = Format.Duration(st.Xray.StartedAt);
            Since = $"{L.T("since", "с")} {Format.Time(st.Xray.StartedAt)}";
            HasCpu = st.Cpu is { Ok: true };
            if (st.Cpu is { Ok: true } cpu)
            {
                CpuLoad = cpu.Router;
                CpuXray = $"Xray {cpu.Xray:0}%" + (st.Traffic?.MemoryMb > 0 ? $" · {st.Traffic.MemoryMb:0} {L.T("MB", "МБ")}" : "");
            }
            Speed.Add(new Sample(DateTimeOffset.UtcNow.ToUnixTimeMilliseconds(), t.DownRate, t.UpRate));
            while (Speed.Count > 155) Speed.RemoveAt(0);
        }
        else if (!steady) Speed.Clear();
        Balancer.Show(st, IsOn);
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
        OtherVersion = IsPc && !Installed.IsThis && mine != "" && System.Version != mine
            ? L.T($"Version {System.Version} is installed, this is {mine}.", $"Установлена версия {System.Version}, а это {mine}.") : "";
        // the files were updated under a running window: the new one takes over
        if (IsPc && Installed.IsThis && System.Version != mine && HandOver != null && await HandOver(System.Version)) return;
        await Servers.Load();
        await Subscriptions.Load();
        await Settings.Load();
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
        Press(true);
        var on = !IsWanted;
        if (on) { turnedOn = DateTime.UtcNow; State = VpnState.Starting; }
        await Try(() => Api.Post("connect", new EnabledBody(on), Json.Default.EnabledBody));
        Press(false);
        Busy = false;
        await Poll();
    }

    /// <summary>For the tray's "Disconnect and quit".</summary>
    public Task<bool> TurnOff() => Try(() => Api.Post("connect", new EnabledBody(false), Json.Default.EnabledBody));

    public async Task Select(ServerRow s)
    {
        if (Busy || s.IsSelected && IsWanted) return;
        Busy = true;
        Press(true);
        if (IsOn) { switchingUntil = DateTime.UtcNow.AddSeconds(4); Switches++; }
        else { turnedOn = DateTime.UtcNow; State = VpnState.Starting; }
        Servers.Mark(s.Id, false);
        await Try(() => Api.Post($"servers/{s.Id}/select"));
        Press(false);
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
            Page.System => Try(Settings.Load),
            _ => Try(Servers.Load),
        };
    }

    public void ChangePassword(string why = "")
    {
        PasswordDialog d = null!;
        d = new PasswordDialog
        {
            Title = L.PasswordChange, AcceptText = L.T("Change", "Сменить"), Text = why, User = Router!.User,
            Accept = async () =>
            {
                if (d.Password != d.Again) throw new ApiException(L.T("The passwords do not match", "Пароли не совпадают"));
                var user = d.User.Trim() is { Length: > 0 } u ? u : Router.User;
                await Api.Post("password", new PasswordBody(user, Router.Password(), d.Password), Json.Default.PasswordBody);
                (Router.User, Router.Secret) = (user, Router.Hide(d.Password));
                Prefs.Save();
                link!.Use(user, d.Password);
                Say(L.T("Password changed", "Пароль изменён"));
            },
        };
        Dialog = d;
    }

    [RelayCommand] void Password() => ChangePassword();
    [RelayCommand] void EditRouter() => Hub.Edit(this);
    [RelayCommand] void RemoveRouter() => Hub.Remove(this);
    [RelayCommand]
    void Pick()
    {
        if (Page == Page.System) Page = Page.Servers;
        Hub.Open(this);
    }

    [RelayCommand]
    async Task Install()
    {
        if (IsRouter)
        {
            Hub.Edit(this);
            return;
        }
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
        catch (Exception) when (stopped) { }
        catch (NoServiceException) { Say(NoAnswer, true); }
        catch (Exception e) when (e is ApiException or TaskCanceledException or global::System.Text.Json.JsonException) { Say(e.Message, true); }
        return false;
    }

    // a message about a device that is no longer on the screen says which one
    public void Say(string text, bool bad = false)
    {
        if (!stopped) Hub.Say(IsCurrent ? text : $"{Name}: {text}", bad);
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
            if (Dialog == d) Dialog = null;
        }
        catch (NoServiceException) { d.Error = NoAnswer; }
        catch (Exception e) when (e is ApiException or TaskCanceledException or global::System.Text.Json.JsonException) { d.Error = e.Message; }
        finally { d.Busy = false; }
    }
}

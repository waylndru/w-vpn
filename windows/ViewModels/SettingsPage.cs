using System.Collections.ObjectModel;
using System.Text.Json.Nodes;
using CommunityToolkit.Mvvm.ComponentModel;
using CommunityToolkit.Mvvm.Input;
using WVpn.Core;

namespace WVpn.ViewModels;

/// <summary>What belongs to this PC alone: how it is connected, the look of the window. The same settings, another page.</summary>
public sealed record SystemPage(Shell Shell)
{
    public SettingsPage Settings => Shell.Settings;
}

public sealed partial class SettingsPage(Shell shell) : ObservableObject
{
    public Shell Shell => shell;
    JsonObject? stored; // whole, with the fields this window does not know
    bool filling;
    int changes; // saves begun: an answer from before one is out of date
    readonly Dictionary<string, object?> waiting = []; // typed, and Save was pressed
    Task storing = Task.CompletedTask;

    /// <summary>One setting: its name in the JSON, its value there and on the page.</summary>
    sealed record Field(string Key, Func<JsonObject, object?> In, Func<object?> Get, Action<object?> Set);

    static Field Switch(string key, Func<bool> get, Action<bool> set) => new(key, s => (bool?)s[key] ?? false, () => get(), v => set(v is true));
    static Field Number(string key, Func<decimal?> get, Action<decimal?> set) => new(key, s => (int?)s[key], () => (int?)get(), v => set((int?)v));
    static Field Text(string key, Func<string?> get, Action<string> set, string none = "") => new(key, s => (string?)s[key] ?? none, () => get() ?? "", v => set((string)v!));

    Field[]? switches, typed;

    /// <summary>These work at once; a router has no mode and kill switch, this PC serves no network.</summary>
    Field[] Switches => switches ??=
    [
        .. shell.IsRouter
            ? new[] { Switch("dnsEnabled", () => DnsEnabled, v => DnsEnabled = v), Switch("proxyEnabled", () => ProxyEnabled, v => ProxyEnabled = v) }
            : new[] { Text("mode", () => Mode, v => Mode = v, "tun"), Switch("killSwitch", () => KillSwitch, v => KillSwitch = v) },
        Switch("autoTest", () => AutoTest, v => AutoTest = v),
        Switch("sendHwid", () => SendHwid, v => SendHwid = v),
        Switch("accessLog", () => AccessLog, v => AccessLog = v),
        // a list that is being replaced has nothing chosen for a moment: that is no choice of the user
        Text("logLevel", () => LogLevel ?? (string?)stored?["logLevel"] ?? "warning", v => LogLevel = v, "warning"),
    ];

    /// <summary>These wait for Save.</summary>
    Field[] Typed => typed ??=
    [
        .. shell.IsRouter ? new[] { Number("dnsPort", () => DnsPort, v => DnsPort = v) } : new Field[0],
        Number("proxyPort", () => ProxyPort, v => ProxyPort = v),
        Number("mtu", () => Mtu, v => Mtu = v),
        Number("testTimeout", () => TestTimeout, v => TestTimeout = v),
        Number("autoTestMinutes", () => AutoTestMinutes, v => AutoTestMinutes = v),
        Text("testUrl", () => TestUrl, v => TestUrl = v),
        Text("userAgent", () => UserAgent, v => UserAgent = v),
        Text("hwid", () => Hwid, v => Hwid = v),
        Text("deviceModel", () => DeviceModel, v => DeviceModel = v),
        Text("deviceOs", () => DeviceOs, v => DeviceOs = v),
        Text("osVersion", () => OsVersion, v => OsVersion = v),
        Text("geoipUrl", () => GeoIpUrl, v => GeoIpUrl = v),
        Text("geositeUrl", () => GeoSiteUrl, v => GeoSiteUrl = v),
    ];

    /// <summary>What the page shows and is not in force.</summary>
    Dictionary<string, object?> Changed(IEnumerable<Field> of)
    {
        var all = new Dictionary<string, object?>();
        if (stored is { } s)
            foreach (var f in of)
                if (f.Get() is var v && !Equals(v, f.In(s))) all[f.Key] = v;
        return all;
    }

    [ObservableProperty, NotifyPropertyChangedFor(nameof(IsTun), nameof(IsProxy), nameof(IsBoth), nameof(HasTun), nameof(HasProxy), nameof(ModeHint), nameof(KillHint))]
    string mode = "tun";
    [ObservableProperty] bool killSwitch;
    [ObservableProperty] decimal? proxyPort = 17881;
    [ObservableProperty] bool dnsEnabled;
    [ObservableProperty] decimal? dnsPort = 53;
    [ObservableProperty] bool proxyEnabled;
    [ObservableProperty] decimal? mtu = 1500;
    [ObservableProperty] decimal? testTimeout = 5;
    [ObservableProperty] string logLevel = "warning";
    [ObservableProperty] bool accessLog;
    [ObservableProperty] string deviceModel = "";
    [ObservableProperty] string deviceOs = "";
    [ObservableProperty] string osVersion = "";

    [ObservableProperty] bool autoTest;
    [ObservableProperty] decimal? autoTestMinutes = 1;
    [ObservableProperty] string testUrl = "";
    [ObservableProperty] string userAgent = "";
    [ObservableProperty] bool sendHwid;
    [ObservableProperty] string hwid = "";
    [ObservableProperty] string geoIpUrl = "";
    [ObservableProperty] string geoSiteUrl = "";
    [ObservableProperty] bool dirty;
    [ObservableProperty] bool saving;

    public bool IsTun { get => Mode == "tun"; set { if (value) Mode = "tun"; } }
    public bool IsProxy { get => Mode == "proxy"; set { if (value) Mode = "proxy"; } }
    public bool IsBoth { get => Mode == "both"; set { if (value) Mode = "both"; } }
    public bool HasTun => Mode != "proxy";
    public bool HasProxy => Mode != "tun";
    public string ModeHint => Mode switch
    {
        "proxy" => L.T("Browsers and the programs that follow the Windows proxy setting.", "Браузеры и программы, которые слушаются настройки прокси в Windows."),
        "both" => L.T("All programs, and the Windows proxy setting as well.", "Все программы, и вдобавок настройка прокси в Windows."),
        _ => L.T("All programs. The local network stays direct.", "Все программы. Локальная сеть остаётся напрямую."),
    };
    public string KillHint => Mode == "proxy"
        ? L.T("Blocks the internet if the VPN drops. In this mode it only holds back the programs that use the proxy; the rest go direct anyway.",
              "Блокирует интернет, если VPN упал. В этом режиме удержит только программы, которые ходят через прокси: остальные и так идут напрямую.")
        : L.T("Blocks the internet if the VPN drops: until it is back, programs do not go direct. The local network stays.",
              "Блокирует интернет, если VPN упал: пока он не вернётся, программы не пойдут напрямую. Локальная сеть останется.");

    public bool StartUp { get => Autostart.On; set { Autostart.On = value; OnPropertyChanged(); } }

    public string About => shell.System is { } s ? $"w-vpn {s.Version} · Xray {s.XrayVersion}" : "";

    public string Where => shell.System is { LanIface: { } i, ContainerIp: var ip } && shell.IsRouter ? $"{i} {ip}" : "";
    public string Address => shell.Router?.Address ?? "";
    public string[] LogLevels { get; } = ["debug", "info", "warning", "error", "none"];

    /// <summary>Set by the app; true if the texts have changed too.</summary>
    public Action<bool>? LookChanged { get; set; }
    void Look(Action change, bool texts = false) { change(); shell.Prefs.Save(); LookChanged?.Invoke(texts); }
    public int ThemeIndex
    {
        get => Array.IndexOf(["", "dark", "light"], shell.Prefs.Theme);
        set { if (value >= 0 && value != ThemeIndex) Look(() => shell.Prefs.Theme = new[] { "", "dark", "light" }[value]); }
    }
    public int LanguageIndex
    {
        get => Array.IndexOf(["", "en", "ru"], shell.Prefs.Language);
        set { if (value >= 0 && value != LanguageIndex) Look(() => shell.Prefs.Language = new[] { "", "en", "ru" }[value], true); }
    }
    public string[] Themes => [L.AsWindows, L.Dark, L.Light];
    public string[] Languages => [L.AsWindows, "English", "Русский"];

    public async Task Load()
    {
        if (Saving) return; // it brings the settings itself
        var n = changes;
        var s = await shell.Api.Get("settings", Json.Default.JsonObject);
        if (n == changes) Take(s);
    }

    /// <summary>
    /// These settings are in force now. What the user has changed meanwhile stays: a field that no longer shows
    /// what was sent, or, if it was not sent, what was in force before.
    /// </summary>
    void Take(JsonObject s, Dictionary<string, object?>? sent = null)
    {
        var was = stored;
        filling = true;
        foreach (var f in Switches.Concat(Typed))
            if (was == null || Equals(f.Get(), sent != null && sent.TryGetValue(f.Key, out var v) ? v : f.In(was))) f.Set(f.In(s));
        stored = s;
        filling = false;
        Dirty = Changed(Typed).Count > 0;
        OnPropertyChanged(nameof(About));
        OnPropertyChanged(nameof(Where));
    }

    protected override void OnPropertyChanged(global::System.ComponentModel.PropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (filling || stored == null) return;
        switch (e.PropertyName)
        {
            case nameof(Mode) or nameof(KillSwitch) or nameof(AutoTest) or nameof(SendHwid)
                or nameof(DnsEnabled) or nameof(ProxyEnabled) or nameof(AccessLog) or nameof(LogLevel): // a switch works at once
                _ = Store([]);
                break;
            case nameof(ProxyPort) or nameof(AutoTestMinutes) or nameof(TestUrl) or nameof(UserAgent) or nameof(Hwid)
                or nameof(GeoIpUrl) or nameof(GeoSiteUrl) or nameof(DnsPort) or nameof(Mtu) or nameof(TestTimeout)
                or nameof(DeviceModel) or nameof(DeviceOs) or nameof(OsVersion):
                Dirty = Changed(Typed).Count > 0;
                break;
        }
    }

    [RelayCommand] Task Save() => Store(Ready(Typed));

    [RelayCommand]
    void Undo()
    {
        if (stored is not { } s) return;
        filling = true;
        foreach (var f in Typed) f.Set(f.In(s));
        filling = false;
        Dirty = false;
    }

    /// <summary>What is typed in these fields, without the spaces around it, if it differs from what is in force.</summary>
    Dictionary<string, object?> Ready(Field[] of)
    {
        filling = true;
        foreach (var f in of)
            if (f.Get() is string t) f.Set(t.Trim());
        filling = false;
        Dirty = Changed(Typed).Count > 0;
        return Changed(of);
    }

    /// <summary>Saves the switches that were flipped, and then this. A save that is running takes it along.</summary>
    Task Store(Dictionary<string, object?> ready)
    {
        foreach (var (key, v) in ready) waiting[key] = v;
        if (!Saving && stored != null) storing = Send();
        return storing;
    }

    async Task Send()
    {
        Saving = true;
        var failed = false;
        try
        {
            while (stored is { } now)
            {
                // a switch goes alone: a wrong number in a field must not hold it back
                var part = Changed(Switches);
                if (part.Count == 0)
                {
                    foreach (var f in Typed)
                        if (waiting.TryGetValue(f.Key, out var v) && !Equals(v, f.In(now))) part[f.Key] = v;
                    waiting.Clear();
                }
                if (part.Count == 0) break;
                changes++;
                var s = new JsonObject();
                var ok = await shell.Try(async () =>
                {
                    // on top of what is in force now: the routing page and the web save to the same place
                    s = await shell.Api.Get("settings", Json.Default.JsonObject);
                    foreach (var (key, v) in part) s[key] = Node(v);
                    await shell.Api.Put("settings", s, Json.Default.JsonObject);
                });
                if (ok)
                {
                    Take(s, part);
                    continue;
                }
                failed = true;
                // a switch goes back to what is in force, unless it was flipped again; what is typed stays
                filling = true;
                foreach (var f in Switches)
                    if (part.TryGetValue(f.Key, out var v) && Equals(f.Get(), v)) f.Set(f.In(now));
                filling = false;
            }
        }
        finally { Saving = false; }
        if (failed)
            // the answer may have been lost, not the change
            try { await Load(); }
            catch (Exception e) when (e is ApiException or NoServiceException or OperationCanceledException or global::System.Text.Json.JsonException) { }
        await shell.Poll();
    }

    // an emptied number is sent as 0: the service says what it may be
    static JsonNode? Node(object? v) => v switch { bool b => JsonValue.Create(b), int i => JsonValue.Create(i), string s => JsonValue.Create(s), _ => JsonValue.Create(0) };

    [RelayCommand]
    void OpenWeb() => Installed.OpenLink(shell.Router?.Address);

    [RelayCommand]
    void Agent(string name) => UserAgent = name != "" ? name : $"w-vpn-mikrotik/{shell.System?.Version ?? "dev"}";

    [RelayCommand]
    void NewHwid() => shell.Dialog = new ConfirmDialog
    {
        Title = L.T("A new HWID?", "Новый HWID?"), AcceptText = L.T("Make a new one", "Создать новый"),
        Text = L.T("The panel will count it as a new device. It is in force after Save.", "Панель посчитает его новым устройством. Заработает после сохранения."),
        Accept = () =>
        {
            Hwid = Convert.ToHexStringLower(global::System.Security.Cryptography.RandomNumberGenerator.GetBytes(8));
            return Task.CompletedTask;
        },
    };

    [RelayCommand]
    Task Running() => shell.Try(async () =>
    {
        var text = JsonText.Pretty(await shell.Api.GetText("config"));
        shell.Dialog = new JsonDialog
        {
            Title = L.RunningConfig, AcceptText = L.T("Close", "Закрыть"), Text = text, Width = 700, ReadOnly = true,
            Accept = () => Task.CompletedTask,
        };
    });

    /// <summary>The page is on the screen: also what takes longer to find out.</summary>
    public async Task Open()
    {
        await shell.Try(Load);
        await LoadGeo();
        try { Take(await shell.Api.Get("core", Json.Default.CoreInfo)); }
        catch (Exception e) when (e is ApiException or NoServiceException or TaskCanceledException) { }
    }

    // ------------------------------------------------------------ geo files

    public ObservableCollection<GeoRow> Geo { get; } = [];
    [ObservableProperty, NotifyPropertyChangedFor(nameof(GeoButton))] bool geoBusy;
    public string GeoButton => GeoBusy ? L.T("Downloading…", "Скачиваются…") : L.GeoUpdate;

    async Task LoadGeo()
    {
        await shell.Try(async () => shell.System = await shell.Api.Get("system", Json.Default.SystemInfo));
        Geo.Clear();
        foreach (var (name, f) in shell.System?.Geo ?? [])
            Geo.Add(new(name, L.T("common", "общий"), $"{Format.Bytes(f.Size)} · {Format.Ago(f.Modified)}"));
        foreach (var f in shell.System?.GeoBrought ?? [])
            Geo.Add(new(f.File, string.Join(", ", f.From ?? []) + " · " + f.Host, f.Size > 0
                ? $"{Format.Bytes(f.Size)} · {Format.Ago(f.Modified)}"
                : L.T("comes when the server is used", "загрузится, когда понадобится")));
    }

    [RelayCommand]
    async Task UpdateGeo()
    {
        if (GeoBusy) return;
        GeoBusy = true;
        // addresses that are typed and not saved yet are meant, too
        var geo = Array.FindAll(Typed, f => f.Key is "geoipUrl" or "geositeUrl");
        var ready = Ready(geo);
        if (ready.Count > 0) await Store(ready);
        // if they were refused, that is said already
        if (Array.TrueForAll(geo, f => !ready.TryGetValue(f.Key, out var v) || Equals(v, f.In(stored!)))) await shell.Try(async () =>
        {
            var changed = global::System.Text.Json.JsonSerializer.Deserialize(await shell.Api.PostLong("geo/update", "{}"), Json.Default.JsonObject);
            shell.Say((bool?)changed?["changed"] == true ? L.T("Geo files updated", "Geo-файлы обновлены") : L.T("The geo files are up to date", "Geo-файлы уже свежие"));
        });
        await LoadGeo();
        GeoBusy = false;
    }

    // ----------------------------------------------------------------- Xray

    public ObservableCollection<CoreChoice> Versions { get; } = [];
    [ObservableProperty, NotifyPropertyChangedFor(nameof(CanSwitch), nameof(IsOther))] CoreChoice? version;
    [ObservableProperty, NotifyPropertyChangedFor(nameof(CanSwitch))] string otherVersion = "";
    [ObservableProperty, NotifyPropertyChangedFor(nameof(CheckText))] bool coreChecking;
    [ObservableProperty] string coreError = "";
    string runs = "";
    public bool IsOther => Version is { V: null };
    string Target => IsOther ? OtherVersion.Trim() : Version?.V?.Version ?? "";
    public string CheckText => CoreChecking ? L.T("Checking…", "Проверяется…") : L.CoreCheck;
    [ObservableProperty, NotifyPropertyChangedFor(nameof(CanSwitch), nameof(CoreButton), nameof(CoreNote))] bool coreBusy;
    [ObservableProperty, NotifyPropertyChangedFor(nameof(CoreNote))] string coreNews = "";
    public string CoreNote => !CoreBusy ? CoreNews : shell.IsRouter
        ? L.T("Downloading and testing; on a router this can take a minute.", "Скачивается и проверяется, на роутере это может занять минуту.")
        : L.T("Downloading and testing.", "Скачивается и проверяется.");
    public bool CanSwitch => !CoreBusy && Target != "" && Target != runs;
    public string CoreButton => CoreBusy ? L.T("Switching…", "Меняется…") : L.CoreSwitch;

    void Take(CoreInfo c)
    {
        Versions.Clear();
        foreach (var v in c.Versions ?? []) Versions.Add(new(v));
        Versions.Add(new(null));
        runs = c.Current ?? "";
        Version = Versions.FirstOrDefault(v => v.V is { Current: true });
        CoreNews = !string.IsNullOrEmpty(c.CheckError) ? L.T("GitHub does not answer: ", "GitHub не отвечает: ") + c.CheckError
            : c.UpdateAvailable ? L.T($"{c.Newest} is out", $"Вышла {c.Newest}") : "";
    }

    [RelayCommand]
    async Task CheckCore()
    {
        if (CoreBusy || CoreChecking) return;
        CoreChecking = true;
        await shell.Try(async () =>
        {
            Take(await shell.Api.Post("core/check", "{}", Json.Default.CoreInfo));
            if (CoreNews == "") shell.Say(L.T("Xray is up to date", "Новее версии нет"));
        });
        CoreChecking = false;
    }

    [RelayCommand]
    async Task SwitchCore()
    {
        if (!CanSwitch) return;
        CoreBusy = true;
        CoreError = "";
        var body = global::System.Text.Json.JsonSerializer.Serialize(new VersionBody(Target), Json.Default.VersionBody);
        await shell.Try(async () =>
        {
            string answer;
            try { answer = await shell.Api.PostLong("core/install", body); }
            catch (ApiException e) { CoreError = e.Message; return; } // it stays under the list: there may be much of it
            Take(global::System.Text.Json.JsonSerializer.Deserialize(answer, Json.Default.CoreInfo)!);
            OtherVersion = "";
            shell.Say("Xray " + runs);
        });
        CoreBusy = false;
        await LoadGeo(); // brings the version for the line at the bottom, too
        OnPropertyChanged(nameof(About));
    }

    // --------------------------------------------------------------- backup

    public string FileTag => shell.IsRouter ? string.Concat(shell.Name.Split(Path.GetInvalidFileNameChars())) + "-" : "";
    public Task<string> Backup() => shell.Api.GetText("backup");

    public void Restore(string text) => shell.Dialog = new ConfirmDialog
    {
        Title = L.T("Restore from this file?", "Восстановить из этого файла?"), AcceptText = L.T("Restore", "Восстановить"), Danger = true,
        Text = shell.IsRouter ? L.T("It replaces all servers, subscriptions and settings of the router. Its HWID stays.",
            "Он заменит все серверы, подписки и настройки роутера. Его HWID останется.")
            : L.T("It replaces all servers, subscriptions and settings. The mode, the kill switch and the HWID of this PC stay.",
            "Он заменит все серверы, подписки и настройки. Режим, kill switch и HWID этого компьютера останутся."),
        Accept = async () =>
        {
            JsonText.Check(text, L.T("The file", "Файл"));
            await shell.Api.PostLong("restore", text);
            Undo();
            await shell.Reload();
            shell.Say(L.T("Restored", "Восстановлено"));
        },
    };
}

public sealed record GeoRow(string File, string From, string State);

/// <summary>A version in the list; without one, the line for typing another.</summary>
public sealed record CoreChoice(CoreVersion? V)
{
    public override string ToString() => V == null ? L.CoreOther + "…" : V.Version
        + (V.Current ? L.T(" · running", " · работает") : V.Local ? L.T(" · downloaded", " · скачана") : "")
        + (V.Prerelease ? L.T(" · pre-release", " · предварительная") : "")
        + (V.Published > 0 ? " · " + Format.Date(V.Published) : "");
}

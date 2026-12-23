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
        if (Dirty) return; // the user is in the middle of something
        Fill(await shell.Api.Get("settings", Json.Default.JsonObject));
    }

    void Fill(JsonObject s)
    {
        stored = s;
        filling = true;
        ProxyPort = (int?)s["proxyPort"];
        DnsPort = (int?)s["dnsPort"];
        Mtu = (int?)s["mtu"];
        TestTimeout = (int?)s["testTimeout"];
        AutoTestMinutes = (int?)s["autoTestMinutes"];
        TestUrl = (string?)s["testUrl"] ?? "";
        UserAgent = (string?)s["userAgent"] ?? "";
        Hwid = (string?)s["hwid"] ?? "";
        DeviceModel = (string?)s["deviceModel"] ?? "";
        DeviceOs = (string?)s["deviceOs"] ?? "";
        OsVersion = (string?)s["osVersion"] ?? "";
        GeoIpUrl = (string?)s["geoipUrl"] ?? "";
        GeoSiteUrl = (string?)s["geositeUrl"] ?? "";
        Dirty = false;
        FillSwitches(s);
        OnPropertyChanged(nameof(About));
        OnPropertyChanged(nameof(Where));
    }

    void FillSwitches(JsonObject s)
    {
        stored = s;
        filling = true;
        Mode = (string?)s["mode"] ?? "tun";
        KillSwitch = (bool?)s["killSwitch"] ?? false;
        DnsEnabled = (bool?)s["dnsEnabled"] ?? false;
        ProxyEnabled = (bool?)s["proxyEnabled"] ?? false;
        AutoTest = (bool?)s["autoTest"] ?? false;
        SendHwid = (bool?)s["sendHwid"] ?? false;
        AccessLog = (bool?)s["accessLog"] ?? false;
        LogLevel = (string?)s["logLevel"] ?? "warning";
        filling = false;
    }

    protected override void OnPropertyChanged(global::System.ComponentModel.PropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (filling || stored == null) return;
        switch (e.PropertyName)
        {
            case nameof(Mode) or nameof(KillSwitch) or nameof(AutoTest) or nameof(SendHwid)
                or nameof(DnsEnabled) or nameof(ProxyEnabled) or nameof(AccessLog) or nameof(LogLevel): // a switch works at once
                _ = Store(false);
                break;
            case nameof(ProxyPort) or nameof(AutoTestMinutes) or nameof(TestUrl) or nameof(UserAgent) or nameof(Hwid)
                or nameof(GeoIpUrl) or nameof(GeoSiteUrl) or nameof(DnsPort) or nameof(Mtu) or nameof(TestTimeout)
                or nameof(DeviceModel) or nameof(DeviceOs) or nameof(OsVersion):
                Dirty = true;
                break;
        }
    }

    [RelayCommand] Task Save() => Store(true);

    [RelayCommand]
    void Undo() { if (stored != null) Fill(stored); }

    /// <summary>A switch is sent alone: what is typed waits for Save.</summary>
    async Task Store(bool typed)
    {
        if (stored == null || Saving) return;
        Saving = true;
        var s = new JsonObject();
        // on top of what is in force now: the routing page saves to the same place
        if (!await shell.Try(async () => s = await shell.Api.Get("settings", Json.Default.JsonObject)))
        {
            Saving = false;
            if (!typed) FillSwitches(stored);
            return;
        }
        if (shell.IsRouter)
        {
            s["dnsEnabled"] = DnsEnabled;
            s["proxyEnabled"] = ProxyEnabled;
        }
        else
        {
            s["mode"] = Mode;
            s["killSwitch"] = KillSwitch;
        }
        s["autoTest"] = AutoTest;
        s["sendHwid"] = SendHwid;
        s["accessLog"] = AccessLog;
        s["logLevel"] = LogLevel;
        if (typed)
        {
            if (shell.IsRouter) s["dnsPort"] = (int)(DnsPort ?? 0);
            s["proxyPort"] = (int)(ProxyPort ?? 0);
            s["mtu"] = (int)(Mtu ?? 0);
            s["testTimeout"] = (int)(TestTimeout ?? 0);
            s["autoTestMinutes"] = (int)(AutoTestMinutes ?? 0);
            s["testUrl"] = TestUrl.Trim();
            s["userAgent"] = UserAgent.Trim();
            s["hwid"] = Hwid.Trim();
            s["deviceModel"] = DeviceModel.Trim();
            s["deviceOs"] = DeviceOs.Trim();
            s["osVersion"] = OsVersion.Trim();
            s["geoipUrl"] = GeoIpUrl.Trim();
            s["geositeUrl"] = GeoSiteUrl.Trim();
        }
        var ok = await shell.Try(() => shell.Api.Put("settings", s, Json.Default.JsonObject));
        Saving = false;
        if (ok && (typed || !Dirty)) Fill(s);
        else if (ok) FillSwitches(s);
        else if (!typed) FillSwitches(stored); // a switch goes back to what is in force
        await shell.Poll();
    }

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
        await shell.Try(async () =>
        {
            var changed = global::System.Text.Json.JsonSerializer.Deserialize(await shell.Api.PostLong("geo/update", "{}"), Json.Default.JsonObject);
            shell.Say((bool?)changed?["changed"] == true ? L.T("Geo files updated", "Geo-файлы обновлены") : L.T("The geo files are up to date", "Geo-файлы уже свежие"));
        });
        await LoadGeo();
        GeoBusy = false;
    }

    // ----------------------------------------------------------------- Xray

    public ObservableCollection<CoreChoice> Versions { get; } = [];
    [ObservableProperty, NotifyPropertyChangedFor(nameof(CanSwitch))] CoreChoice? version;
    [ObservableProperty, NotifyPropertyChangedFor(nameof(CanSwitch), nameof(CoreButton))] bool coreBusy;
    [ObservableProperty] string coreNote = "";
    public bool CanSwitch => !CoreBusy && Version is { V.Current: false };
    public string CoreButton => CoreBusy ? L.T("Switching…", "Меняется…") : L.CoreSwitch;

    void Take(CoreInfo c)
    {
        Versions.Clear();
        foreach (var v in c.Versions ?? []) Versions.Add(new(v));
        Version = Versions.FirstOrDefault(v => v.V.Current);
        CoreNote = !string.IsNullOrEmpty(c.CheckError) ? L.T("GitHub does not answer: ", "GitHub не отвечает: ") + c.CheckError
            : c.UpdateAvailable ? L.T($"{c.Newest} is out", $"Вышла {c.Newest}") : "";
    }

    [RelayCommand]
    async Task CheckCore()
    {
        if (CoreBusy) return;
        await shell.Try(async () =>
        {
            Take(await shell.Api.Post("core/check", "{}", Json.Default.CoreInfo));
            if (CoreNote == "") shell.Say(L.T("Xray is up to date", "Новее версии нет"));
        });
    }

    [RelayCommand]
    async Task SwitchCore()
    {
        if (!CanSwitch) return;
        CoreBusy = true;
        var body = global::System.Text.Json.JsonSerializer.Serialize(new VersionBody(Version!.V.Version), Json.Default.VersionBody);
        await shell.Try(async () =>
        {
            Take(global::System.Text.Json.JsonSerializer.Deserialize(await shell.Api.PostLong("core/install", body), Json.Default.CoreInfo)!);
            shell.Say("Xray " + Version?.V.Version);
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
            Dirty = false;
            await shell.Reload();
            shell.Say(L.T("Restored", "Восстановлено"));
        },
    };
}

public sealed record GeoRow(string File, string From, string State);

public sealed record CoreChoice(CoreVersion V)
{
    public override string ToString() => V.Version
        + (V.Current ? L.T(" · running", " · работает") : V.Local ? L.T(" · downloaded", " · скачана") : "")
        + (V.Prerelease ? L.T(" · pre-release", " · предварительная") : "")
        + (V.Published > 0 ? " · " + Format.Date(V.Published) : "");
}

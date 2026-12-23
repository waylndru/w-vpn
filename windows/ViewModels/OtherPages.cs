using System.Collections.ObjectModel;
using System.Text.Json.Nodes;
using CommunityToolkit.Mvvm.ComponentModel;
using CommunityToolkit.Mvvm.Input;
using WVpn.Core;

namespace WVpn.ViewModels;

public sealed partial class SubscriptionCard(SubscriptionsPage page, Subscription s) : ObservableObject
{
    public Subscription Data => s;
    public string Name => s.Name != "" ? s.Name : new Uri(s.Url).Host;
    public string Facts => string.Join(" · ", new[]
    {
        Format.Servers(s.Servers),
        L.T("updated ", "обновлена ") + Format.Ago(s.LastUpdate),
        s.AutoUpdate ? L.T($"every {s.UpdateEvery} h", $"каждые {s.UpdateEvery} ч") : L.T("by hand", "вручную"),
    });
    public string Expires => s.Expire == 0 ? "" : (Expired ? L.T("ended ", "закончилась ") : L.T("until ", "до ")) + Format.Date(s.Expire);
    public bool Expired => s.Expire != 0 && s.Expire < DateTimeOffset.UtcNow.ToUnixTimeSeconds();
    public bool HasLimit => s.Total > 0;
    public double Used => s.Total > 0 ? Math.Min(100, 100.0 * (s.Upload + s.Download) / s.Total) : 0;
    public string Usage => s.Total > 0
        ? $"{Format.Bytes(s.Upload + s.Download)} / {Format.Bytes(s.Total)}"
        : s.Upload + s.Download > 0 ? L.T("Used: ", "Израсходовано: ") + Format.Bytes(s.Upload + s.Download) : "";
    public string Error => s.LastError ?? "";
    public string Announce => s.Announce ?? "";
    public bool HasSupport => !string.IsNullOrEmpty(s.SupportUrl);
    [ObservableProperty] bool updating;

    [RelayCommand] Task Update() => page.Update(this);
    [RelayCommand] void Edit() => page.Edit(this);
    [RelayCommand] void Delete() => page.Delete(this);
    [RelayCommand] void Support() => Installed.OpenLink(s.SupportUrl);
}

public sealed partial class SubscriptionsPage(Shell shell) : ObservableObject
{
    public Shell Shell => shell;
    public ObservableCollection<SubscriptionCard> Cards { get; } = [];
    [ObservableProperty] bool isEmpty;

    public async Task Load()
    {
        var list = (await shell.Api.Get("subscriptions", Json.Default.SubscriptionList)).Subscriptions;
        Cards.Clear();
        foreach (var s in list) Cards.Add(new SubscriptionCard(this, s));
        IsEmpty = list.Count == 0;
    }

    [RelayCommand] void Add() => shell.Dialog = shell.Servers.NewAdd("");

    public async Task Update(SubscriptionCard c)
    {
        if (c.Updating) return;
        c.Updating = true;
        await shell.Try(async () =>
        {
            var r = await shell.Api.Post($"subscriptions/{c.Data.Id}/refresh", "{}", Json.Default.AddResult);
            shell.Say($"{c.Name}: {Format.Servers(r.Added)}");
        });
        c.Updating = false;
        await shell.Try(async () => { await Load(); await shell.Servers.Load(); });
    }

    public void Edit(SubscriptionCard c)
    {
        SubscriptionDialog d = null!;
        d = new SubscriptionDialog
        {
            Title = L.SubEdit, AcceptText = L.Save, Name = c.Data.Name, Url = c.Data.Url, AutoUpdate = c.Data.AutoUpdate,
            Hours = c.Data.IntervalHours, UserAgent = c.Data.UserAgent ?? "",
            Accept = async () =>
            {
                await shell.Api.Put($"subscriptions/{c.Data.Id}",
                    new SubscriptionBody(d.Name.Trim(), d.Url.Trim(), d.UserAgent, d.AutoUpdate, (int)(d.Hours ?? 0)), Json.Default.SubscriptionBody);
                await Load();
                await shell.Servers.Load();
            },
        };
        shell.Dialog = d;
    }

    public void Delete(SubscriptionCard c) => shell.Dialog = new ConfirmDialog
    {
        Title = L.T("Delete the subscription?", "Удалить подписку?"), AcceptText = L.Delete, Danger = true,
        Text = L.T($"{c.Name} and its servers ({c.Data.Servers}).", $"{c.Name} вместе с её серверами ({c.Data.Servers})."),
        Accept = async () =>
        {
            await shell.Api.Delete($"subscriptions/{c.Data.Id}");
            await Load();
            await shell.Servers.Load();
        },
    };
}

public sealed class LogRow
{
    public string Time { get; }
    public string Text { get; }
    public bool Bad { get; }
    public bool Warn { get; }
    public bool Own { get; }

    public LogRow(LogLine l)
    {
        Time = DateTimeOffset.FromUnixTimeMilliseconds(l.T).LocalDateTime.ToString("HH:mm:ss");
        Text = l.Text;
        Own = Text.StartsWith("[w-vpn] ");
        if (Own) Text = Text[8..];
        // Xray's own date and time: the column on the left has them
        else if (Text.Length > 27 && Text[4] == '/' && Text[19] == '.' && Text[26] == ' ') Text = Text[27..];
        Bad = Text.StartsWith("[Error]");
        Warn = Text.StartsWith("[Warning]");
    }
}

public sealed partial class LogsPage(Shell shell) : ObservableObject
{
    const int Keep = 2000;
    public ObservableCollection<LogRow> Lines { get; } = [];
    [ObservableProperty] string filter = "";
    [ObservableProperty] bool isEmpty = true;
    readonly List<LogRow> all = [];
    long last;
    bool loading;

    partial void OnFilterChanged(string value)
    {
        Lines.Clear();
        foreach (var l in all.Where(Fits)) Lines.Add(l);
        IsEmpty = Lines.Count == 0;
    }

    bool Fits(LogRow l) => Filter == "" || l.Text.Contains(Filter, StringComparison.CurrentCultureIgnoreCase);

    public async Task Load()
    {
        if (loading) return;
        loading = true;
        try
        {
            var got = (await shell.Api.Get($"logs?since={last}", Json.Default.LogList)).Lines ?? [];
            if (got.Count == 0 && last > 0)
            {
                // the service was restarted and counts from one again
                if (((await shell.Api.Get("logs?since=0", Json.Default.LogList)).Lines ?? []) is [.., { N: var n }] && n < last) last = 0;
                return;
            }
            foreach (var l in got)
            {
                last = l.N;
                var row = new LogRow(l);
                all.Add(row);
                if (Fits(row)) Lines.Add(row);
            }
            while (all.Count > Keep)
            {
                if (Lines.Count > 0 && ReferenceEquals(Lines[0], all[0])) Lines.RemoveAt(0);
                all.RemoveAt(0);
            }
            IsEmpty = Lines.Count == 0;
        }
        catch (Exception e) when (e is ApiException or NoServiceException or TaskCanceledException) { }
        finally { loading = false; }
    }

    public string Everything => string.Join(Environment.NewLine, Lines.Select(l => $"{l.Time} {l.Text}"));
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
    [ObservableProperty] bool autoTest;
    [ObservableProperty] decimal? autoTestMinutes = 1;
    [ObservableProperty] string testUrl = "";
    [ObservableProperty] string userAgent = "";
    [ObservableProperty] bool sendHwid;
    [ObservableProperty] string hwid = "";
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
        ? L.T("In this mode it only holds back the programs that use the proxy; the rest go direct anyway.",
              "В этом режиме удержит только программы, которые ходят через прокси: остальные и так идут напрямую.")
        : L.T("While the VPN is on but not working, programs get no internet instead of the direct one. The local network stays.",
              "Пока VPN включён, но не работает, у программ не будет интернета вместо прямого доступа. Локальная сеть останется.");

    public bool StartUp { get => Autostart.On; set { Autostart.On = value; OnPropertyChanged(); } }

    public string About => shell.System is { } s ? $"w-vpn {s.Version} · Xray {s.XrayVersion}" : "";

    public Action? LookChanged { get; set; }
    void Look(Action change) { change(); shell.Prefs.Save(); LookChanged?.Invoke(); }
    public int ThemeIndex
    {
        get => Array.IndexOf(["", "dark", "light"], shell.Prefs.Theme);
        set { if (value >= 0 && value != ThemeIndex) Look(() => shell.Prefs.Theme = new[] { "", "dark", "light" }[value]); }
    }
    public int LanguageIndex
    {
        get => Array.IndexOf(["", "en", "ru"], shell.Prefs.Language);
        set { if (value >= 0 && value != LanguageIndex) Look(() => shell.Prefs.Language = new[] { "", "en", "ru" }[value]); }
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
        Mode = (string?)s["mode"] ?? "tun";
        KillSwitch = (bool?)s["killSwitch"] ?? false;
        ProxyPort = (int?)s["proxyPort"];
        AutoTest = (bool?)s["autoTest"] ?? false;
        AutoTestMinutes = (int?)s["autoTestMinutes"];
        TestUrl = (string?)s["testUrl"] ?? "";
        UserAgent = (string?)s["userAgent"] ?? "";
        SendHwid = (bool?)s["sendHwid"] ?? false;
        Hwid = (string?)s["hwid"] ?? "";
        filling = false;
        Dirty = false;
        OnPropertyChanged(nameof(About));
    }

    protected override void OnPropertyChanged(global::System.ComponentModel.PropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (filling || stored == null) return;
        switch (e.PropertyName)
        {
            case nameof(Mode) or nameof(KillSwitch) or nameof(AutoTest) or nameof(SendHwid): // a switch works at once
                _ = Store();
                break;
            case nameof(ProxyPort) or nameof(AutoTestMinutes) or nameof(TestUrl) or nameof(UserAgent) or nameof(Hwid):
                Dirty = true;
                break;
        }
    }

    [RelayCommand] Task Save() => Store();

    [RelayCommand]
    void Undo() { if (stored != null) Fill(stored); }

    async Task Store()
    {
        if (stored == null || Saving) return;
        Saving = true;
        var s = (JsonObject)stored.DeepClone();
        s["mode"] = Mode;
        s["killSwitch"] = KillSwitch;
        s["proxyPort"] = (int)(ProxyPort ?? 0);
        s["autoTest"] = AutoTest;
        s["autoTestMinutes"] = (int)(AutoTestMinutes ?? 0);
        s["testUrl"] = TestUrl.Trim();
        s["userAgent"] = UserAgent.Trim();
        s["sendHwid"] = SendHwid;
        s["hwid"] = Hwid.Trim();
        var ok = await shell.Try(() => shell.Api.Put("settings", s, Json.Default.JsonObject));
        Saving = false;
        if (ok) Fill(s);
        else if (!Dirty) Fill(stored); // a switch goes back to what is in force
        await shell.Poll();
    }

    [RelayCommand]
    Task OpenWeb() => shell.Try(async () =>
        Installed.OpenLink((string?)(await shell.Api.Post("web-link", "{}", Json.Default.JsonObject))["url"]));
}

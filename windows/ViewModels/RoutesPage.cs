using System.Text.Json.Nodes;
using CommunityToolkit.Mvvm.ComponentModel;
using CommunityToolkit.Mvvm.Input;
using WVpn.Core;

namespace WVpn.ViewModels;

/// <summary>Routing and DNS of the servers added by a link; JSON servers bring their own.</summary>
public sealed partial class RoutesPage(Shell shell) : ObservableObject
{
    const string Private = """{"type":"field","ip":["geoip:private"],"outboundTag":"direct"}""";
    const string PrivateSites = """{"type":"field","domain":["geosite:private"],"outboundTag":"direct"}""";

    // the same as in the web interface
    static readonly string[] Presets =
    [
        $$"""{"domainStrategy":"IPIfNonMatch","rules":[{{Private}},{{PrivateSites}}]}""",
        $$"""{"domainStrategy":"IPIfNonMatch","rules":[{{Private}},{{PrivateSites}},{"type":"field","protocol":["bittorrent"],"outboundTag":"direct"},{"type":"field","domain":["geosite:category-ru","geosite:ru-available-only-inside","regexp:.*\\.ru$","regexp:.*\\.xn--p1ai$"],"outboundTag":"direct"},{"type":"field","ip":["geoip:ru"],"outboundTag":"direct"}]}""",
        $$"""{"domainStrategy":"IPIfNonMatch","rules":[{{Private}},{"type":"field","domain":["geosite:ru-blocked"],"outboundTag":"proxy"},{"type":"field","ip":["geoip:ru-blocked"],"outboundTag":"proxy"},{"type":"field","network":"tcp,udp","outboundTag":"direct"}]}""",
    ];
    const int Own = 3;

    public string DnsHint => shell.IsRouter
        ? L.T("The Xray \"dns\" object: how names are found for the rules and, if the DNS server is on in Settings, for the local network.", "Объект dns из Xray: как определяются адреса для правил и, если в настройках включён DNS-сервер, для локальной сети.")
        : L.T("The Xray \"dns\" object: how names are found for the rules.", "Объект dns из Xray: как определяются адреса для правил.");

    string savedRules = "", savedDns = "";
    int savedChoice;
    bool filling;

    [ObservableProperty, NotifyPropertyChangedFor(nameof(IsAll), nameof(IsRussia), nameof(IsBlocked), nameof(IsOwn), nameof(Hint))] int choice;
    [ObservableProperty, NotifyPropertyChangedFor(nameof(Dirty))] string rules = "";
    [ObservableProperty, NotifyPropertyChangedFor(nameof(Dirty))] string dns = "";
    [ObservableProperty] bool saving;

    public bool Dirty => Rules != savedRules || Dns != savedDns;
    public bool IsAll { get => Choice == 0; set { if (value) Choice = 0; } }
    public bool IsRussia { get => Choice == 1; set { if (value) Choice = 1; } }
    public bool IsBlocked { get => Choice == 2; set { if (value) Choice = 2; } }
    public bool IsOwn { get => Choice == Own; set { if (value) Choice = Own; } }
    public string Hint => Choice switch
    {
        0 => L.T("Only the local network stays direct.", "Напрямую остаётся только локальная сеть."),
        1 => L.T("Russian sites and addresses and torrents go past the VPN.", "Российские сайты и адреса, а также торренты идут мимо VPN."),
        2 => L.T("Sites blocked in Russia go through the VPN, the rest direct.", "Через VPN идут сайты, заблокированные в России, остальное напрямую."),
        _ => L.RulesHint,
    };

    public async Task Load()
    {
        if (Dirty) return; // the user is in the middle of something
        Fill(await shell.Api.Get("settings", Json.Default.JsonObject));
    }

    static string Text(JsonNode? n) => n == null ? "{}" : JsonText.Pretty(n.ToJsonString(Plain));
    // letters as they are, not as codes
    static readonly global::System.Text.Json.JsonSerializerOptions Plain = new(Json.Default.Options)
    {
        Encoder = global::System.Text.Encodings.Web.JavaScriptEncoder.UnsafeRelaxedJsonEscaping,
    };

    void Fill(JsonObject s)
    {
        filling = true;
        savedRules = Text(s["linkRouting"]);
        savedDns = Text(s["linkDns"]);
        var i = Array.FindIndex(Presets, p => JsonNode.DeepEquals(JsonNode.Parse(p), s["linkRouting"]));
        savedChoice = i < 0 ? Own : i;
        // "own" stays open over rules that happen to be a ready-made set
        if (Choice != Own || Rules != savedRules) Choice = savedChoice;
        (Rules, Dns) = (savedRules, savedDns);
        filling = false;
        OnPropertyChanged(nameof(Dirty));
    }

    partial void OnChoiceChanged(int value)
    {
        if (filling || value == Own) return;
        Rules = JsonText.Pretty(Presets[value]);
        _ = Store(false); // a choice works at once
    }

    [RelayCommand] Task Save() => Store(true);

    [RelayCommand]
    void Undo() => (Rules, Dns) = (savedRules, savedDns);

    async Task Store(bool withDns)
    {
        if (Saving) return;
        Saving = true;
        var ok = await shell.Try(async () =>
        {
            JsonText.Check(Rules, L.Routes);
            if (withDns) JsonText.Check(Dns, "DNS");
            var s = await shell.Api.Get("settings", Json.Default.JsonObject);
            s["linkRouting"] = JsonNode.Parse(Rules);
            if (withDns) s["linkDns"] = JsonNode.Parse(Dns);
            await shell.Api.Put("settings", s, Json.Default.JsonObject);
            var dns = Dns;
            Fill(s);
            if (!withDns) Dns = dns; // not saved yet, still being written
            shell.Say(L.T("Saved", "Сохранено"));
        });
        if (!ok && !withDns)
        {
            filling = true;
            (Rules, Choice) = (savedRules, savedChoice);
            filling = false;
        }
        Saving = false;
        await shell.Poll();
    }
}

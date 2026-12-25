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
    int changes; // saves begun: an answer from before one is out of date
    string? waitingRules, waitingDns; // to be saved next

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
        if (Dirty || Saving) return; // the user is in the middle of something
        var n = changes;
        var s = await shell.Api.Get("settings", Json.Default.JsonObject);
        if (n == changes) Fill(s);
    }

    static string Text(JsonNode? n) => n == null ? "{}" : JsonText.Pretty(n.ToJsonString(Plain));
    // letters as they are, not as codes
    static readonly global::System.Text.Json.JsonSerializerOptions Plain = new(Json.Default.Options)
    {
        Encoder = global::System.Text.Encodings.Web.JavaScriptEncoder.UnsafeRelaxedJsonEscaping,
    };

    /// <summary>These settings are in force now. What was typed or chosen after this was sent, or was not sent, stays.</summary>
    void Fill(JsonObject s, string? sentRules = null, string? sentDns = null)
    {
        var (keepRules, keepDns) = (Rules != (sentRules ?? savedRules), Dns != (sentDns ?? savedDns));
        filling = true;
        savedRules = Text(s["linkRouting"]);
        savedDns = Text(s["linkDns"]);
        var i = Array.FindIndex(Presets, p => JsonNode.DeepEquals(JsonNode.Parse(p), s["linkRouting"]));
        savedChoice = i < 0 ? Own : i;
        // "own" stays open over rules that happen to be a ready-made set
        if (!keepRules && (Choice != Own || Rules != savedRules)) Choice = savedChoice;
        if (!keepRules) Rules = savedRules;
        if (!keepDns) Dns = savedDns;
        filling = false;
        OnPropertyChanged(nameof(Dirty));
    }

    partial void OnChoiceChanged(int value)
    {
        if (filling || value == Own) return;
        Rules = JsonText.Pretty(Presets[value]);
        _ = Store(Rules, null); // a choice works at once
    }

    [RelayCommand] Task Save() => Store(Rules, Dns);

    [RelayCommand]
    void Undo()
    {
        if (Choice == Own || !Saving) Back(); // a choice on its way is not waiting for Save
        Dns = savedDns;
    }

    /// <summary>The rules that are in force again, and the choice that goes with them; "own" stays open.</summary>
    void Back()
    {
        filling = true;
        if (Choice != Own) Choice = savedChoice;
        Rules = savedRules;
        filling = false;
    }

    /// <summary>Saves these texts; after the save that is running, if there is one.</summary>
    Task Store(string rules, string? dns)
    {
        waitingRules = rules;
        waitingDns = dns ?? waitingDns;
        return Saving ? Task.CompletedTask : Send();
    }

    async Task Send()
    {
        Saving = true;
        while (waitingRules is { } rules)
        {
            var dns = waitingDns;
            (waitingRules, waitingDns) = (null, null);
            changes++;
            var ok = await shell.Try(async () =>
            {
                JsonText.Check(rules, L.Routes);
                if (dns != null) JsonText.Check(dns, "DNS");
                var s = await shell.ChangeSettings(all =>
                {
                    all["linkRouting"] = JsonNode.Parse(rules);
                    if (dns != null) all["linkDns"] = JsonNode.Parse(dns);
                });
                Fill(s, rules, dns);
                shell.Say(L.T("Saved", "Сохранено"));
            });
            // a refused choice goes back, unless there is a newer one; what is typed stays
            if (!ok && dns == null && Rules == rules && waitingRules == null) Back();
        }
        Saving = false;
        await shell.Poll();
    }
}

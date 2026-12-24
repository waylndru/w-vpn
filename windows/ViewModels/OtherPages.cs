using System.Collections.ObjectModel;
using System.Globalization;
using System.Text.RegularExpressions;
using CommunityToolkit.Mvvm.ComponentModel;
using CommunityToolkit.Mvvm.Input;
using WVpn.Core;

namespace WVpn.ViewModels;

public sealed partial class SubscriptionCard(SubscriptionsPage page, Subscription s) : ObservableObject
{
    public Subscription Data => s;
    public string Name => s.Title;
    public string Facts => string.Join(" · ", new[]
    {
        Format.Servers(s.Servers),
        L.T("updated ", "обновлена ") + Format.Ago(s.LastUpdate),
        s.AutoUpdate ? L.T($"every {s.UpdateEvery} h", $"каждые {s.UpdateEvery} ч") : L.T("by hand", "вручную"),
        s.UserAgent,
    }.Where(x => !string.IsNullOrEmpty(x)));
    public string Expires => s.Expire == 0 ? "" : (Expired ? L.T("ended ", "закончилась ") : L.T("until ", "до ")) + Format.Date(s.Expire);
    public bool Expired => s.Expire != 0 && s.Expire < DateTimeOffset.UtcNow.ToUnixTimeSeconds();
    public bool HasLimit => s.Total > 0;
    public double Used => s.Total > 0 ? Math.Min(100, 100.0 * (s.Upload + s.Download) / s.Total) : 0;
    public string Usage => s.Total > 0
        ? $"{Format.Bytes(s.Upload + s.Download)} / {Format.Bytes(s.Total)}"
        : s.Upload + s.Download > 0 ? L.T("Used: ", "Израсходовано: ") + Format.Bytes(s.Upload + s.Download) : "";
    public bool HasFacts => Usage != "" || Expires != "";
    public string Error => s.LastError ?? "";
    public string Announce => s.Announce ?? "";
    public bool HasSupport => !string.IsNullOrEmpty(s.SupportUrl);
    public bool HasWebPage => !string.IsNullOrEmpty(s.WebPageUrl);
    [ObservableProperty, NotifyPropertyChangedFor(nameof(UpdateText))] bool updating;
    public string UpdateText => Updating ? L.T("Updating…", "Обновляется…") : L.Update;

    [RelayCommand] Task Update() => page.Update(this);
    [RelayCommand] void Edit() => page.Edit(this);
    [RelayCommand] void Delete() => page.Delete(this);
    [RelayCommand] void Support() => Installed.OpenLink(s.SupportUrl);
    [RelayCommand] void WebPage() => Installed.OpenLink(s.WebPageUrl);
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
                    new SubscriptionBody(d.Name.Trim(), d.Url.Trim(), d.UserAgent.Trim(), d.AutoUpdate, (int)(d.Hours ?? 0)), Json.Default.SubscriptionBody);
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

/// <summary>A line of the log in columns, as web/src/pages/Logs.svelte splits it.</summary>
public sealed partial class LogRow
{
    public string Raw { get; }
    public string Time { get; }
    /// <summary>How bad it is: "Info", "Warning" and the like, or who says it.</summary>
    public string Tag { get; } = "";
    public string Module { get; } = "";
    public string Text { get; }
    public bool Bad { get; }
    public bool Warn { get; }
    public bool Debug { get; }
    public bool Own { get; }

    // "2026/12/18 11:58:55.259 [Info] [3344656998] app/dns: message"; the column on the left has the time
    [GeneratedRegex(@"^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d(?:\.\d+)? \[(\w+)\] (?:\[(\d+)\] )?(?:([\w./-]+): )?([\s\S]*)$")]
    private static partial Regex Xray();
    [GeneratedRegex("failed|error|cannot|can't", RegexOptions.IgnoreCase)]
    private static partial Regex OwnTrouble();
    [GeneratedRegex(@"\berror\b|failed|rejected", RegexOptions.IgnoreCase)]
    private static partial Regex Trouble();

    public LogRow(LogLine l)
    {
        Raw = Text = l.Text;
        Time = DateTimeOffset.FromUnixTimeMilliseconds(l.T).LocalDateTime.ToString("HH:mm:ss", CultureInfo.InvariantCulture);
        if (Raw.StartsWith("[w-vpn] ", StringComparison.Ordinal))
        {
            (Tag, Text) = ("w-vpn", Raw[8..]);
            Bad = OwnTrouble().IsMatch(Text);
            Own = !Bad;
        }
        else if (Xray().Match(Raw) is { Success: true } m)
        {
            Tag = m.Groups[1].Value.ToLowerInvariant();
            (Bad, Warn, Debug) = (Tag == "error", Tag == "warning", Tag == "debug");
            var conn = m.Groups[2].Value;
            Module = m.Groups[3].Value;
            if (Module != "") Module += (conn == "" ? "" : " #" + conn[Math.Max(0, conn.Length - 4)..]) + "  ";
            Text = m.Groups[4].Value;
        }
        else Bad = Trouble().IsMatch(Raw);
    }
}

public sealed partial class LogsPage(Shell shell) : ObservableObject
{
    const int Keep = 3000;
    public Shell Shell => shell;
    public ObservableCollection<LogRow> Lines { get; } = [];
    [ObservableProperty] string filter = "";
    [ObservableProperty] bool isEmpty = true;
    [ObservableProperty, NotifyPropertyChangedFor(nameof(PauseText))] bool paused;
    public string PauseText => Paused ? L.LogResume : L.LogPause;
    readonly List<LogRow> all = [];
    LogLine? last;
    bool loading;

    partial void OnFilterChanged(string value)
    {
        Lines.Clear();
        foreach (var l in all.Where(Fits)) Lines.Add(l);
        IsEmpty = Lines.Count == 0;
    }

    bool Fits(LogRow l) => Filter == "" || l.Raw.Contains(Filter, StringComparison.CurrentCultureIgnoreCase);

    [RelayCommand]
    async Task Pause()
    {
        Paused = !Paused;
        await Load();
    }

    /// <summary>Takes away what is here; new lines still come.</summary>
    [RelayCommand]
    void Clear()
    {
        all.Clear();
        Lines.Clear();
        IsEmpty = true;
    }

    public async Task Load()
    {
        if (loading || Paused) return;
        loading = true;
        try
        {
            // from the last known line on. If it is another one now, or gone, the service was restarted and counts from one again
            var got = await Since(last == null ? 0 : last.N - 1);
            if (last != null && (got.Count == 0 || got[0].N == last.N && got[0].T != last.T)) got = await Since(0);
            else if (last != null && got[0].N == last.N) got.RemoveAt(0);
            if (Paused) return;
            foreach (var l in got)
            {
                last = l;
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

    async Task<List<LogLine>> Since(long n) => (await shell.Api.Get($"logs?since={n}", Json.Default.LogList)).Lines ?? [];

    public string Everything => string.Join(Environment.NewLine, Lines.Select(l => $"{l.Time} {l.Raw}"));
}

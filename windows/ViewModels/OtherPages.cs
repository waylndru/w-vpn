using System.Collections.ObjectModel;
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

using System.Collections.ObjectModel;
using CommunityToolkit.Mvvm.ComponentModel;
using CommunityToolkit.Mvvm.Input;
using WVpn.Core;

namespace WVpn.ViewModels;

/// <summary>A line of the server list: a subscription's header or a server.</summary>
public abstract partial class Row : ObservableObject;

public sealed partial class GroupRow(ServersPage page, string id) : Row
{
    public string Id => id;
    public override string ToString() => Name; // for a screen reader
    [ObservableProperty] string name = "";
    [ObservableProperty] int count;
    [ObservableProperty] bool closed;
    [ObservableProperty] bool testing;
    [ObservableProperty] bool updating;
    public bool IsSubscription => id != "";
    [ObservableProperty] string usage = "", until = "", updated = "", announce = "", problem = "";
    [ObservableProperty] bool ended;
    public bool HasProblem => Problem != "";
    partial void OnProblemChanged(string value) => OnPropertyChanged(nameof(HasProblem));

    public void Take(Subscription? s)
    {
        if (s == null) return;
        Usage = s.Total > 0 ? $"{Format.Bytes(s.Upload + s.Download)} / {Format.Bytes(s.Total)}" : "";
        (Until, Ended) = Format.Expiry(s.Expire);
        Problem = s.LastError ?? "";
        Updated = HasProblem ? "" : Format.Ago(s.LastUpdate);
        Announce = s.Announce ?? "";
    }

    /// <summary>While it opens or closes: how far it is open, and how many of its rows take part.</summary>
    public double Open { get; set; } = 1;
    public int Moving { get; set; }
    public int Turn { get; set; }
    public EmptyRow Nothing { get; } = new();
    partial void OnClosedChanged(bool value) => page.Fold(this);
    [RelayCommand] void Fold() => Closed = !Closed;
    [RelayCommand] Task Test() => page.Test(page.Shown(id));
    [RelayCommand] Task Update() => page.Update(this);
}

/// <summary>Stands where the servers of an empty subscription would be, and says why there are none.</summary>
public sealed partial class EmptyRow : Row
{
    [ObservableProperty] string text = "";
}

public sealed partial class ServerRow(ServersPage page, string id) : Row
{
    public string Id => id;
    public string SubId { get; set; } = "";
    public string? Link { get; private set; }
    [ObservableProperty] string name = "";
    [ObservableProperty] string details = "";
    [ObservableProperty] string? address;
    [ObservableProperty] bool isSelected;
    [ObservableProperty] bool isLive;
    [ObservableProperty] bool testing;
    [ObservableProperty, NotifyPropertyChangedFor(nameof(DelayText), nameof(Good), nameof(Fair), nameof(Bad))] int delay;
    [ObservableProperty, NotifyPropertyChangedFor(nameof(HistoryText))] IReadOnlyList<int> history = [];
    public string? HistoryText
    {
        get
        {
            if (History.Count < 2) return null;
            var (n, ok) = (History.Count, History.Where(d => d > 0).ToList());
            var avg = ok.Count > 0 ? (int)Math.Round(ok.Average()) : 0;
            return L.T($"Last tests: {n}, answered: {ok.Count}", $"Последних проверок: {n}, с ответом: {ok.Count}")
                + (avg > 0 ? L.T($", {avg} ms on average", $", в среднем {avg} мс") : "");
        }
    }

    /// <summary>The height the row may take: less than its own while its group opens or closes.</summary>
    [ObservableProperty] double room = double.PositiveInfinity;

    public string DelayText => Delay switch { 0 => "—", < 0 => L.T("no answer", "нет ответа"), _ => $"{Delay} {L.T("ms", "мс")}" };
    public bool Good => Delay is > 0 and < 300;
    public bool Fair => Delay is >= 300 and < 800;
    public bool Bad => Delay is < 0 or >= 800;
    public bool HasLink => !string.IsNullOrEmpty(Link);

    public void Take(Server s)
    {
        (Name, SubId, Link, Testing, Delay) = (s.Name.Trim(), s.SubId ?? "", s.Link, s.Testing, s.Delay);
        Details = string.Join(" · ", new[] { s.Protocol, s.Transport, s.Security }.Where(x => x is not (null or "" or "none")).Distinct());
        Address = s.Address is { Length: > 0 } a ? s.Port > 0 ? $"{a}:{s.Port}" : a : null;
        if (!History.SequenceEqual(s.History ?? [])) History = s.History ?? [];
    }

    public bool Fits(string q) => Name.Contains(q, StringComparison.CurrentCultureIgnoreCase) || Details.Contains(q, StringComparison.OrdinalIgnoreCase)
        || Address?.Contains(q, StringComparison.OrdinalIgnoreCase) == true;

    [RelayCommand] Task Test() => page.Test([this]);
    [RelayCommand] void Rename() => page.Rename(this);
    [RelayCommand] void Delete() => page.Delete(this);
    [RelayCommand] Task Config() => page.EditConfig(this);
}

public sealed partial class ServersPage(Shell shell) : ObservableObject
{
    public Shell Shell => shell;
    /// <summary>What the list shows; changed in place, so it neither flickers nor loses its scroll position.</summary>
    public ObservableCollection<Row> Rows { get; } = [];
    [ObservableProperty] string search = "";
    [ObservableProperty] string selectedId = "";
    [ObservableProperty] bool isEmpty;
    [ObservableProperty] bool hasServers;
    [ObservableProperty] bool nothingFound;

    List<ServerRow> all = [];
    readonly Dictionary<string, GroupRow> groups = [];
    List<(string Id, string Name)> order = [];
    Dictionary<string, Subscription> subs = [];

    partial void OnSearchChanged(string value) => Arrange();

    public void Tick(int n)
    {
        // while a test runs every second; else now and then, for background tests
        if (all.Any(s => s.Testing) || n % 8 == 0) _ = Quietly();
    }

    async Task Quietly()
    {
        try { await Load(); } catch (Exception e) when (e is ApiException or NoServiceException or TaskCanceledException) { }
    }

    bool loading;
    /// <summary>False until the first list is here: an empty block would be a strip of glass.</summary>
    [ObservableProperty] bool loaded;

    public async Task Load()
    {
        if (loading) return;
        loading = true;
        try
        {
            var asked = shell.Presses;
            var list = await shell.Api.Get("servers", Json.Default.ServerList);
            var subs = await shell.Api.Get("subscriptions", Json.Default.SubscriptionList);
            var known = all.ToDictionary(s => s.Id);
            all = list.Servers.ConvertAll(s =>
            {
                var row = known.GetValueOrDefault(s.Id) ?? new ServerRow(this, s.Id);
                row.Take(s);
                return row;
            });
            order = subs.Subscriptions.ConvertAll(s => (s.Id, s.Title));
            this.subs = subs.Subscriptions.ToDictionary(s => s.Id);
            order.Add(("", L.T("Added by hand", "Добавлены вручную")));
            // an answer from before a choice, or from while it is being saved, may still name the old server
            if (shell.IsFresh(asked)) Mark(list.SelectedId, shell.IsOn);
            else Mark(SelectedId, all.Any(s => s.IsLive));
            Arrange();
            Loaded = true;
        }
        finally { loading = false; }
    }

    public void Mark(string? selected, bool live)
    {
        foreach (var s in all)
        {
            s.IsSelected = s.Id == selected;
            s.IsLive = s.IsSelected && live;
        }
        SelectedId = selected ?? "";
    }

    /// <summary>The view's clock: calls back with the time gone in ms until it gets false. Without one nothing moves.</summary>
    public Action<Func<double, bool>>? Clock { get; set; }
    /// <summary>Eases a part of the way, 0 to 1.</summary>
    public Func<double, double> Ease { get; set; } = t => t;
    /// <summary>How high a row is on the screen.</summary>
    public Func<double> RowHeight { get; set; } = () => 54;

    // the rows below the edge of the group are cut off, as if a curtain went over the list; those far below take no part
    internal void Fold(GroupRow g)
    {
        var turn = ++g.Turn;
        var rows = Of(g.Id).Take(24).ToList();
        if (Clock == null || Search.Trim() != "" || rows.Count == 0) { g.Moving = 0; g.Open = g.Closed ? 0 : 1; Rest(rows); return; }
        var row = RowHeight();
        var (from, to) = (g.Open, g.Closed ? 0.0 : 1.0);
        g.Moving = rows.Count;
        var time = Math.Max(1, 320 * Math.Abs(to - from)); // turned back halfway, it has only half the way
        void Step(double open)
        {
            g.Open = open;
            var edge = open * rows.Count * row;
            for (var i = 0; i < rows.Count; i++) rows[i].Room = Math.Clamp(edge - i * row, 0, row);
        }
        Step(from);
        Arrange();
        Clock(t =>
        {
            if (turn != g.Turn) return false;
            Step(from + (to - from) * Ease(Math.Min(1, t / time)));
            if (t < time) return true;
            g.Moving = 0;
            Rest(rows);
            return false;
        });
    }

    void Rest(List<ServerRow> rows)
    {
        Arrange(); // first: closed rows leave before they get their height back
        foreach (var r in rows) r.Room = double.PositiveInfinity;
    }

    public List<ServerRow> Of(string group) => all.FindAll(s => s.SubId == group);
    /// <summary>Those of a group that the search leaves.</summary>
    public List<ServerRow> Shown(string group) => Search.Trim() is { Length: > 0 } q ? Of(group).FindAll(s => s.Fits(q)) : Of(group);

    public void Arrange()
    {
        var q = Search.Trim();
        var want = new List<Row>();
        foreach (var (id, name) in order)
        {
            var shown = Shown(id);
            // a subscription without servers has its line too: that is where its error and its update button are
            if (shown.Count == 0 && (id == "" || q != "")) continue;
            if (!groups.TryGetValue(id, out var g)) groups[id] = g = new GroupRow(this, id);
            (g.Name, g.Count, g.Testing) = (name, shown.Count, shown.Any(s => s.Testing));
            want.Add(g);
            g.Take(subs.GetValueOrDefault(id));
            if (shown.Count == 0)
            {
                g.Nothing.Text = g.HasProblem ? g.Problem : Format.Servers(0);
                if (!g.Closed) want.Add(g.Nothing);
            }
            else if (g.Moving > 0 && q == "") want.AddRange(shown.Take(g.Moving));
            else if (!g.Closed || q != "") want.AddRange(shown);
        }
        for (var i = 0; i < want.Count; i++)
        {
            if (i < Rows.Count && ReferenceEquals(Rows[i], want[i])) continue;
            var at = Rows.IndexOf(want[i]);
            if (at > i) Rows.Move(at, i);
            else Rows.Insert(i, want[i]);
        }
        while (Rows.Count > want.Count) Rows.RemoveAt(Rows.Count - 1);
        HasServers = all.Count > 0;
        IsEmpty = !HasServers && subs.Count == 0;
        NothingFound = !IsEmpty && want.Count == 0;
    }

    public async Task Test(List<ServerRow> which)
    {
        if (which.Count == 0) return;
        if (await shell.Try(() => shell.Api.Post("test", new IdsBody(which.ConvertAll(s => s.Id)), Json.Default.IdsBody)))
            await Quietly();
    }

    public async Task Update(GroupRow g)
    {
        if (g.Updating) return;
        g.Updating = true;
        await shell.Try(async () =>
        {
            var r = await shell.Api.Post($"subscriptions/{g.Id}/refresh", "{}", Json.Default.AddResult);
            shell.Say($"{g.Name}: {Format.Servers(r.Added)}");
        });
        g.Updating = false;
        await Quietly();
    }

    [RelayCommand] Task TestAll() => Test(all);

    [RelayCommand]
    void Add() => shell.Dialog = NewAdd("");

    public Dialog NewAdd(string text)
    {
        AddDialog d = null!;
        d = new AddDialog
        {
            Title = L.AddTitle,
            AcceptText = L.Add,
            Text = text,
            Accept = async () =>
            {
                if (d.Text.Trim() == "") throw new ApiException(L.T("Paste something first", "Сначала вставьте адрес или ссылку"));
                var body = global::System.Text.Json.JsonSerializer.Serialize(new ImportBody(d.Text, d.Name.Trim()), Json.Default.ImportBody);
                var r = await shell.Api.Post("import", body, Json.Default.AddResult);
                await Quietly();
                await shell.Subscriptions.Load();
                if (string.IsNullOrEmpty(r.Error)) shell.Say(L.T("Added: ", "Добавлено: ") + Format.Servers(r.Added));
                else shell.Say(L.T("Added, but it could not be loaded: ", "Добавлена, но не загрузилась: ") + r.Error, true);
                if (r.Errors is [var first, ..]) shell.Say($"{L.T("Skipped", "Пропущено")}: {r.Errors.Count}. {first}", true);
            },
        };
        return d;
    }

    public void Rename(ServerRow s)
    {
        NameDialog d = null!;
        d = new NameDialog
        {
            Title = L.Rename, AcceptText = L.Save, Name = s.Name,
            Accept = async () =>
            {
                var name = d.Name.Trim();
                // a subscription's server gets the panel's name back; one added by hand has no other
                if (name == "" && s.SubId == "") throw new ApiException(L.T("Enter a name", "Введите название"));
                await shell.Api.Put($"servers/{s.Id}", new RenameBody(name), Json.Default.RenameBody);
                await Quietly();
            },
        };
        shell.Dialog = d;
    }

    public Task EditConfig(ServerRow s) => shell.Try(async () =>
    {
        var before = JsonText.Pretty((await shell.Api.Get($"servers/{s.Id}/config", Json.Default.ServerConfig)).Json.GetRawText());
        JsonDialog d = null!;
        d = new JsonDialog
        {
            Title = s.Name, AcceptText = L.Save, Text = before, Width = 700,
            Accept = async () =>
            {
                if (d.Text == before) return;
                JsonText.Check(d.Text);
                await shell.Api.PutText($"servers/{s.Id}", $$"""{"json":{{d.Text}}}""");
                shell.Say(L.T("Saved", "Сохранено"));
                await Quietly();
                await shell.Poll();
            },
        };
        shell.Dialog = d;
    });

    public void Delete(ServerRow s) => shell.Dialog = new ConfirmDialog
    {
        Title = L.T("Delete the server?", "Удалить сервер?"), AcceptText = L.Delete, Danger = true,
        Text = s.SubId == "" ? s.Name : L.T($"{s.Name}. The next update of its subscription brings it back.",
            $"{s.Name}. Следующее обновление подписки вернёт его."),
        Accept = async () =>
        {
            await shell.Api.Delete($"servers/{s.Id}");
            await Quietly();
        },
    };
}

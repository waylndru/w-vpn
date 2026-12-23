using System.Collections.ObjectModel;
using CommunityToolkit.Mvvm.ComponentModel;
using WVpn.Core;

namespace WVpn.ViewModels;

/// <summary>A server a balancer chooses from.</summary>
public sealed partial class Node(string tag) : ObservableObject
{
    public string Tag { get; } = tag;
    public override string ToString() => Name;
    [ObservableProperty] string name = tag;
    [ObservableProperty] string value = "";
    [ObservableProperty] string hint = "";
    [ObservableProperty] bool active, up, down, waiting;
    public int Delay { get; set; }
}

/// <summary>
/// As BalancerHealth.svelte: the servers by name, the observatory's delay for each, and the one the balancer picks now, as
/// Xray itself reports it. The picked one leads; when the pick changes, the rows trade places.
/// </summary>
public sealed partial class Balancer : ObservableObject
{
    public ObservableCollection<Node> Nodes { get; } = [];
    [ObservableProperty] bool isShown;
    [ObservableProperty] string summary = "";

    public void Show(Status st, bool on)
    {
        IsShown = on && st.Balancer is { Count: > 0 };
        if (!IsShown) return; // it closes with what it showed
        var health = st.Traffic?.Observatory ?? [];
        var known = Nodes.ToDictionary(n => n.Tag);
        var list = st.Balancer!.DistinctBy(b => b.Tag).Select(b =>
        {
            var n = known.GetValueOrDefault(b.Tag) ?? new Node(b.Tag);
            var h = health.GetValueOrDefault(b.Tag);
            n.Name = string.IsNullOrEmpty(b.Name) ? b.Tag : b.Name;
            (n.Waiting, n.Up, n.Down, n.Delay) = (h == null, h is { Alive: true }, h is { Alive: false }, h?.Delay ?? 0);
            n.Active = st.BalancerPick?.Contains(b.Tag) == true;
            var c = st.Traffic?.Outbounds?.GetValueOrDefault(b.Tag);
            n.Value = n.Waiting ? "" : n.Down ? L.T("down", "нет связи") : n.Active ? Format.Speed((c?.DownRate ?? 0) + (c?.UpRate ?? 0)) : $"{n.Delay} {L.T("ms", "мс")}";
            n.Hint = n.Active ? L.T("The balancer sends new connections here", "Новые соединения идут сюда") : n.Down ? L.T("Not reachable", "Недоступен") : n.Name;
            return n;
        }).OrderByDescending(n => n.Active).ThenBy(n => n.Up ? 0 : n.Waiting ? 1 : 2).ThenBy(n => n.Delay).ThenBy(n => n.Name, StringComparer.CurrentCulture).ToList();
        Summary = list.All(n => n.Waiting) ? L.T("checking servers…", "проверяет серверы…")
            : L.T($"{list.Count(n => n.Up)} of {list.Count} reachable", $"доступно {list.Count(n => n.Up)} из {list.Count}");
        for (var i = 0; i < list.Count; i++)
        {
            if (i < Nodes.Count && ReferenceEquals(Nodes[i], list[i])) continue;
            var at = Nodes.IndexOf(list[i]);
            if (at > i) Nodes.Move(at, i);
            else Nodes.Insert(i, list[i]);
        }
        while (Nodes.Count > list.Count) Nodes.RemoveAt(Nodes.Count - 1);
    }
}

using System.Collections.ObjectModel;
using Avalonia.Threading;
using CommunityToolkit.Mvvm.ComponentModel;
using CommunityToolkit.Mvvm.Input;
using WVpn.Core;

namespace WVpn.ViewModels;

public sealed partial class RouterDialog : Dialog
{
    [ObservableProperty] string name = "";
    [ObservableProperty] string address = "";
    [ObservableProperty] string user = "admin";
    [ObservableProperty] string password = "";
    public bool IsNew { get; init; }
}

public sealed partial class PasswordDialog : Dialog
{
    [ObservableProperty] string user = "";
    [ObservableProperty] string password = "";
    [ObservableProperty] string again = "";
    public string Text { get; init; } = "";
}

/// <summary>This PC and the routers: a Shell for each, the window shows one of them.</summary>
public sealed partial class Hub : ObservableObject
{
    public Prefs Prefs { get; }
    public Shell Pc { get; }
    public ObservableCollection<Shell> Devices { get; } = [];
    public ObservableCollection<Toast> Toasts { get; } = [];
    [ObservableProperty] Shell current;

    /// <summary>Whether the window is on the screen. Routers are asked only then.</summary>
    public bool Visible
    {
        get;
        set
        {
            field = value;
            foreach (var d in Devices) d.Visible = value && d == Current;
        }
    }

    // the tests put their own way to a router here
    readonly Func<Router, RouterLink> link;

    public Hub(Api pc, Prefs prefs, Func<Router, RouterLink>? link = null)
    {
        Prefs = prefs;
        this.link = link ?? (r => new RouterLink(r.Address, r.User, r.Password(), r.LastIp));
        current = Pc = new Shell(this, pc);
        Devices.Add(Pc);
        foreach (var r in prefs.Routers) Devices.Add(Make(r));
        prefs.Failed += t => Say(t, true);
        Pc.IsCurrent = true;
    }

    Shell Make(Router r)
    {
        var l = link(r);
        return new Shell(this, new Api(l, r.Address), r, l);
    }

    public void Start()
    {
        foreach (var d in Devices) d.Start();
    }

    public void Open(Shell to)
    {
        if (to == Current) return;
        var was = Current;
        was.Dialog = null;
        was.Visible = was.IsCurrent = false;
        to.IsCurrent = true;
        Current = to;
        to.Visible = Visible;
        to.Shown();
    }

    [RelayCommand]
    void OpenSystem()
    {
        Open(Pc);
        Pc.Page = Page.System;
    }

    public async void Say(string text, bool bad = false)
    {
        var t = new Toast(text, bad);
        Toasts.Add(t);
        if (Toasts.Count(x => !x.Leaving) > 3) Leave(Toasts.First(x => !x.Leaving));
        await Task.Delay(bad ? 7000 : 3000);
        Leave(t);
    }

    async void Leave(Toast t)
    {
        if (t.Leaving) return;
        t.Leaving = true;
        await Task.Delay(220);
        Toasts.Remove(t);
    }

    [RelayCommand]
    public void Add()
    {
        RouterDialog d = null!;
        d = new RouterDialog
        {
            Title = L.RouterAdd, AcceptText = L.Add, IsNew = true,
            Accept = async () =>
            {
                var r = new Router { Id = Guid.NewGuid().ToString("N") };
                await Fill(r, d, d.Password);
                Prefs.Routers.Add(r);
                Prefs.Save();
                var s = Make(r);
                Devices.Add(s);
                s.Start();
                // the next dialog belongs to the new device, this one closes by itself
                Dispatcher.UIThread.Post(() =>
                {
                    Open(s);
                    if (d.Password == "admin") s.ChangePassword(L.T("The router still has the password everyone knows.", "На роутере до сих пор стандартный пароль, который знают все."));
                });
            },
        };
        Current.Dialog = d;
    }

    /// <summary>Checks what the dialog says against the router itself, and only then takes it.</summary>
    async Task Fill(Router r, RouterDialog d, string password)
    {
        var address = Router.Clean(d.Address);
        if (Prefs.Routers.Exists(o => o.Id != r.Id && o.Address == address))
            throw new ApiException(L.T("This router is already in the list", "Этот роутер уже есть в списке"));
        var user = d.User.Trim();
        if (password == "") throw new ApiException(L.T("Enter the password", "Введите пароль"));
        using var l = link(new Router { Address = address, LastIp = address == r.Address ? r.LastIp : "" });
        l.Use(user, password);
        await RouterLink.Check(new Api(l, address));
        r.Name = d.Name.Trim() is { Length: > 0 } n ? n : new Uri(address).Host;
        (r.Address, r.User, r.Secret, r.LastIp) = (address, user, Router.Hide(password), l.Ip);
    }

    public void Edit(Shell s)
    {
        var r = s.Router!;
        RouterDialog d = null!;
        d = new RouterDialog
        {
            Title = L.Router, AcceptText = L.Save, Name = r.Name, Address = r.Address, User = r.User,
            Accept = async () =>
            {
                await Fill(r, d, d.Password != "" ? d.Password : r.Password());
                Prefs.Save();
                var fresh = Make(r);
                fresh.Page = s.Page;
                s.Stop();
                Devices[Devices.IndexOf(s)] = fresh;
                fresh.Start();
                Dispatcher.UIThread.Post(() => Open(fresh));
            },
        };
        s.Dialog = d;
    }

    public void Remove(Shell s) => s.Dialog = new ConfirmDialog
    {
        Title = L.T("Remove the router from the list?", "Убрать роутер из списка?"), AcceptText = L.T("Remove", "Убрать"), Danger = true,
        Text = L.T($"{s.Name}. The router itself goes on working as it is.", $"{s.Name}. Сам роутер продолжит работать как есть."),
        Accept = () =>
        {
            Prefs.Routers.Remove(s.Router!);
            Prefs.Save();
            s.Stop();
            Dispatcher.UIThread.Post(() =>
            {
                Open(Pc);
                Devices.Remove(s);
            });
            return Task.CompletedTask;
        },
    };
}

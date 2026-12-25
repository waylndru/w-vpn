using System.Net;
using System.Text;
using System.Text.Json.Nodes;
using Avalonia.Threading;
using WVpn.Core;
using WVpn.ViewModels;

namespace WVpn.Shots;

/// <summary>What must never go wrong with a router's password: checked each time the pictures are drawn.</summary>
static class RouterChecks
{
    sealed class Box(string password) : HttpMessageHandler
    {
        public string Password = password;
        public int Logins, Session = 1;
        protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage q, CancellationToken ct)
        {
            var body = q.Content == null ? "" : await q.Content.ReadAsStringAsync(ct);
            HttpResponseMessage A(int code, string text = "{}") => new((HttpStatusCode)code) { Content = new StringContent(text, Encoding.UTF8, "application/json") };
            var res = A(200);
            switch (q.RequestUri!.AbsolutePath)
            {
                case "/api/me": return A(200, """{"version":"0.5.1"}""");
                case "/api/login":
                    Logins++;
                    await Task.Delay(20, ct);
                    if (!body.Contains($"\"{Password}\"")) return A(401);
                    break;
                default:
                    if (!q.Headers.TryGetValues("Cookie", out var c) || c.First() != $"wvpn_session={Session}") return A(401);
                    if (q.RequestUri.AbsolutePath != "/api/password") return A(200, body == "" ? """{"enabled":true,"xray":{}}""" : body);
                    Session++;
                    break;
            }
            res.Headers.Add("Set-Cookie", $"wvpn_session={Session}; Path=/; HttpOnly");
            return res;
        }
    }

    static void Is(bool ok, string what) { if (!ok) throw new Exception("router check failed: " + what); }

    static bool Throws<E>(Action a) where E : Exception
    {
        try { a(); return false; } catch (E) { return true; }
    }

    public static void All() => Task.Run(Run).GetAwaiter().GetResult();

    static async Task Run()
    {
        foreach (var (typed, want) in new[] { ("192.168.88.5", "http://192.168.88.5:8080"), (" 10.0.0.1:81/x ", "http://10.0.0.1:81"),
            ("http://172.31.0.1/", "http://172.31.0.1:80"), ("router.lan", "http://router.lan:8080"), ("172.16.0.1:80", "http://172.16.0.1:80") })
            Is(Router.Clean(typed) == want, typed + " → " + Router.Clean(typed));
        foreach (var bad in new[] { "8.8.8.8", "https://192.168.1.1", "172.32.0.1", "127.0.0.1", "100.64.0.1", "[::1]:80", "http://u:p@10.0.0.1", "", "0x08080808", "file:///c:/x" })
            Is(Throws<ApiException>(() => Router.Clean(bad)), "took " + bad);

        // the real way out: a public address behind a name or a number is never called
        foreach (var host in new[] { "http://127.0.0.1:9", "http://localhost:9" })
        {
            using var real = new RouterLink(host, "a", "b");
            var said = "";
            try { await new Api(real, host).GetText("status"); } catch (ApiException e) { said = e.Message; }
            Is(said == Router.NotLocal, host + ": " + said);
        }

        var box = new Box("right1");
        var link = new RouterLink("http://10.0.0.1:8080", "admin", "right1", "", box);
        var api = new Api(link, "http://10.0.0.1:8080");
        await Task.WhenAll(Enumerable.Range(0, 6).Select(_ => api.GetText("status")));
        Is(box.Logins == 1, $"six requests signed in {box.Logins} times");
        box.Session++; // the session ended
        var sent = await api.PostLong("x", """{"kept":1}""");
        Is(sent.Contains("kept") && box.Logins == 2, "a request after the session ended");
        box.Password = "other1";
        box.Session++;
        for (var i = 0; i < 5; i++)
            try { await api.GetText("status"); Is(false, "let in"); } catch (SignInException) { }
        Is(box.Logins == 3, $"a wrong password was tried {box.Logins - 2} times");
        link.Use("admin", "other1");
        await api.GetText("status");
        await api.PostLong("password", "{}");
        await api.GetText("status");
        Is(box.Logins == 4, "the session after changing the password");
        await RouterLink.Check(api);

        // the link of a router that was edited or removed: no other exception than "does not answer"
        var cut = new RouterLink("http://10.0.0.1:8080", "a", "b");
        cut.Dispose();
        try { await new Api(cut, "http://10.0.0.1:8080").GetText("me"); Is(false, "a closed link answered"); } catch (NoServiceException) { }
        Files();
        Console.WriteLine("router checks passed");
    }

    /// <summary>window.json: the list of routers outlives a damaged file and one that is in use.</summary>
    static void Files()
    {
        var was = Prefs.Dir;
        var dir = Directory.CreateTempSubdirectory("w-vpn").FullName;
        Prefs.Dir = dir;
        try
        {
            var file = Path.Combine(dir, "window.json");
            Is(Prefs.Load().Routers.Count == 0 && Prefs.Load().Trouble() == "", "no file yet");
            foreach (var (bad, name) in new[] { ("{\"routers\":[{\"id\":", "window.json.bad"), ("\0\0\0", "window.json.bad2") })
            {
                File.WriteAllText(file, bad);
                var p = Prefs.Load();
                Is(p.Trouble() != "" && File.ReadAllText(Path.Combine(dir, name)) == bad, "a damaged file is kept as " + name);
                p.Routers.Add(new Router { Id = "1", Address = "http://10.0.0.1:8080" });
                Is(p.Save() && Prefs.Load().Routers.Count == 1, "saving after a damaged file");
            }

            var text = File.ReadAllText(file);
            var held = new FileStream(file, FileMode.Open, FileAccess.ReadWrite, FileShare.None);
            var blind = Prefs.Load();
            var said = 0;
            blind.Failed += _ => said++;
            blind.Routers.Add(new Router { Id = "2", Address = "http://10.0.0.2:8080" });
            Is(!blind.Save() && said == 1, "a file in use was written over");
            held.Dispose();
            Is(File.ReadAllText(file) == text, "a file in use has changed");
            Is(blind.Save() && Prefs.Load().Routers.Select(r => r.Id).SequenceEqual(["1", "2"]), "the routers of a file that was in use");

            held = new FileStream(file, FileMode.Open, FileAccess.ReadWrite, FileShare.None);
            var later = new Thread(() => { Thread.Sleep(120); held.Dispose(); }) { Priority = ThreadPriority.Highest }; // the pool may be slow to begin
            later.Start();
            Is(Prefs.Load().Routers.Count == 2, "a file in use for a moment");
            later.Join();
        }
        finally
        {
            Prefs.Dir = was;
            Directory.Delete(dir, true);
        }
    }

    /// <summary>A router with settings of its own; a save can be held on its way or refused.</summary>
    sealed class Home : HttpMessageHandler
    {
        public JsonObject Settings = JsonNode.Parse("""{"dnsEnabled":true,"dnsPort":53,"proxyEnabled":true,"proxyPort":1080,"mtu":1500,"testTimeout":5,"logLevel":"warning","accessLog":false,"autoTest":false,"autoTestMinutes":10,"testUrl":"http://x","userAgent":"a","sendHwid":false,"hwid":"1","deviceModel":"m","deviceOs":"o","osVersion":"7","geoipUrl":"g1","geositeUrl":"g2","linkRouting":{"rules":[]}}""")!.AsObject();
        public TaskCompletionSource? Held;
        public bool Refuses;
        public int Saves, Waiting;
        public string GeoFrom = "";
        public bool On, Up;
        public int Polls, Listing;
        /// <summary>The server that is chosen; the list and the choice can be held on their way, too.</summary>
        public string Selected = "s0";
        public TaskCompletionSource? HeldList, HeldChoice;
        public readonly List<string> Renamed = [];
        public long Expire;
        bool gone;

        protected override void Dispose(bool disposing) { gone = true; base.Dispose(disposing); }

        protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage q, CancellationToken ct)
        {
            ObjectDisposedException.ThrowIf(gone, this);
            var (code, text) = (200, "{}");
            switch (q.RequestUri!.AbsolutePath)
            {
                case "/api/status":
                    Polls++;
                    text = new JsonObject
                    {
                        ["version"] = "0.5.1", ["enabled"] = On, ["guarded"] = On, ["selected"] = new JsonObject { ["id"] = Selected, ["name"] = Selected },
                        ["xray"] = new JsonObject { ["running"] = On && Up, ["startedAt"] = 1 },
                    }.ToJsonString();
                    break;
                case "/api/traffic/history": text = """{"now":9000,"samples":[{"t":1000,"down":1,"up":1},{"t":3000,"down":2,"up":1},{"t":5000,"down":3,"up":1}]}"""; break;
                case "/api/system": text = """{"version":"0.5.1","xrayVersion":"1"}"""; break;
                case "/api/servers":
                    text = $$"""{"selectedId":"{{Selected}}","servers":[{"id":"s0","name":"by hand"},{"id":"s1","name":"of a panel","subId":"a"}]}""";
                    if (HeldList is { } list)
                    {
                        Listing++;
                        await list.Task;
                    }
                    break;
                case "/api/servers/s1/select" or "/api/servers/s0/select":
                    if (HeldChoice is { } choice) await choice.Task;
                    Selected = q.RequestUri.AbsolutePath.Split('/')[3];
                    break;
                case "/api/servers/s0" or "/api/servers/s1": Renamed.Add(q.RequestUri.AbsolutePath[^2..] + await q.Content!.ReadAsStringAsync(ct)); break;
                case "/api/subscriptions": text = $$"""{"subscriptions":[{"id":"a","name":"A","url":"http://x","expire":{{Expire}}}]}"""; break;
                case "/api/geo/update":
                    GeoFrom = (string)Settings["geoipUrl"]!;
                    text = """{"changed":true}""";
                    break;
                case "/api/settings" when q.Method == HttpMethod.Get: text = Settings.ToJsonString(); break;
                case "/api/settings":
                    var body = await q.Content!.ReadAsStringAsync(ct);
                    if (Held is { } h)
                    {
                        Waiting++;
                        await h.Task;
                        Waiting--;
                        ObjectDisposedException.ThrowIf(gone, this);
                    }
                    if (Refuses) (code, text) = (400, """{"error":"no"}""");
                    else (Settings, Saves) = (JsonNode.Parse(body)!.AsObject(), Saves + 1);
                    break;
            }
            var res = new HttpResponseMessage((HttpStatusCode)code) { Content = new StringContent(text, Encoding.UTF8, "application/json") };
            if (q.RequestUri.AbsolutePath == "/api/login") res.Headers.Add("Set-Cookie", "wvpn_session=x; Path=/");
            return res;
        }
    }

    static void Until(Func<bool> done, string what)
    {
        for (var clock = System.Diagnostics.Stopwatch.StartNew(); !done(); Thread.Sleep(1))
        {
            Is(clock.ElapsedMilliseconds < 5000, "waiting for " + what);
            Dispatcher.UIThread.RunJobs();
        }
    }

    static void Wait(Task t, string what)
    {
        Until(() => t.IsCompleted, what);
        t.GetAwaiter().GetResult();
    }

    /// <summary>The settings page and a router that goes away; on the window's thread, after Avalonia is set up.</summary>
    public static void Pages()
    {
        var home = new Home();
        var prefs = new Prefs { Routers = [new() { Id = "1", Name = "Home", Address = "http://10.0.0.1:8080", User = "admin" }] };
        var hub = new Hub(new Api(new Home()), prefs, r => new RouterLink(r.Address, r.User, "secret1", "", home)) { Visible = true };
        var shell = hub.Devices[1];
        hub.Open(shell);
        var page = shell.Settings;
        Until(() => page.UserAgent == "a", "the settings");
        void Hold() => home.Held = new(TaskCreationOptions.RunContinuationsAsynchronously);
        void Free() { var h = home.Held!; home.Held = null; h.SetResult(); }
        bool In(string key, string json) => home.Settings[key]?.ToJsonString() == json;
        void Saved(string what) => Until(() => !page.Saving, what);

        // changed in the web meanwhile: only what was changed here is sent
        home.Settings["dnsEnabled"] = false;
        home.Settings["userAgent"] = "web";
        page.AutoTest = true;
        Saved("a switch");
        Is(In("autoTest", "true") && In("dnsEnabled", "false") && In("userAgent", "\"web\"") && In("linkRouting", """{"rules":[]}"""), "a switch undid another change: " + home.Settings);
        Is(!page.DnsEnabled && page.UserAgent == "web" && !page.Dirty && home.Saves == 1, "the page after a change elsewhere");

        // switches and text while a save is on its way
        Hold();
        page.SendHwid = true;
        Until(() => home.Waiting == 1, "a held save");
        page.AutoTest = false;
        page.AccessLog = true;
        page.AccessLog = false;
        page.SendHwid = false;
        page.Mtu = 1400;
        Free();
        Saved("switches flipped during a save");
        Is(In("sendHwid", "false") && In("autoTest", "false") && In("accessLog", "false") && In("mtu", "1500"), "switches during a save: " + home.Settings);
        Is(!page.SendHwid && !page.AutoTest && page.Mtu == 1400 && page.Dirty, "the page after switches during a save");

        // typed on during Save
        page.UserAgent = " b ";
        Hold();
        page.SaveCommand.Execute(null);
        Until(() => home.Waiting == 1, "a held Save");
        page.UserAgent = "c";
        Free();
        Saved("Save");
        Is(In("userAgent", "\"b\"") && In("mtu", "1400") && page.UserAgent == "c" && page.Dirty, "text typed during Save");
        Until(() => page.SaveCommand.CanExecute(null), "the end of Save");
        page.SaveCommand.Execute(null);
        Saved("Save again");
        Is(In("userAgent", "\"c\"") && !page.Dirty, "the second Save");

        // a router up to 0.6.0 does not send its own User-Agent
        page.AgentCommand.Execute("");
        Is(page.UserAgent == "w-vpn-mikrotik/0.5.1", "the own User-Agent of an old router: " + page.UserAgent);
        page.UserAgent = "c";

        // refused: a switch goes back, text stays
        home.Refuses = true;
        page.AutoTest = true;
        Saved("a refused switch");
        Is(!page.AutoTest && hub.Toasts.Any(t => t.Bad), "a refused switch");
        home.Refuses = false;

        // geo addresses that are typed are used, the rest waits
        page.GeoIpUrl = "g3";
        page.TestUrl = "http://y";
        Wait(page.UpdateGeoCommand.ExecuteAsync(null), "geo files");
        Is(home.GeoFrom == "g3" && In("testUrl", "\"http://x\"") && page.TestUrl == "http://y" && page.Dirty, "the geo addresses");

        // removed in the middle of a save: nothing is thrown, nothing is said
        Hold();
        page.AutoTest = true;
        Until(() => home.Waiting == 1, "the last save");
        var said = hub.Toasts.ToList();
        shell.Stop();
        Free();
        Saved("the save of a removed router");
        Wait(shell.Poll(), "its poll");
        Wait(shell.Reload(), "its reload");
        Is(!hub.Toasts.Except(said).Any() && shell.State != VpnState.NoService, "a removed router speaks");
        Console.WriteLine("page checks passed");
    }

    static Shell Open(Home home)
    {
        var prefs = new Prefs { Routers = [new() { Id = "1", Name = "Home", Address = "http://10.0.0.1:8080", User = "admin" }] };
        var hub = new Hub(new Api(new Home()), prefs, r => new RouterLink(r.Address, r.User, "secret1", "", home)) { Visible = true };
        hub.Open(hub.Devices[1]);
        Until(() => hub.Current.Settings.UserAgent == "a", "a router");
        Ask(hub.Current, home);
        return hub.Current;
    }

    /// <summary>A whole poll, begun now: one that runs already does not count.</summary>
    static void Ask(Shell shell, Home home)
    {
        var n = home.Polls;
        Until(() => { Wait(shell.Poll(), "a poll"); return home.Polls > n; }, "a new poll");
    }

    static TaskCompletionSource Gate() => new(TaskCreationOptions.RunContinuationsAsynchronously);

    static void Idle(int ms)
    {
        for (var clock = System.Diagnostics.Stopwatch.StartNew(); clock.ElapsedMilliseconds < ms; Thread.Sleep(1)) Dispatcher.UIThread.RunJobs();
    }

    /// <summary>The routing page saves to the same place as the settings page.</summary>
    public static void Routing()
    {
        var home = new Home();
        var shell = Open(home);
        var page = shell.Routes;
        Wait(page.Load(), "the rules");
        void Hold() => home.Held = Gate();
        void Free() { var h = home.Held!; home.Held = null; h.SetResult(); }
        bool In(string key, string json) => home.Settings[key]?.ToJsonString() == json;
        void Saved(string what) => Until(() => !page.Saving && !shell.Settings.Saving, what);
        void Save()
        {
            Until(() => page.SaveCommand.CanExecute(null), "the end of Save");
            page.SaveCommand.Execute(null);
        }

        // typed on during Save, in both editors
        (page.Rules, page.Dns) = ("""{"a":1}""", """{"b":1}""");
        Hold();
        Save();
        Until(() => home.Waiting == 1, "a held Save of the rules");
        (page.Rules, page.Dns) = ("""{"a":2}""", """{"b":2}""");
        Free();
        Saved("Save of the rules");
        Is(In("linkRouting", """{"a":1}""") && In("linkDns", """{"b":1}"""), "the rules that were sent: " + home.Settings);
        Is(page.Rules == """{"a":2}""" && page.Dns == """{"b":2}""" && page.Dirty, "rules typed during Save");
        Save();
        Saved("the second Save of the rules");
        Is(In("linkRouting", """{"a":2}""") && In("linkDns", """{"b":2}""") && !page.Dirty, "the second Save of the rules: " + home.Settings);

        // another choice while one is being saved, and DNS that waits for Save
        Hold();
        page.Choice = 1;
        Until(() => home.Waiting == 1, "a held choice");
        page.Dns = """{"b":3}""";
        page.Choice = 2;
        Free();
        Saved("two choices");
        Is(page.Choice == 2 && home.Settings["linkRouting"]!.ToJsonString().Contains("geosite:ru-blocked"), $"the screen shows choice {page.Choice}, in force is {home.Settings["linkRouting"]}");
        Is(In("linkDns", """{"b":2}""") && page.Dns == """{"b":3}""" && page.Dirty, "DNS typed during a choice");
        page.UndoCommand.Execute(null);
        Is(!page.Dirty && page.Choice == 2, "Cancel after a choice");

        // refused: back to what is in force
        home.Refuses = true;
        page.Choice = 1;
        Saved("a refused choice");
        Is(page.Choice == 2 && !page.Dirty, "a refused choice");
        home.Refuses = false;

        // a switch and a choice at once, in either order: neither undoes the other
        Hold();
        shell.Settings.AutoTest = true;
        page.Choice = 0;
        Until(() => home.Waiting > 0, "a switch and a choice");
        Idle(100);
        Is(home.Waiting == 1, "two saves of the settings at once");
        Free();
        Saved("a switch and a choice");
        Is(In("autoTest", "true") && !home.Settings["linkRouting"]!.ToJsonString().Contains("ru-blocked"), "a choice after a switch: " + home.Settings);
        Hold();
        page.Choice = 2;
        shell.Settings.AutoTest = false;
        Until(() => home.Waiting > 0, "a choice and a switch");
        Idle(100);
        Free();
        Saved("a choice and a switch");
        Is(In("autoTest", "false") && home.Settings["linkRouting"]!.ToJsonString().Contains("ru-blocked"), "a switch after a choice: " + home.Settings);
        Console.WriteLine("routing checks passed");
    }

    /// <summary>The server list: odd dates of a panel, names, and a choice while the list is on its way.</summary>
    public static void Lists()
    {
        // whatever number comes, the texts are made
        foreach (var t in new[] { long.MinValue, -62135596801, -1, 0, 1, 253402300799, 253402300800, 1767225600000, long.MaxValue })
            _ = Format.Date(t) + Format.Time(t) + Format.Duration(t) + Format.Ago(t);

        var home = new Home { On = true, Up = true };
        var shell = Open(home);
        var page = shell.Servers;
        var soon = DateTimeOffset.UtcNow.ToUnixTimeSeconds() + 1_000_000;
        foreach (var (expire, shown, ended) in new[] { (0L, false, false), (soon, true, false), (1000, true, true), (253402300799, true, false),
            (253402300800, false, false), (soon * 1000, false, false), (long.MaxValue, false, false), (-1, false, false), (long.MinValue, false, false) })
        {
            home.Expire = expire;
            Wait(page.Load(), "the list");
            Wait(shell.Subscriptions.Load(), "the subscriptions");
            var (g, c) = (page.Rows.OfType<GroupRow>().First(), shell.Subscriptions.Cards[0]);
            Is(g.Until != "" == shown && g.Ended == ended, $"the list, a subscription until {expire}: \"{g.Until}\", ended {g.Ended}");
            Is(c.Expires != "" == shown && c.Expired == ended, $"the card, a subscription until {expire}: \"{c.Expires}\", ended {c.Expired}");
        }

        // a name taken away: only a subscription's server has another one to go back to
        ServerRow Row(string id) => page.Rows.OfType<ServerRow>().First(r => r.Id == id);
        void Rename(string id)
        {
            page.Rename(Row(id));
            ((NameDialog)shell.Dialog!).Name = "  ";
            Wait(shell.AcceptCommand.ExecuteAsync(null), "a new name");
        }
        Rename("s0");
        Is(home.Renamed.Count == 0 && shell.Dialog is { Error: not "" }, "a server added by hand lost its name");
        shell.DismissCommand.Execute(null);
        Rename("s1");
        Is(home.Renamed.SequenceEqual(["""s1{"name":""}"""]) && shell.Dialog == null, "the panel's name was not asked back");

        // the list was asked for before a choice and comes while it is being saved
        void Chosen(string id, string when) => Is(page.SelectedId == id && Row(id).IsSelected && page.Rows.OfType<ServerRow>().Count(r => r.IsSelected) == 1, $"{when}: {page.SelectedId} is marked, not {id}");
        home.HeldList = Gate();
        home.HeldChoice = Gate();
        var list = page.Load();
        Until(() => home.Listing == 1, "a held list");
        var choice = shell.Select(Row("s1"));
        home.HeldList.SetResult();
        home.HeldList = null;
        Wait(list, "the old list");
        Chosen("s1", "a list from before the choice");
        Wait(page.Load(), "a list during the choice");
        Chosen("s1", "a list from during the choice");
        home.HeldChoice.SetResult();
        home.HeldChoice = null;
        Wait(choice, "the choice");
        Chosen("s1", "after the choice");

        // and one that comes after the choice was saved
        home.HeldList = Gate();
        list = page.Load();
        Until(() => home.Listing == 2, "another held list");
        Wait(shell.Select(Row("s0")), "the choice back");
        home.HeldList.SetResult();
        home.HeldList = null;
        Wait(list, "another old list");
        Chosen("s0", "a list that comes after the choice");
        Is(Row("s0").IsLive, "the chosen server is not live");
        home.Selected = "s1";
        Wait(page.Load(), "a choice made elsewhere");
        Chosen("s1", "a choice made elsewhere");
        Console.WriteLine("list checks passed");
    }

    /// <summary>A restart of Xray is no disconnect; a drop is, and the speed chart comes back after it.</summary>
    public static void Drops()
    {
        var home = new Home { On = true, Up = true };
        var shell = Open(home);
        Is(shell.IsOn && shell.Speed.Count >= 3, $"the chart at first: {shell.Speed.Count}");
        var n = shell.Speed.Count;
        home.Up = false;
        Ask(shell, home);
        Is(shell.IsOn && shell.Speed.Count == n, $"a short restart of Xray: {shell.State}, {shell.Speed.Count} samples");
        home.Up = true;
        Ask(shell, home);
        Is(shell.IsOn && shell.Speed.Count == n + 1, $"after a short restart: {shell.State}, {shell.Speed.Count} samples");

        // each drop has its own time: the one before does not count
        home.Up = false;
        Ask(shell, home);
        Is(shell.IsOn, "a second short restart");
        Idle(1600);
        Ask(shell, home);
        Is(shell.State == VpnState.Blocked && shell.Speed.Count == 0, $"a real drop: {shell.State}, {shell.Speed.Count} samples");
        home.Up = true;
        Ask(shell, home);
        Is(shell.IsOn && shell.Speed.Count == 3, $"back after a drop: {shell.State}, {shell.Speed.Count} samples");

        // turned off: at once, and the next time the chart begins anew
        home.On = false;
        Ask(shell, home);
        Is(shell.State == VpnState.Off && shell.Speed.Count == 0, $"turned off: {shell.State}, {shell.Speed.Count} samples");
        home.On = true;
        Ask(shell, home);
        Is(shell.IsOn && shell.Speed.Count == 1, $"turned on again: {shell.State}, {shell.Speed.Count} samples");
        Console.WriteLine("drop checks passed");
    }
}

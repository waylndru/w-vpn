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
        bool gone;

        protected override void Dispose(bool disposing) { gone = true; base.Dispose(disposing); }

        protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage q, CancellationToken ct)
        {
            ObjectDisposedException.ThrowIf(gone, this);
            var (code, text) = (200, "{}");
            switch (q.RequestUri!.AbsolutePath)
            {
                case "/api/status": text = """{"version":"0.5.1","enabled":false,"xray":{"running":false}}"""; break;
                case "/api/system": text = """{"version":"0.5.1","xrayVersion":"1"}"""; break;
                case "/api/servers": text = """{"servers":[]}"""; break;
                case "/api/subscriptions": text = """{"subscriptions":[]}"""; break;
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
}

using System.Net;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using Avalonia;
using Avalonia.Input;
using Avalonia.Controls;
using Avalonia.Headless;
using Avalonia.Media.Imaging;
using Avalonia.Styling;
using Avalonia.Threading;
using Avalonia.VisualTree;
using WVpn.Core;
using WVpn.ViewModels;
using WVpn.Views;
using Page = WVpn.ViewModels.Page;

namespace WVpn.Shots;

/// <summary>Draws every page to out/shots/*.png: a look at the window without Windows.</summary>
public static class Program
{
    /// <summary>The log: nothing twice, a restart of the service noticed, pause and clear.</summary>
    static void LogCheck()
    {
        var fake = new Fake();
        var hub = new Hub(new Api(fake), new Prefs(), r => throw new Exception("no routers here"));
        var log = hub.Devices[0].Logs;
        void Is(int lines, string what) { if (log.Lines.Count != lines) throw new Exception($"log, {what}: {log.Lines.Count} lines, not {lines}"); }
        log.Load().Wait(); Is(5, "first");
        log.Load().Wait(); Is(5, "again");
        fake.LogStart += 60_000;
        log.Load().Wait(); Is(10, "after a restart");
        log.PauseCommand.ExecuteAsync(null).Wait();
        fake.LogStart += 60_000;
        log.Load().Wait(); Is(10, "paused");
        log.ClearCommand.Execute(null); Is(0, "cleared");
        log.PauseCommand.ExecuteAsync(null).Wait(); Is(5, "goes on");
        Console.WriteLine("log checks passed");
    }

    public static void Main(string[] args)
    {
        var dir = args[0];
        Directory.CreateDirectory(dir);
        // the same curves as web/src/lib/motion.js: ease and spring at a few points
        double[] At = [0.1, 0.25, 0.5, 0.6, 0.75, 0.9];
        foreach (var (curve, want) in new[] { (Controls.Motion.Ease, new[] { 0.3967, 0.7673, 0.9461, 0.9713, 0.9911, 0.9988 }), (Controls.Motion.Spring, new[] { 0.3412, 0.7065, 0.9914, 1.0241, 1.0256, 1.0064 }) })
            for (var i = 0; i < want.Length; i++)
                if (Math.Abs(curve.Ease(At[i]) - want[i]) > 0.01) throw new Exception($"curve at {At[i]}: {curve.Ease(At[i])}, not {want[i]}");
        // shots.sh on off: only these pages; film <page>: how it moves, frame by frame
        var only = args.Skip(1).ToArray();
        if (only.Length == 0) { RouterChecks.All(); LogCheck(); }
        WVpn.Program.App().UseSkia().UseHeadless(new AvaloniaHeadlessPlatformOptions { UseHeadlessDrawing = false }).SetupWithoutStarting();
        if (only.Length == 0)
        {
            RouterChecks.Pages();
            RouterChecks.Routing();
            RouterChecks.Lists();
            RouterChecks.Drops();
        }
        foreach (var (theme, lang) in new[] { ("dark", "ru"), ("light", "en") })
        {
            Application.Current!.RequestedThemeVariant = theme == "dark" ? ThemeVariant.Dark : ThemeVariant.Light;
            L.Use(lang);
            Window? shown = null;
            void Shot(string name, Fake fake, Page page = Page.Servers, Action<Shell>? then = null, int w = 980, int h = 700, int device = 0)
            {
                if (only.Length > 0 && !only.Contains(name)) return;
                var prefs = new Prefs { Theme = theme, Language = lang, Routers = [Home(), new() { Id = "2", Name = "Дача, второй этаж у окна", Address = "http://192.168.7.2:8080", User = "admin" }] };
                var hub = new Hub(new Api(fake), prefs, r => new RouterLink(r.Address, r.User, "secret1", "", r.Id == "2" ? new Dead() : fake));
                var shell = hub.Devices[device];
                foreach (var d in hub.Devices) Run(d.Poll());
                hub.Visible = true;
                hub.Open(shell);
                var window = new MainWindow { DataContext = shell, Width = w, Height = h };
                hub.PropertyChanged += (_, e) => { if (e.PropertyName == nameof(Hub.Current)) window.DataContext = hub.Current; };
                shown = window;
                window.Show();
                Run(shell.Poll());
                shell.Page = page;
                Settle();
                then?.Invoke(shell);
                Settle();
                if (only.Length > 0) Time($"{name}-{theme}", window);
                window.CaptureRenderedFrame()!.Save(Path.Combine(dir, $"{name}-{theme}.png"), new PngBitmapEncoderOptions());
                window.Close();
            }
            Shot("on", new Fake());
            Shot("chart-hover", new Fake(), then: _ => Hover(shown!));
            if (theme == "dark") Shot("clicks", new Fake(), then: s => Clicks(s, shown!));
            Shot("balancer", new Fake { Balancer = true });
            Shot("moves", new Fake(), then: s => Moves(s, shown!, theme, dir));
            Shot("folded", new Fake(), then: s => Fold(s, shown!));
            Shot("off", new Fake { On = false }, w: 760, h: 560);
            Shot("blocked", new Fake { Up = false, Error = "xray: exit status 23" });
            Shot("empty", new Fake { On = false, Empty = true });
            Shot("subs", new Fake(), Page.Subscriptions);
            Shot("routes", new Fake(), Page.Routes);
            Shot("routes-own", new Fake(), Page.Routes, s => s.Routes.Choice = 3);
            Shot("json", new Fake(), then: s => Run(((ServerRow)s.Servers.Rows[1]).ConfigCommand.ExecuteAsync(null)), w: 760, h: 560);
            Shot("logs", new Fake(), Page.Logs, s => Run(s.Logs.Load()));
            Shot("settings", new Fake(), Page.Settings, h: 1950);
            Shot("system", new Fake(), Page.System);
            Shot("system-noservice", new Fake(), Page.System, s => s.State = VpnState.NoService);
            Shot("router-to-system", new Fake(), then: s => s.Hub.OpenSystemCommand.Execute(null), device: 1);
            Shot("router", new Fake(), device: 1);
            Shot("router-dead", new Fake(), device: 2);
            Shot("router-settings", new Fake(), Page.Settings, h: 2350, device: 1);
            Shot("router-add", new Fake(), then: s => s.Hub.AddCommand.Execute(null));
            Shot("router-password", new Fake(), then: s => s.ChangePassword("На роутере до сих пор стандартный пароль, который знают все."), device: 1);
            Shot("add", new Fake(), then: s => s.Servers.AddCommand.Execute(null));
            Shot("sub-edit", new Fake(), Page.Subscriptions, s => s.Subscriptions.Cards[0].EditCommand.Execute(null));
            Shot("core-other", new Fake(), Page.Settings, s => { s.Settings.Version = s.Settings.Versions[^1]; s.Settings.OtherVersion = "v26.10.1"; }, h: 1950);
            Shot("restore", new Fake(), Page.Settings, s => s.Settings.Restore("{}"), w: 760, h: 560);
            Shot("delete", new Fake(), then: s => { ((ServerRow)s.Servers.Rows[2]).DeleteCommand.Execute(null); s.Say("Ссылка скопирована"); s.Say("Germany: timeout", true); });
        }
    }

    /// <summary>
    /// The pointer reaches every button, field and row it is over, on every page. Pressing them from the code, as a screen
    /// reader does, would not notice that something lies on top.
    /// </summary>
    static void Clicks(Shell s, Window w)
    {
        var (bad, seen) = (new List<string>(), 0);
        void Look(string when)
        {
            foreach (var c in w.GetVisualDescendants().OfType<Control>().Where(c => c is Button or TextBox or ComboBox or ToggleSwitch && c.IsEffectivelyVisible && c.IsEffectivelyEnabled && c.TemplatedParent == null))
            {
                if (s.Dialog != null && !c.GetVisualAncestors().Any(v => v is WVpn.Controls.Glass g && g.Classes.Contains("modal"))) continue; // the page is out of reach then
                // near its top, in the middle and near its bottom
                foreach (var y in new[] { 0.1, 0.5, 0.9 })
                {
                    var spot = new Point(c.Bounds.Width / 2, c.Bounds.Height * y);
                    if (c.GetVisualAncestors().OfType<Control>().Any(v => !new Rect(v.Bounds.Size).Contains(c.TranslatePoint(spot, v) ?? new(-1, -1)))) continue; // scrolled away
                    seen++;
                    var hit = InputExtensions.InputHitTest(w, c.TranslatePoint(spot, w)!.Value) as Visual;
                    if (hit == c || (hit != null && c.IsVisualAncestorOf(hit))) continue;
                    var name = Avalonia.Automation.AutomationProperties.GetName(c) ?? c.GetVisualDescendants().OfType<TextBlock>().FirstOrDefault(t => !string.IsNullOrEmpty(t.Text))?.Text;
                    bad.Add($"{when}: {c.GetType().Name} \"{name}\" at {y} is under {hit?.GetType().Name ?? "nothing"}");
                }
            }
        }
        foreach (var page in Enum.GetValues<Page>())
        {
            s.Page = page;
            Settle();
            Look(page.ToString());
            if (w.GetVisualDescendants().OfType<ScrollViewer>().Where(v => v.IsEffectivelyVisible && v.TemplatedParent == null).MaxBy(v => v.Bounds.Height) is not { } scroll) continue;
            scroll.ScrollToEnd();
            Settle();
            Look(page + ", at its end");
        }
        s.Page = Page.Servers;
        Settle();
        // a real press of the two buttons that did not work once
        void Press(string text)
        {
            var b = w.GetVisualDescendants().OfType<Button>().First(b => b.IsEffectivelyVisible && b.GetVisualDescendants().OfType<TextBlock>().Any(t => t.Text == text));
            var at = b.TranslatePoint(new Point(b.Bounds.Width / 2, b.Bounds.Height / 2), w)!.Value;
            w.MouseDown(at, MouseButton.Left);
            w.MouseUp(at, MouseButton.Left);
            Settle();
        }
        Press(L.Add);
        if (s.Dialog is not AddDialog) bad.Add("Add opens nothing");
        Look("Add");
        s.DismissCommand.Execute(null);
        Settle();
        Look("a closed dialog");
        Console.WriteLine($"clicks: {seen} places looked at");
        if (bad.Count > 0) throw new Exception("the pointer does not reach:\n" + string.Join('\n', bad));
    }

    /// <summary>The numbers under the pointer stand above the speed chart, and nothing cuts them off.</summary>
    static void Hover(Window w)
    {
        var chart = w.GetVisualDescendants().OfType<WVpn.Controls.SpeedChart>().First();
        w.MouseMove(chart.TranslatePoint(new Point(chart.Bounds.Width / 2, 30), w)!.Value);
        Settle();
        foreach (var v in chart.GetVisualAncestors().OfType<Control>().Where(v => v.ClipToBounds))
            if (chart.TranslatePoint(new Point(0, -20), v)!.Value.Y < 0) throw new Exception($"{v.GetType().Name} cuts off the numbers of the speed chart");
        if (w.GetVisualDescendants().OfType<WVpn.Controls.Slide>().Any(s => !s.IsOpen && !s.ClipToBounds)) throw new Exception("a closed block shows what is in it");
    }

    /// <summary>Pictures along the way: another device, a group that closes, a window that grows and shrinks.</summary>
    static void Moves(Shell s, Window w, string theme, string dir)
    {
        void Film(string name, Action start, Action<int>? each = null)
        {
            start();
            for (var i = 0; i < 6; i++)
            {
                each?.Invoke(i);
                Pump(45);
                w.CaptureRenderedFrame()!.Save(Path.Combine(dir, $"moves-{name}{i}-{theme}.png"), new PngBitmapEncoderOptions());
            }
            Settle();
        }
        Control Block() => w.GetVisualDescendants().OfType<Control>().Last(c => c.Name == "Block");
        void Glides(int to)
        {
            var lens = w.GetVisualDescendants().OfType<WVpn.Controls.Lens>().First(l => l.Item == "device");
            var seen = new List<double> { lens.Now!.Value.Y };
            var clock = System.Diagnostics.Stopwatch.StartNew();
            s.Hub.Open(s.Hub.Devices[to]);
            var opened = clock.ElapsedMilliseconds;
            while (clock.ElapsedMilliseconds < 900)
            {
                Pump(8);
                AvaloniaHeadlessPlatform.ForceRenderTimerTick();
                if (lens.Now is { } now && now.Y != seen[^1]) seen.Add(now.Y);
            }
            Console.WriteLine($"device {to}, {theme}: opened in {opened} ms; lens {string.Join(' ', seen.Select(y => y.ToString("0")))}");
            if (seen.Count < 5) throw new Exception("the lens of the devices does not glide");
        }
        Glides(1);
        Glides(2);
        Glides(0);
        var page = s.Servers;
        foreach (var g in page.Rows.OfType<GroupRow>().Skip(1).ToList()) g.Closed = true;
        Settle();
        var before = Block().Bounds.Height;
        Film("fold", () => ((GroupRow)page.Rows[0]).Closed = true);
        if (Block().Bounds.Height > before - 200) throw new Exception($"the list closes in a block that stays: {before} -> {Block().Bounds.Height}");
        Film("size", () => { }, i => w.Width = 980 + (i < 3 ? i * 150 : (5 - i) * 150));
    }

    /// <summary>A group closes and opens again: on the way its rows are cut, at the end nothing of that is left.</summary>
    static void Fold(Shell s, Window w)
    {
        var page = s.Servers;
        var g = (GroupRow)page.Rows[0];
        var rows = page.Of(g.Id);
        g.Closed = true;
        Pump(60);
        AvaloniaHeadlessPlatform.ForceRenderTimerTick();
        Pump(60);
        AvaloniaHeadlessPlatform.ForceRenderTimerTick();
        if (!rows.Any(r => r.Room < 1) || g.Open is <= 0 or >= 1 || !page.Rows.Contains(rows[0])) throw new Exception($"a closing group: open {g.Open}, rooms {string.Join(' ', rows.Select(r => r.Room))}");
        Settle();
        if (rows.Any(page.Rows.Contains)) throw new Exception("a closed group still has rows");
        g.Closed = false;
        Settle();
        if (!rows.All(page.Rows.Contains) || rows.Any(r => r.Room < 1000)) throw new Exception("an open group lacks rows");
        g.Closed = true;
        Settle();
        foreach (var arrow in w.GetVisualDescendants().OfType<Avalonia.Controls.Decorator>().Where(v => v.Classes.Contains("fold")))
            if (Math.Abs(arrow.RenderTransform!.Value.M12) > 0.9 != ((GroupRow)arrow.DataContext!).Closed) throw new Exception("the arrow of a group points the wrong way");
    }

    static Router Home() => new() { Id = "1", Name = "Дом", Address = "http://192.168.88.5:8080", User = "admin" };

    /// <summary>What one frame costs without a graphics card, all of it and the backdrop alone.</summary>
    static void Time(string name, Window w)
    {
        const int n = 15;
        var all = System.Diagnostics.Stopwatch.StartNew();
        for (var i = 0; i < n; i++)
        {
            Pump(32);
            AvaloniaHeadlessPlatform.ForceRenderTimerTick();
        }
        var ms = all.ElapsedMilliseconds / n - 32;
        var moved = w.GetVisualDescendants().OfType<WVpn.Controls.Backdrop>().First().Blurred;
        for (var i = 0; i < 4; i++) { Pump(20); AvaloniaHeadlessPlatform.ForceRenderTimerTick(); }
        if (moved == w.GetVisualDescendants().OfType<WVpn.Controls.Backdrop>().First().Blurred) Console.WriteLine($"{name}: THE ARROWS STAND STILL");
        Console.WriteLine($"{name}: {ms} ms a frame, {w.Width}x{w.Height}");
    }

    static void Settle()
    {
        for (var i = 0; i < 25; i++)
        {
            Pump(20);
            AvaloniaHeadlessPlatform.ForceRenderTimerTick();
        }
    }

    /// <summary>A real message loop for a while: animations wait for its timers.</summary>
    static void Pump(int ms)
    {
        var f = new DispatcherFrame();
        DispatcherTimer.RunOnce(() => f.Continue = false, TimeSpan.FromMilliseconds(ms));
        Dispatcher.UIThread.PushFrame(f);
    }

    static void Run(Task t)
    {
        while (!t.IsCompleted) { Dispatcher.UIThread.RunJobs(); Thread.Sleep(1); }
        t.GetAwaiter().GetResult();
    }
}

sealed class Dead : HttpMessageHandler
{
    protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage q, CancellationToken ct) => throw new HttpRequestException("no route");
}

/// <summary>A service with made-up answers.</summary>
sealed class Fake : HttpMessageHandler
{
    public bool On = true, Up = true, Empty, Balancer;
    public string Error = "";

    static readonly long Now = DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();

    protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage q, CancellationToken ct)
    {
        var body = q.RequestUri!.AbsolutePath["/api/".Length..] switch
        {
            "status" => Status(),
            "system" => $$"""
                {"lanIface":"eth0","containerIp":"192.168.88.5","version":"{{Shell.Version}}","ownUserAgent":"w-vpn/{{Shell.Version}}/Windows","xrayVersion":"26.11.9","geo":{"geoip.dat":{"size":18146200,"modified":{{Now / 1000 - 90000}} },"geosite.dat":{"size":95398983,"modified":{{Now / 1000 - 90000}} } },
                "geoBrought":[{"file":"geosite.dat","host":"example.com","from":["Мой провайдер"],"size":4100000,"modified":{{Now / 1000 - 5000}} },{"file":"extra.dat","host":"vpn.example.org","from":["vpn.example.org"],"size":0,"modified":0}]}
                """,
            "core" => $$"""{"current":"v26.11.9","newest":"v26.12.22","updateAvailable":true,"versions":[{"version":"v26.12.22","published":{{Now / 1000}} },{"version":"v26.11.9","current":true,"local":true,"published":{{Now / 1000 - 3000000}} }]}""",
            "servers/s0/config" => """{"kind":"json","name":"x","json":{"remarks":"🇳🇱 Нидерланды","dns":{"servers":["https://1.1.1.1/dns-query"]},"inbounds":[],"outbounds":[{"tag":"proxy","protocol":"vless","settings":{"address":"192.0.2.1","port":443}}],"routing":{"rules":[{"ip":["geoip:private"],"outboundTag":"direct"}]}}}""",
            "servers" => Servers().ToJsonString(),
            "subscriptions" => Subs(),
            "traffic/history" => History(),
            "logs" => Logs(long.Parse(q.RequestUri.Query[7..])),
            "settings" => """{"dnsEnabled":true,"dnsPort":53,"proxyEnabled":true,"mtu":1500,"testTimeout":5,"logLevel":"warning","accessLog":false,"deviceModel":"MikroTik","deviceOs":"RouterOS","osVersion":"7","mode":"tun","killSwitch":true,"proxyPort":17881,"autoTest":true,"autoTestMinutes":10,"testUrl":"https://www.gstatic.com/generate_204","userAgent":"w-vpn/1.0","sendHwid":true,"hwid":"6f1c2f0e-0000-4000-8000-000000000000","geoipUrl":"https://example.com/geoip.dat","geositeUrl":"https://example.com/geosite.dat","linkDns":{"servers":["https://1.1.1.1/dns-query"],"queryStrategy":"UseIPv4"},"linkRouting":{"domainStrategy":"IPIfNonMatch","rules":[{"type":"field","ip":["geoip:private"],"outboundTag":"direct"},{"type":"field","domain":["geosite:private"],"outboundTag":"direct"}]}}""",
            _ => "{}",
        };
        var answer = new HttpResponseMessage(HttpStatusCode.OK) { Content = new StringContent(body, Encoding.UTF8, "application/json") };
        if (q.RequestUri.AbsolutePath == "/api/login") answer.Headers.Add("Set-Cookie", "wvpn_session=x; Path=/");
        return Task.FromResult(answer);
    }

    static readonly string[] Names = ["🇳🇱 Нидерланды", "🇩🇪 Германия · Франкфурт", "🇫🇮 Финляндия", "🇸🇪 Швеция", "🇺🇸 США · Нью-Йорк", "🇯🇵 Япония", "🇨🇦 Канада", "🇰🇿 Казахстан", "🇬🇧 Великобритания"];

    static JsonObject Server(int i) => new()
    {
        ["id"] = "s" + i, ["name"] = i < Names.Length ? Names[i] : "home", ["subId"] = i < 6 ? "a" : i < Names.Length ? "b" : "", ["link"] = "vless://x",
        ["protocol"] = "vless", ["transport"] = i % 3 == 0 ? "xhttp" : "tcp", ["security"] = "reality",
        ["delay"] = new[] { 48, -1, 61, 420, 1130, 0, 95, 210, 77, 52 }[i], ["testing"] = i == 3,
        ["history"] = i == 5 ? null : new JsonArray([.. Enumerable.Range(0, 12).Select(k => (JsonNode)(k * i % 7 == 3 ? -1 : 60 + (k * 37 + i * 91) % 500))]),
    };

    JsonObject Servers() => new() { ["selectedId"] = Empty ? "" : "s0", ["servers"] = new JsonArray(Empty ? [] : [.. Enumerable.Range(0, 10).Select(Server)]) };

    string Status() => new JsonObject
    {
        ["version"] = Shell.Version, ["enabled"] = On, ["guarded"] = On, ["selected"] = Empty ? null : Server(0),
        ["defaultPass"] = true, ["xray"] = new JsonObject { ["running"] = On && Up, ["startedAt"] = Now / 1000 - 8130, ["lastError"] = Error },
        ["cpu"] = new JsonObject { ["ok"] = true, ["router"] = 12.4, ["xray"] = 3.1, ["cores"] = 4 },
        ["balancer"] = Balancer ? new JsonArray([.. Enumerable.Range(0, 7).Select(i => new JsonObject { ["tag"] = $"p{i}", ["name"] = $"Узел {i + 1}" })]) : null,
        ["balancerPick"] = new JsonArray("p3"),
        ["traffic"] = new JsonObject { ["memoryMb"] = 41.6,
            ["outbounds"] = new JsonObject { ["p3"] = new JsonObject { ["up"] = 1, ["down"] = 1, ["upRate"] = 210_000, ["downRate"] = 5_400_000 } },
            ["observatory"] = new JsonObject([.. Enumerable.Range(0, 6).Select(i => KeyValuePair.Create($"p{i}", (JsonNode?)new JsonObject { ["alive"] = i != 1, ["delay"] = 90 - i * 7 }))]),
            ["total"] = new JsonObject { ["up"] = 81_000_000, ["down"] = 2_410_000_000, ["upRate"] = 210_000, ["downRate"] = 5_400_000 } },
    }.ToJsonString();

    string Subs() => Empty ? """{"subscriptions":[]}""" : $$"""
        {"subscriptions":[
        {"id":"a","name":"Мой провайдер","url":"https://example.com/sub","autoUpdate":true,"intervalHours":0,"updateEvery":12,"lastUpdate":{{Now / 1000 - 5400}},"upload":8000000000,"download":61000000000,"total":214748364800,"expire":{{Now / 1000 + 3_000_000}},"supportUrl":"https://t.me/x","announce":"Работы в ночь на субботу: сервера в Германии могут быть недоступны.","servers":6},
        {"id":"b","name":"","url":"https://vpn.example.org/s/x","autoUpdate":false,"intervalHours":0,"updateEvery":0,"lastUpdate":{{Now / 1000 - 500000}},"lastError":"HTTP 502 Bad Gateway","upload":0,"download":12000000,"total":0,"expire":{{Now / 1000 - 90000}},"servers":3},
        {"id":"c","name":"","url":"https://panel.example.com:abc/x","autoUpdate":true,"intervalHours":0,"updateEvery":12,"lastUpdate":0,"lastError":"invalid port \":abc\" after host","userAgent":"Happ/3","webPageUrl":"https://example.com/me","servers":0}]}
        """;

    static string History() => JsonSerializer.Serialize(new SpeedHistory(Now, [.. Enumerable.Range(0, 150).Select(i =>
        new Sample(Now - (149 - i) * 2000, (long)(3e6 + 2.6e6 * Math.Sin(i / 9.0) + i * 53 % 17 * 1.4e5), (long)(4e5 + 3e5 * Math.Sin(i / 5.0))))]), Json.Default.SpeedHistory);

    /// <summary>A restart of the service: its log counts from one again.</summary>
    public long LogStart = Now;

    string Logs(long since) => JsonSerializer.Serialize(new LogList([.. new[]
    {
        "[w-vpn] VPN is on: 🇳🇱 Нидерланды", "2026/12/23 12:00:01.123456 [Warning] core: Xray 26.11.9 started",
        "2026/12/23 12:00:02.123456 from 198.18.0.1:51234 accepted tcp:example.com:443 [tun -> proxy]",
        "2026/12/23 12:00:03.123456 [Error] transport/internet: failed to dial tcp 203.0.113.7:443: i/o timeout while waiting for the server to answer the very first packet of the connection",
        "[w-vpn] subscription updated: 6 servers",
    }.Select((t, i) => new LogLine(i + 1, LogStart + i * 900, t)).Where(l => l.N > since)]), Json.Default.LogList);
}

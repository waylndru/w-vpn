using System.Net;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using Avalonia;
using Avalonia.Controls;
using Avalonia.Headless;
using Avalonia.Media.Imaging;
using Avalonia.Styling;
using Avalonia.Threading;
using WVpn.Core;
using WVpn.ViewModels;
using WVpn.Views;
using Page = WVpn.ViewModels.Page;

namespace WVpn.Shots;

/// <summary>Draws every page to out/shots/*.png: a look at the window without Windows.</summary>
public static class Program
{
    public static void Main(string[] args)
    {
        var dir = args[0];
        Directory.CreateDirectory(dir);
        WVpn.Program.App().UseSkia().UseHeadless(new AvaloniaHeadlessPlatformOptions { UseHeadlessDrawing = false }).SetupWithoutStarting();
        foreach (var (theme, lang) in new[] { ("dark", "ru"), ("light", "en") })
        {
            Application.Current!.RequestedThemeVariant = theme == "dark" ? ThemeVariant.Dark : ThemeVariant.Light;
            L.Use(lang);
            void Shot(string name, Fake fake, Page page = Page.Servers, Action<Shell>? then = null, int w = 980, int h = 700)
            {
                var shell = new Shell(new Api(fake), new Prefs { Theme = theme, Language = lang });
                var window = new MainWindow { DataContext = shell, Width = w, Height = h };
                shell.Visible = true;
                window.Show();
                Run(shell.Poll());
                shell.Page = page;
                Settle();
                then?.Invoke(shell);
                Settle();
                window.CaptureRenderedFrame()!.Save(Path.Combine(dir, $"{name}-{theme}.png"), new PngBitmapEncoderOptions());
                window.Close();
            }
            Shot("on", new Fake());
            Shot("off", new Fake { On = false }, w: 760, h: 520);
            Shot("blocked", new Fake { Up = false, Error = "xray: exit status 23" });
            Shot("empty", new Fake { On = false, Empty = true });
            Shot("subs", new Fake(), Page.Subscriptions);
            Shot("routes", new Fake(), Page.Routes);
            Shot("routes-own", new Fake(), Page.Routes, s => s.Routes.Choice = 3);
            Shot("json", new Fake(), then: s => Run(((ServerRow)s.Servers.Rows[1]).ConfigCommand.ExecuteAsync(null)), w: 760, h: 520);
            Shot("logs", new Fake(), Page.Logs, s => Run(s.Logs.Load()));
            Shot("settings", new Fake(), Page.Settings, h: 1950);
            Shot("add", new Fake(), then: s => s.Servers.AddCommand.Execute(null));
            Shot("delete", new Fake(), then: s => { ((ServerRow)s.Servers.Rows[2]).DeleteCommand.Execute(null); s.Say("Ссылка скопирована"); s.Say("Germany: timeout", true); });
        }
    }

    static void Settle()
    {
        for (var i = 0; i < 25; i++)
        {
            Dispatcher.UIThread.RunJobs();
            AvaloniaHeadlessPlatform.ForceRenderTimerTick();
            Thread.Sleep(20);
        }
    }

    static void Run(Task t)
    {
        while (!t.IsCompleted) { Dispatcher.UIThread.RunJobs(); Thread.Sleep(1); }
        t.GetAwaiter().GetResult();
    }
}

/// <summary>A service with made-up answers.</summary>
sealed class Fake : HttpMessageHandler
{
    public bool On = true, Up = true, Empty;
    public string Error = "";

    static readonly long Now = DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();

    protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage q, CancellationToken ct)
    {
        var body = q.RequestUri!.AbsolutePath["/api/".Length..] switch
        {
            "status" => Status(),
            "system" => $$"""
                {"version":"0.6.0","xrayVersion":"26.11.9","geo":{"geoip.dat":{"size":18146200,"modified":{{Now / 1000 - 90000}} },"geosite.dat":{"size":95398983,"modified":{{Now / 1000 - 90000}} } },
                "geoBrought":[{"file":"geosite.dat","host":"example.com","from":["Мой провайдер"],"size":4100000,"modified":{{Now / 1000 - 5000}} },{"file":"extra.dat","host":"vpn.example.org","from":["vpn.example.org"],"size":0,"modified":0}]}
                """,
            "core" => $$"""{"current":"v26.11.9","newest":"v26.12.22","updateAvailable":true,"versions":[{"version":"v26.12.22","published":{{Now / 1000}} },{"version":"v26.11.9","current":true,"local":true,"published":{{Now / 1000 - 3000000}} }]}""",
            "servers/s0/config" => """{"kind":"json","name":"x","json":{"remarks":"🇳🇱 Нидерланды","dns":{"servers":["https://1.1.1.1/dns-query"]},"inbounds":[],"outbounds":[{"tag":"proxy","protocol":"vless","settings":{"address":"192.0.2.1","port":443}}],"routing":{"rules":[{"ip":["geoip:private"],"outboundTag":"direct"}]}}}""",
            "servers" => Servers().ToJsonString(),
            "subscriptions" => Subs(),
            "traffic/history" => History(),
            "logs" => Logs(),
            "settings" => """{"mode":"tun","killSwitch":true,"proxyPort":17881,"autoTest":true,"autoTestMinutes":10,"testUrl":"https://www.gstatic.com/generate_204","userAgent":"w-vpn/1.0","sendHwid":true,"hwid":"6f1c2f0e-0000-4000-8000-000000000000","geoipUrl":"https://example.com/geoip.dat","geositeUrl":"https://example.com/geosite.dat","linkDns":{"servers":["https://1.1.1.1/dns-query"],"queryStrategy":"UseIPv4"},"linkRouting":{"domainStrategy":"IPIfNonMatch","rules":[{"type":"field","ip":["geoip:private"],"outboundTag":"direct"},{"type":"field","domain":["geosite:private"],"outboundTag":"direct"}]}}""",
            _ => "{}",
        };
        return Task.FromResult(new HttpResponseMessage(HttpStatusCode.OK) { Content = new StringContent(body, Encoding.UTF8, "application/json") });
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
        ["version"] = "0.6.0", ["enabled"] = On, ["guarded"] = On, ["selected"] = Empty ? null : Server(0),
        ["xray"] = new JsonObject { ["running"] = On && Up, ["startedAt"] = Now / 1000 - 8130, ["lastError"] = Error },
        ["traffic"] = new JsonObject { ["total"] = new JsonObject { ["up"] = 81_000_000, ["down"] = 2_410_000_000, ["upRate"] = 210_000, ["downRate"] = 5_400_000 } },
    }.ToJsonString();

    string Subs() => Empty ? """{"subscriptions":[]}""" : $$"""
        {"subscriptions":[
        {"id":"a","name":"Мой провайдер","url":"https://example.com/sub","autoUpdate":true,"intervalHours":0,"updateEvery":12,"lastUpdate":{{Now / 1000 - 5400}},"upload":8000000000,"download":61000000000,"total":214748364800,"expire":{{Now / 1000 + 3_000_000}},"supportUrl":"https://t.me/x","announce":"Работы в ночь на субботу: сервера в Германии могут быть недоступны.","servers":6},
        {"id":"b","name":"","url":"https://vpn.example.org/s/x","autoUpdate":false,"intervalHours":0,"updateEvery":0,"lastUpdate":{{Now / 1000 - 500000}},"lastError":"HTTP 502 Bad Gateway","upload":0,"download":12000000,"total":0,"expire":{{Now / 1000 - 90000}},"servers":3}]}
        """;

    static string History() => JsonSerializer.Serialize(new SpeedHistory(Now, [.. Enumerable.Range(0, 150).Select(i =>
        new Sample(Now - (149 - i) * 2000, (long)(3e6 + 2.6e6 * Math.Sin(i / 9.0) + i * 53 % 17 * 1.4e5), (long)(4e5 + 3e5 * Math.Sin(i / 5.0))))]), Json.Default.SpeedHistory);

    static string Logs() => JsonSerializer.Serialize(new LogList([.. new[]
    {
        "[w-vpn] VPN is on: 🇳🇱 Нидерланды", "2026/12/23 12:00:01.123456 [Warning] core: Xray 26.11.9 started",
        "2026/12/23 12:00:02.123456 from 198.18.0.1:51234 accepted tcp:example.com:443 [tun -> proxy]",
        "2026/12/23 12:00:03.123456 [Error] transport/internet: failed to dial tcp 203.0.113.7:443: i/o timeout while waiting for the server to answer the very first packet of the connection",
        "[w-vpn] subscription updated: 6 servers",
    }.Select((t, i) => new LogLine(i + 1, Now + i * 900, t))]), Json.Default.LogList);
}

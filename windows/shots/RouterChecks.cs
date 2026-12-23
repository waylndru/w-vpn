using System.Net;
using System.Text;
using WVpn.Core;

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
        Console.WriteLine("router checks passed");
    }
}

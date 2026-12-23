using System.Net;
using System.Net.Sockets;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;

namespace WVpn.Core;

/// <summary>A w-vpn on a router, as the window remembers it.</summary>
public sealed class Router
{
    public string Id { get; set; } = "";
    public string Name { get; set; } = "";
    /// <summary>http://host:port</summary>
    public string Address { get; set; } = "";
    public string User { get; set; } = "";
    /// <summary>Encrypted by Windows for this Windows user.</summary>
    public string Secret { get; set; } = "";
    /// <summary>Where it answered last, for when its name cannot be found: with the VPN on, names are asked for outside.</summary>
    public string LastIp { get; set; } = "";

    /// <summary>"" if there is none or Windows cannot read it: another user, another PC.</summary>
    public string Password()
    {
        try { return Encoding.UTF8.GetString(ProtectedData.Unprotect(Convert.FromBase64String(Secret), null, DataProtectionScope.CurrentUser)); }
        catch (Exception e) when (e is CryptographicException or FormatException or PlatformNotSupportedException) { return ""; }
    }

    public static string Hide(string password) =>
        Convert.ToBase64String(ProtectedData.Protect(Encoding.UTF8.GetBytes(password), null, DataProtectionScope.CurrentUser));

    /// <summary>What the user typed as http://host:port; throws, saying what is wrong with it.</summary>
    public static string Clean(string typed)
    {
        var s = typed.Trim();
        var bare = !s.Contains("://");
        if (!Uri.TryCreate(bare ? "http://" + s : s, UriKind.Absolute, out var u) || u.Host == "" || u.UserInfo != "")
            throw new ApiException(L.T("This is not an address. Example: 192.168.88.5:8080", "Это не адрес. Пример: 192.168.88.5:8080"));
        if (u.Scheme != "http")
            throw new ApiException(L.T("Only http and only the local network for now", "Пока только http и только локальная сеть"));
        // the container's own port, unless the address was copied from a browser
        var port = bare && u.IsDefaultPort && !s.Split('/')[0].EndsWith(":80") ? 8080 : u.Port;
        if (IPAddress.TryParse(u.Host.Trim('[', ']'), out var ip) && !IsPrivate(ip)) throw new ApiException(NotLocal);
        return $"http://{u.Host}:{port}";
    }

    public static string NotLocal => L.T("This address is not in a local network (10.x, 172.16–31.x, 192.168.x)",
        "Этот адрес не из локальной сети (10.x, 172.16–31.x, 192.168.x)");

    /// <summary>RFC 1918.</summary>
    public static bool IsPrivate(IPAddress ip)
    {
        if (ip.IsIPv4MappedToIPv6) ip = ip.MapToIPv4();
        if (ip.AddressFamily != AddressFamily.InterNetwork) return false;
        var b = ip.GetAddressBytes();
        return b[0] == 10 || b[0] == 172 && b[1] is >= 16 and <= 31 || b[0] == 192 && b[1] == 168;
    }
}

/// <summary>The router does not take the name and password.</summary>
public sealed class SignInException() : ApiException(L.T("Wrong name or password", "Неверное имя или пароль"));

/// <summary>
/// The way to a router: only to addresses of a local network, whatever its name leads to, and signed in.
/// The session lives in memory; a new one is made with the password when the router asks for it.
/// </summary>
public sealed class RouterLink : DelegatingHandler
{
    readonly SemaphoreSlim signing = new(1);
    readonly Uri root;
    string user, password, cookie = "";
    bool refused;

    /// <summary>The address that answered; not the UI's thread.</summary>
    public string Ip { get; private set; }

    public RouterLink(string address, string user, string password, string lastIp = "", HttpMessageHandler? inner = null)
    {
        root = new Uri(address);
        (this.user, this.password, Ip) = (user, password, lastIp);
        InnerHandler = inner ?? new SocketsHttpHandler
        {
            UseProxy = false, UseCookies = false, AllowAutoRedirect = false, ConnectCallback = Connect,
        };
    }

    public void Use(string user, string password) => (this.user, this.password, cookie, refused) = (user, password, "", false);

    async ValueTask<Stream> Connect(SocketsHttpConnectionContext c, CancellationToken ct)
    {
        using var limit = CancellationTokenSource.CreateLinkedTokenSource(ct);
        // Windows takes seconds to give up on a name; the last address is as good
        limit.CancelAfter(Ip != "" ? 1000 : 4000);
        IPAddress[] found = [];
        var known = false;
        try
        {
            found = await Dns.GetHostAddressesAsync(c.DnsEndPoint.Host, limit.Token);
            known = found.Length > 0;
        }
        catch (Exception e) when (e is SocketException or OperationCanceledException) { ct.ThrowIfCancellationRequested(); }
        found = Array.FindAll(found, Router.IsPrivate);
        if (found.Length == 0 && IPAddress.TryParse(Ip, out var last) && Router.IsPrivate(last)) found = [last];
        if (found.Length == 0)
            throw known ? new ApiException(Router.NotLocal)
                : new ApiException(L.T("This name cannot be found. Try the IP address.", "Такое имя не находится. Попробуйте IP-адрес."));

        using var reach = CancellationTokenSource.CreateLinkedTokenSource(ct);
        reach.CancelAfter(4000);
        var s = new Socket(AddressFamily.InterNetwork, SocketType.Stream, ProtocolType.Tcp) { NoDelay = true };
        try
        {
            await s.ConnectAsync(Array.ConvertAll(found, a => a.IsIPv4MappedToIPv6 ? a.MapToIPv4() : a), c.DnsEndPoint.Port, reach.Token);
            Ip = ((IPEndPoint)s.RemoteEndPoint!).Address.ToString();
            return new NetworkStream(s, true);
        }
        catch (Exception e)
        {
            s.Dispose();
            if (e is OperationCanceledException && !ct.IsCancellationRequested) throw new TimeoutException();
            throw;
        }
    }

    protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage q, CancellationToken ct)
    {
        var path = q.RequestUri!.AbsolutePath;
        var open = path is "/api/me" or "/api/login";
        // a router that was switched off leaves the connection hanging
        using var limit = CancellationTokenSource.CreateLinkedTokenSource(ct);
        if (path is "/api/status" or "/api/me") limit.CancelAfter(8000);
        else if (q.Method == HttpMethod.Get && path is not ("/api/core" or "/api/backup")) limit.CancelAfter(20000);
        try
        {
            if (!open && cookie == "") await SignIn("", limit.Token);
            var used = cookie;
            var res = await Pass(q, q.Method, q.RequestUri, q.Content, used, limit.Token);
            if (open || res.StatusCode != HttpStatusCode.Unauthorized) return res;
            res.Dispose();
            await SignIn(used, limit.Token);
            return await Pass(null, q.Method, q.RequestUri, q.Content, cookie, limit.Token);
        }
        catch (HttpRequestException e) when (e.InnerException is ApiException a) { throw a; }
        catch (OperationCanceledException e) when (!ct.IsCancellationRequested) { throw new HttpRequestException("timeout", e); }
    }

    async Task<HttpResponseMessage> Pass(HttpRequestMessage? q, HttpMethod method, Uri uri, HttpContent? body, string session, CancellationToken ct)
    {
        q ??= new HttpRequestMessage(method, uri) { Content = body };
        if (session != "") q.Headers.TryAddWithoutValidation("Cookie", session);
        var res = await base.SendAsync(q, ct);
        // changing the password brings a new session
        if (res.IsSuccessStatusCode && Session(res) is { } fresh) cookie = fresh;
        return res;
    }

    static string? Session(HttpResponseMessage r) =>
        r.Headers.TryGetValues("Set-Cookie", out var all) && all.FirstOrDefault(c => c.StartsWith("wvpn_session=")) is { } c ? c.Split(';')[0] : null;

    async Task SignIn(string stale, CancellationToken ct)
    {
        await signing.WaitAsync(ct);
        try
        {
            if (cookie != stale) return; // another request has just done it
            // asked once: every try costs the router time
            if (refused || password == "") throw new SignInException();
            var (name, pass) = (user, password);
            var body = JsonSerializer.Serialize(new LoginBody(name, pass), Json.Default.LoginBody);
            using var res = await Pass(null, HttpMethod.Post, new Uri(root, "/api/login"), new StringContent(body, Encoding.UTF8, "application/json"), "", ct);
            if (res.StatusCode == HttpStatusCode.Unauthorized)
            {
                if ((name, pass) == (user, password)) refused = true;
                throw new SignInException();
            }
            if (!res.IsSuccessStatusCode || cookie == stale) throw new ApiException($"HTTP {(int)res.StatusCode}");
        }
        finally { signing.Release(); }
    }

    /// <summary>Whether a w-vpn that this window can manage is there, and lets us in.</summary>
    public static async Task Check(Api api)
    {
        try
        {
            string version;
            try { version = (await api.Get("me", Json.Default.Me)).Version ?? ""; }
            catch (Exception e) when (e is JsonException || e.GetType() == typeof(ApiException) && e.Message.StartsWith("HTTP ")) { version = ""; }
            if (version == "") throw new ApiException(L.T("Something answers there, but it is not w-vpn", "По этому адресу отвечает не w-vpn"));
            if (Version.TryParse(version.Split('-')[0], out var v) && v < new Version(0, 5, 1))
                throw new ApiException(L.T($"The router has w-vpn {version}; this needs 0.5.1 or newer. Update the container.",
                    $"На роутере w-vpn {version}, а нужна 0.5.1 или новее. Обновите контейнер."));
            await api.Get("status", Json.Default.Status);
        }
        catch (NoServiceException) { throw new ApiException(L.T("Nothing answers at this address", "По этому адресу никто не отвечает")); }
    }
}

using System.IO.Pipes;
using System.Net;
using System.Security.Principal;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization.Metadata;

namespace WVpn.Core;

/// <summary>The service cannot be reached: not installed, stopped or restarting.</summary>
public class NoServiceException(Exception inner) : Exception(inner.Message, inner);

/// <summary>The service said no; the message is its own.</summary>
public class ApiException(string message) : Exception(message);

/// <summary>The service's HTTP API over its named pipe.</summary>
public sealed class Api
{
    readonly HttpClient http;

    public Api() : this(new SocketsHttpHandler
    {
        UseProxy = false, // the system proxy may be Xray itself
        ConnectCallback = static async (_, ct) =>
        {
            // exactly the rights the service gives; the plain constructor asks for more
            var pipe = new NamedPipeClientStream(".", "w-vpn", PipeAccessRights.ReadWrite, PipeOptions.Asynchronous,
                TokenImpersonationLevel.Anonymous, HandleInheritability.None);
            try
            {
                await pipe.ConnectAsync(1000, ct);
                return pipe;
            }
            catch
            {
                await pipe.DisposeAsync();
                throw;
            }
        },
    })
    { }

    public Api(HttpMessageHandler handler) =>
        // adding a subscription and changing a server may take long; the service has its own limits
        http = new HttpClient(handler) { BaseAddress = new Uri("http://w-vpn/api/"), Timeout = TimeSpan.FromMinutes(3) };

    public Task<T> Get<T>(string path, JsonTypeInfo<T> type) => Send(HttpMethod.Get, path, null, type);

    public Task Post(string path) => Send(HttpMethod.Post, path, "{}");
    public Task Post<B>(string path, B body, JsonTypeInfo<B> type) => Send(HttpMethod.Post, path, JsonSerializer.Serialize(body, type));
    public Task<T> Post<T>(string path, string body, JsonTypeInfo<T> type) => Send(HttpMethod.Post, path, body, type);
    public Task Put<B>(string path, B body, JsonTypeInfo<B> type) => Send(HttpMethod.Put, path, JsonSerializer.Serialize(body, type));
    public Task Delete(string path) => Send(HttpMethod.Delete, path, null);

    async Task<T> Send<T>(HttpMethod method, string path, string? body, JsonTypeInfo<T> type)
    {
        var text = await Send(method, path, body);
        return JsonSerializer.Deserialize(text, type) ?? throw new ApiException("empty answer");
    }

    async Task<string> Send(HttpMethod method, string path, string? body)
    {
        using var req = new HttpRequestMessage(method, path);
        if (body != null) req.Content = new StringContent(body, Encoding.UTF8, "application/json");
        HttpResponseMessage res;
        try
        {
            res = await http.SendAsync(req);
        }
        catch (Exception e) when (e is HttpRequestException or IOException or TimeoutException or UnauthorizedAccessException)
        {
            throw new NoServiceException(e);
        }
        using (res)
        {
            var text = await res.Content.ReadAsStringAsync();
            if (res.IsSuccessStatusCode) return text;
            string? error = null;
            try { error = JsonSerializer.Deserialize(text, Json.Default.ErrorAnswer)?.Error; } catch (JsonException) { }
            throw new ApiException(error ?? $"HTTP {(int)res.StatusCode}");
        }
    }
}

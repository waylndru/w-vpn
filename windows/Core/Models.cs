using System.Text.Json.Serialization;

namespace WVpn.Core;

// What the service answers; only the fields the window shows.

public record Status(string? Version, bool Enabled, bool Guarded, XrayStatus Xray, Server? Selected, Traffic? Traffic,
    Cpu? Cpu, List<BalancerServer>? Balancer, List<string>? BalancerPick, bool DefaultPass);
public record XrayStatus(bool Running, long StartedAt, string? LastError);
public record Traffic(Counter? Total, Dictionary<string, Counter>? Outbounds, Dictionary<string, Health>? Observatory, double MemoryMb);
/// <summary>What the observatory of Xray knows of a server; its own JSON.</summary>
public record Health(bool Alive, int Delay);
public record Cpu(bool Ok, double Router, double Xray);
public record BalancerServer(string Tag, string? Name);
public record Counter(long Up, long Down, long UpRate, long DownRate);

public record ServerList(List<Server> Servers, string? SelectedId);
public record Server(string Id, string Name, string? SubId, string? Link, string? Protocol, string? Transport,
    string? Security, string? Address, int Port, int Delay, List<int>? History, bool Testing);

public record SubscriptionList(List<Subscription> Subscriptions);
public record Subscription(string Id, string Name, string Url, string? UserAgent, bool AutoUpdate, int IntervalHours,
    int UpdateEvery, long LastUpdate, string? LastError, long Upload, long Download, long Total, long Expire,
    string? SupportUrl, string? WebPageUrl, string? Announce, int Servers)
{
    /// <summary>What it is called: without a name, the host of its address, or the address itself if it is a broken one.</summary>
    public string Title => Name != "" ? Name : Uri.TryCreate(Url, UriKind.Absolute, out var u) && u.Host != "" ? u.Host : Url;
}

public record SpeedHistory(long Now, List<Sample>? Samples);
public record Sample(long T, long Down, long Up);

public record LogList(List<LogLine>? Lines);
public record LogLine(long N, long T, string Text);

public record SystemInfo(string Version, string XrayVersion, Dictionary<string, GeoFile>? Geo, List<GeoBrought>? GeoBrought,
    string? LanIface, string? ContainerIp, string? OwnUserAgent);
public record GeoFile(long Size, long Modified);
/// <summary>A geo file that servers bring themselves; no size: not downloaded yet.</summary>
public record GeoBrought(string File, string Host, List<string>? From, long Size, long Modified);

public record CoreInfo(string? Current, string? Newest, bool UpdateAvailable, List<CoreVersion>? Versions, long CheckedAt, string? CheckError);
public record CoreVersion(string Version, bool Prerelease, long Published, bool Current, bool Local);
public record VersionBody(string Version);

public record ServerConfig(string Kind, string? Name, System.Text.Json.JsonElement Json);
public record AddResult(int Added, string? Error, List<string>? Errors);
public record ErrorAnswer(string? Error);

public record Me(string? Version);
public record LoginBody(string Username, string Password);
public record PasswordBody(string Username, string Current, string Password);
public record EnabledBody(bool Enabled);
public record IdsBody(List<string> Ids);
public record ImportBody(string Text, string Name);
public record RenameBody(string Name);
public record SubscriptionBody(string Name, string Url, string UserAgent, bool AutoUpdate, int IntervalHours);

[JsonSourceGenerationOptions(PropertyNamingPolicy = JsonKnownNamingPolicy.CamelCase)]
[JsonSerializable(typeof(Status))]
[JsonSerializable(typeof(ServerList))]
[JsonSerializable(typeof(SubscriptionList))]
[JsonSerializable(typeof(SpeedHistory))]
[JsonSerializable(typeof(LogList))]
[JsonSerializable(typeof(SystemInfo))]
[JsonSerializable(typeof(AddResult))]
[JsonSerializable(typeof(ErrorAnswer))]
[JsonSerializable(typeof(Me))]
[JsonSerializable(typeof(LoginBody))]
[JsonSerializable(typeof(PasswordBody))]
[JsonSerializable(typeof(EnabledBody))]
[JsonSerializable(typeof(IdsBody))]
[JsonSerializable(typeof(ImportBody))]
[JsonSerializable(typeof(RenameBody))]
[JsonSerializable(typeof(SubscriptionBody))]
[JsonSerializable(typeof(CoreInfo))]
[JsonSerializable(typeof(VersionBody))]
[JsonSerializable(typeof(ServerConfig))]
[JsonSerializable(typeof(Prefs))]
[JsonSerializable(typeof(System.Text.Json.Nodes.JsonObject))]
public partial class Json : JsonSerializerContext;

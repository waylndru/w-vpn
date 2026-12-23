using System.Text.Json.Serialization;

namespace WVpn.Core;

// What the service answers; only the fields the window shows.

public record Status(string? Version, bool Enabled, bool Guarded, XrayStatus Xray, Server? Selected, Traffic? Traffic);
public record XrayStatus(bool Running, long StartedAt, string? LastError);
public record Traffic(Counter? Total);
public record Counter(long Up, long Down, long UpRate, long DownRate);

public record ServerList(List<Server> Servers, string? SelectedId);
public record Server(string Id, string Name, string? SubId, string? Link, string? Protocol, string? Transport,
    string? Security, int Delay, List<int>? History, bool Testing);

public record SubscriptionList(List<Subscription> Subscriptions);
public record Subscription(string Id, string Name, string Url, string? UserAgent, bool AutoUpdate, int IntervalHours,
    int UpdateEvery, long LastUpdate, string? LastError, long Upload, long Download, long Total, long Expire,
    string? SupportUrl, string? WebPageUrl, string? Announce, int Servers);

public record SpeedHistory(long Now, List<Sample>? Samples);
public record Sample(long T, long Down, long Up);

public record LogList(List<LogLine>? Lines);
public record LogLine(long N, long T, string Text);

public record SystemInfo(string Version, string XrayVersion);
public record AddResult(int Added, string? Error);
public record ErrorAnswer(string? Error);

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
[JsonSerializable(typeof(EnabledBody))]
[JsonSerializable(typeof(IdsBody))]
[JsonSerializable(typeof(ImportBody))]
[JsonSerializable(typeof(RenameBody))]
[JsonSerializable(typeof(SubscriptionBody))]
[JsonSerializable(typeof(Prefs))]
[JsonSerializable(typeof(System.Text.Json.Nodes.JsonObject))]
public partial class Json : JsonSerializerContext;

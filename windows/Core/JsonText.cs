using System.Text;
using System.Text.Json;

namespace WVpn.Core;

public static class JsonText
{
    /// <summary>Indents JSON without touching a character of its values.</summary>
    public static string Pretty(string s)
    {
        var o = new StringBuilder(s.Length * 2);
        var depth = 0;
        void Line() => o.Append('\n').Append(' ', depth * 2);
        for (var i = 0; i < s.Length; i++)
        {
            var c = s[i];
            switch (c)
            {
                case '"':
                    var from = i++;
                    while (i < s.Length && s[i] != '"') i += s[i] == '\\' ? 2 : 1;
                    o.Append(s, from, Math.Min(i + 1, s.Length) - from);
                    break;
                case '{' or '[':
                    var next = i + 1;
                    while (next < s.Length && char.IsWhiteSpace(s[next])) next++;
                    o.Append(c);
                    if (next < s.Length && s[next] is '}' or ']') { o.Append(s[next]); i = next; }
                    else { depth++; Line(); }
                    break;
                case '}' or ']': depth--; Line(); o.Append(c); break;
                case ',': o.Append(c); Line(); break;
                case ':': o.Append(": "); break;
                default: if (!char.IsWhiteSpace(c)) o.Append(c); break;
            }
        }
        return o.ToString();
    }

    /// <summary>What is wrong with the text, "" if it is JSON.</summary>
    public static string Flaw(string s)
    {
        try
        {
            using var d = JsonDocument.Parse(s);
            return "";
        }
        catch (JsonException e) { return L.T($"A mistake in line {e.LineNumber + 1}", $"Ошибка в строке {e.LineNumber + 1}"); }
    }

    /// <summary>Throws, saying where, if the text is not a JSON object.</summary>
    public static void Check(string s, string what = "JSON")
    {
        try
        {
            using var d = JsonDocument.Parse(s);
            if (d.RootElement.ValueKind == JsonValueKind.Object) return;
        }
        catch (JsonException e)
        {
            throw new ApiException(L.T($"{what}: a mistake in line {e.LineNumber + 1}", $"{what}: ошибка в строке {e.LineNumber + 1}"));
        }
        throw new ApiException(L.T($"{what} must be an object in braces", $"{what}: нужен объект в фигурных скобках"));
    }
}

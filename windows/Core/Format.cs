using System.Globalization;

namespace WVpn.Core;

public static class Format
{
    static string N(double v, int digits) => v.ToString("F" + digits, CultureInfo.InvariantCulture);

    public static string Bytes(double n)
    {
        string[] units = L.Ru ? ["Б", "КБ", "МБ", "ГБ", "ТБ"] : ["B", "KB", "MB", "GB", "TB"];
        var i = 0;
        for (; n >= 1024 && i < units.Length - 1; i++) n /= 1024;
        return $"{N(n, n >= 100 || i == 0 ? 0 : 1)} {units[i]}";
    }

    /// <summary>In bits, which people compare with what their provider promises.</summary>
    public static string Speed(double bytes)
    {
        var b = bytes * 8;
        if (b >= 1e9) return $"{N(b / 1e9, 2)} {L.T("Gbit/s", "Гбит/с")}";
        if (b >= 1e6) return $"{N(b / 1e6, 1)} {L.T("Mbit/s", "Мбит/с")}";
        return $"{N(b / 1e3, 0)} {L.T("kbit/s", "кбит/с")}";
    }

    /// <summary>The last second of the year 9999, the end of .NET's calendar.</summary>
    static readonly long Last = DateTimeOffset.MaxValue.ToUnixTimeSeconds();

    // out of the calendar it would throw, and take the whole page along
    static DateTimeOffset At(long unix) => DateTimeOffset.FromUnixTimeSeconds(Math.Clamp(unix, DateTimeOffset.MinValue.ToUnixTimeSeconds(), Last));

    public static string Duration(long since)
    {
        var t = DateTimeOffset.UtcNow - At(since);
        if (t < TimeSpan.Zero) t = TimeSpan.Zero;
        if (t.TotalDays >= 1) return L.T($"{(int)t.TotalDays}d {t.Hours}h", $"{(int)t.TotalDays} д {t.Hours} ч");
        return $"{t.Hours:00}:{t.Minutes:00}:{t.Seconds:00}";
    }

    public static string Ago(long unix)
    {
        if (unix == 0) return L.T("never", "никогда");
        var s = DateTimeOffset.UtcNow.ToUnixTimeSeconds() - unix;
        if (s < 60) return L.T("just now", "только что");
        if (s < 3600) return L.T($"{s / 60} min ago", $"{s / 60} мин назад");
        if (s < 86400) return L.T($"{s / 3600} h ago", $"{s / 3600} ч назад");
        return L.T($"{s / 86400} d ago", $"{s / 86400} дн назад");
    }

    public static string Date(long unix) => At(unix).LocalDateTime.ToString("d MMM yyyy", L.Culture);

    /// <summary>The hour, and the day if it is not today.</summary>
    public static string Time(long unix)
    {
        var t = At(unix).LocalDateTime;
        return t.ToString(t.Date == DateTime.Today ? "HH:mm" : "d MMM, HH:mm", L.Culture);
    }

    /// <summary>
    /// When a subscription ends, and whether it has. The number is the panel's own: nothing, one below zero and one
    /// beyond the calendar (milliseconds, or "never" as a huge number) mean no end date.
    /// </summary>
    public static (string Text, bool Ended) Expiry(long unix)
    {
        if (unix <= 0 || unix > Last) return ("", false);
        var ended = unix < DateTimeOffset.UtcNow.ToUnixTimeSeconds();
        return ((ended ? L.T("ended ", "закончилась ") : L.T("until ", "до ")) + Date(unix), ended);
    }

    public static string Servers(int n)
    {
        if (!L.Ru) return n == 1 ? "1 server" : $"{n} servers";
        var (d, h) = (n % 10, n % 100);
        return $"{n} " + (d == 1 && h != 11 ? "сервер" : d is >= 2 and <= 4 && (h < 12 || h > 14) ? "сервера" : "серверов");
    }
}

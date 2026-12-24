using System.Text.Json;
using Microsoft.Win32;

namespace WVpn.Core;

/// <summary>What belongs to the window rather than to the VPN; one file per Windows user.</summary>
public sealed class Prefs
{
    public string Theme { get; set; } = "";    // "", "dark", "light"
    public string Language { get; set; } = ""; // "", "en", "ru"
    public List<Router> Routers { get; set; } = [];

    /// <summary>Only the tests put it elsewhere.</summary>
    public static string Dir { get; set; } = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "w-vpn");
    static string File => Path.Combine(Dir, "window.json");

    bool unread;      // the file is there, but could not be read: what is in it must not be lost
    string kept = ""; // where a damaged file went

    /// <summary>Saving went wrong: what to tell the user.</summary>
    public event Action<string>? Failed;

    public static Prefs Load() => Read(10) ?? new() { unread = true };

    /// <summary>What to tell the user about the file itself, once.</summary>
    public string Trouble()
    {
        var file = kept;
        kept = "";
        return file == "" ? "" : L.T($"The list of routers and the look of the window could not be read, the file is damaged. It is kept as {file}",
            $"Список роутеров и вид окна не прочитались, файл повреждён. Он сохранён как {file}");
    }

    /// <summary>Null if the file is there and has to stay as it is: another program holds it, or there are no rights to it.</summary>
    static Prefs? Read(int tries)
    {
        while (true)
        {
            try
            {
                var p = JsonSerializer.Deserialize(System.IO.File.ReadAllText(File), Json.Default.Prefs) ?? throw new JsonException();
                p.Routers ??= [];
                return p;
            }
            catch (Exception e) when (e is FileNotFoundException or DirectoryNotFoundException) { return new(); }
            catch (JsonException) { return Aside() is { } name ? new() { kept = name } : null; }
            catch (Exception e) when (e is IOException or UnauthorizedAccessException)
            {
                if (--tries <= 0) return null;
                Thread.Sleep(50); // an antivirus lets go of it soon
            }
        }
    }

    /// <summary>A damaged file may still be mended by hand; an older one of these is kept, too.</summary>
    static string? Aside()
    {
        try
        {
            var name = File + ".bad";
            for (var n = 2; System.IO.File.Exists(name); n++) name = $"{File}.bad{n}";
            System.IO.File.Move(File, name);
            return name;
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) { return null; }
    }

    public bool Save()
    {
        try
        {
            if (unread)
            {
                var was = Read(1) ?? throw new IOException(L.T("the file is in use or closed to you", "файл занят или закрыт для вас"));
                Routers.InsertRange(0, was.Routers.FindAll(r => !Routers.Exists(o => o.Id == r.Id)));
                if (Theme == "") Theme = was.Theme;
                if (Language == "") Language = was.Language;
                (unread, kept) = (false, was.kept);
            }
            Directory.CreateDirectory(Dir);
            // aside first, and down to the disk: a power cut must not cost the list of routers
            using (var f = new FileStream(File + ".new", FileMode.Create, FileAccess.Write, FileShare.None))
            {
                f.Write(JsonSerializer.SerializeToUtf8Bytes(this, Json.Default.Prefs));
                f.Flush(true);
            }
            for (var tries = 5; ; tries--)
            {
                try
                {
                    System.IO.File.Move(File + ".new", File, true);
                    return true;
                }
                catch (Exception e) when (tries > 1 && e is (IOException or UnauthorizedAccessException)) { Thread.Sleep(50); }
            }
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException)
        {
            Failed?.Invoke(L.T("The window's own settings were not saved: ", "Настройки самого окна не сохранились: ") + e.Message);
            return false;
        }
    }
}

/// <summary>Opening in the tray when the user signs in to Windows.</summary>
public static class Autostart
{
    const string Key = @"Software\Microsoft\Windows\CurrentVersion\Run";

    public static bool On
    {
        get
        {
            if (!OperatingSystem.IsWindows()) return false;
            using var k = Registry.CurrentUser.OpenSubKey(Key);
            return k?.GetValue("w-vpn") != null;
        }
        set
        {
            if (!OperatingSystem.IsWindows()) return;
            using var k = Registry.CurrentUser.CreateSubKey(Key);
            if (value) k.SetValue("w-vpn", $"\"{Installed.WindowExe}\" --tray");
            else k.DeleteValue("w-vpn", false);
        }
    }
}

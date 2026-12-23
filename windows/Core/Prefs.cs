using System.Text.Json;
using Microsoft.Win32;

namespace WVpn.Core;

/// <summary>What belongs to the window rather than to the VPN; one file per Windows user.</summary>
public sealed class Prefs
{
    public string Theme { get; set; } = "";    // "", "dark", "light"
    public string Language { get; set; } = ""; // "", "en", "ru"
    public List<Router> Routers { get; set; } = [];

    public static string Dir => Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "w-vpn");
    static string File => Path.Combine(Dir, "window.json");

    public static Prefs Load()
    {
        try { return JsonSerializer.Deserialize(System.IO.File.ReadAllText(File), Json.Default.Prefs) ?? new(); }
        catch (Exception e) when (e is IOException or JsonException or UnauthorizedAccessException) { return new(); }
    }

    public void Save()
    {
        try
        {
            Directory.CreateDirectory(Dir);
            // aside first: a power cut must not cost the list of routers
            System.IO.File.WriteAllText(File + ".new", JsonSerializer.Serialize(this, Json.Default.Prefs));
            System.IO.File.Move(File + ".new", File, true);
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) { }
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

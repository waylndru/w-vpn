using System.ComponentModel;
using System.Diagnostics;
using Microsoft.Win32;

namespace WVpn.Core;

/// <summary>The installed copy of the app and its service.</summary>
public static class Installed
{
    public static string Dir => Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles), "w-vpn");
    public static string WindowExe => Path.Combine(Dir, "w-vpn.exe");

    static string Here => Path.GetDirectoryName(Environment.ProcessPath) ?? "";

    /// <summary>This window runs from the installed copy, not from an unpacked archive.</summary>
    public static bool IsThis => string.Equals(Here, Dir, StringComparison.OrdinalIgnoreCase);

    public static bool HasService
    {
        get
        {
            if (!OperatingSystem.IsWindows()) return true;
            using var k = Registry.LocalMachine.OpenSubKey(@"SYSTEM\CurrentControlSet\Services\w-vpn");
            return k != null;
        }
    }

    /// <summary>
    /// Installs this copy, or starts the service again. Windows asks the user first; false if they declined
    /// or it failed, which the service program tells itself.
    /// </summary>
    public static async Task<bool> Install()
    {
        try
        {
            using var p = Process.Start(new ProcessStartInfo(Path.Combine(Here, "w-vpn-service.exe"), "install --window")
            { UseShellExecute = true, Verb = "runas", WindowStyle = ProcessWindowStyle.Hidden });
            if (p == null) return false;
            await p.WaitForExitAsync();
            return p.ExitCode == 0;
        }
        catch (Win32Exception) { return false; }
    }

    public static void OpenLink(string? url)
    {
        // it comes from a subscription: only ever a web page or a chat, never a program
        if (Uri.TryCreate(url, UriKind.Absolute, out var u) && u.Scheme is "https" or "http" or "tg")
            try { Process.Start(new ProcessStartInfo(u.AbsoluteUri) { UseShellExecute = true })?.Dispose(); }
            catch (Win32Exception) { }
    }
}

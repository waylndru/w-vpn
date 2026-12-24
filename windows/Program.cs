using System.Diagnostics;
using System.Diagnostics.CodeAnalysis;
using System.Reflection;
using Avalonia;
using Avalonia.Media;
using WVpn.Core;

namespace WVpn;

public static class Program
{
    const string ShowName = "w-vpn-show", QuitName = "w-vpn-quit"; // of this Windows session

    /// <summary>The program was started once more: the user wants to see the window.</summary>
    public static event Action? Asked;
    /// <summary>Another copy takes over.</summary>
    public static event Action? MustQuit;

    const string TakeOver = "--takeover=";
    /// <summary>The service's version another copy handed over to this one for, null if none did.</summary>
    public static string? TookOverFor { get; private set; }

    static EventWaitHandle? show, quit;

    [STAThread]
    public static void Main(string[] args)
    {
        TookOverFor = args.FirstOrDefault(a => a.StartsWith(TakeOver))?[TakeOver.Length..];
        if (OperatingSystem.IsWindows())
        {
            show = new EventWaitHandle(false, EventResetMode.AutoReset, ShowName, out var first);
            quit = new EventWaitHandle(false, EventResetMode.AutoReset, QuitName);
            if (!first)
            {
                if (Installed.IsThis && TookOverFor == null)
                {
                    show.Set();
                    return;
                }
                quit.Set(); // an unpacked newer copy, or the one just installed: the running one goes
            }
            new Thread(() =>
            {
                if (!first)
                {
                    // time for the old one to hear it; if it went by itself, the signal would be left for us
                    Thread.Sleep(1500);
                    quit.Reset();
                }
                var both = new WaitHandle[] { show, quit };
                while (true)
                    if (WaitHandle.WaitAny(both) == 0) Asked?.Invoke();
                    else MustQuit?.Invoke();
            }) { IsBackground = true }.Start();
        }
        AppDomain.CurrentDomain.UnhandledException += (_, e) => Note("crash: " + Where(e.ExceptionObject as Exception));
        TaskScheduler.UnobservedTaskException += (_, e) => Note(Where(e.Exception));
        App().StartWithClassicDesktopLifetime(args);
    }

    /// <summary>
    /// Loads every assembly now. .NET reads them out of our own exe by its path when they are first needed, and
    /// after an update there is another program at that path.
    /// </summary>
    [UnconditionalSuppressMessage("Trimming", "IL2026", Justification = "a reference that was trimmed away is skipped")]
    public static void LoadAll()
    {
        var seen = new HashSet<string>();
        var next = new Queue<Assembly>([typeof(Program).Assembly]);
        while (next.TryDequeue(out var a))
            foreach (var name in a.GetReferencedAssemblies())
                if (seen.Add(name.Name ?? ""))
                    try { next.Enqueue(Assembly.Load(name)); }
                    catch (Exception e) when (e is IOException or BadImageFormatException) { }
    }

    /// <summary>What and where, without the messages: they may name an address or quote a key.</summary>
    public static string Where(Exception? e)
    {
        var all = new List<string>();
        for (; e != null; e = e.InnerException) all.Add($"{e.GetType()} 0x{e.HResult:x8}{Environment.NewLine}{e.StackTrace}");
        return string.Join(Environment.NewLine, all);
    }

    /// <summary>What went wrong in the window itself: %LocalAppData%\w-vpn\window.log, never longer than 64 KB.</summary>
    public static void Note(string text)
    {
        try
        {
            var f = new FileInfo(Path.Combine(Prefs.Dir, "window.log"));
            f.Directory!.Create();
            if (f.Exists && f.Length > 64 << 10) f.Delete();
            File.AppendAllText(f.FullName, $"{DateTime.Now:s} {text}{Environment.NewLine}");
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) { }
    }

    public static AppBuilder App() => AppBuilder.Configure<App>().UsePlatformDetect().With(new Win32PlatformOptions
    {
        RenderingMode = OperatingSystem.IsWindows() && !Graphics.HasCard ? [Win32RenderingMode.Software] : [Win32RenderingMode.AngleEgl, Win32RenderingMode.Software],
        // the others let the frame of a window run ahead of its content while it is resized
        CompositionMode = [Win32CompositionMode.RedirectionSurface],
    }).With(new FontManagerOptions
    {
        DefaultFamilyName = "avares://w-vpn/Assets/Fonts#Onest",
        // Windows' emoji font has no flags, and server names are full of them
        FontFallbacks = [new FontFallback { FontFamily = new FontFamily("avares://w-vpn/Assets/Fonts#Twemoji Mozilla"), UnicodeRange = UnicodeRange.Parse("U+1F1E6-1F1FF") }],
    });

    public static bool StartInstalled(string service, bool tray)
    {
        try { return Process.Start(new ProcessStartInfo(Installed.WindowExe, TakeOver + service + (tray ? " --tray" : "")) { UseShellExecute = false }) != null; }
        catch (Exception e) // whatever it is, the window has to go on
        {
            Note("starting the installed copy: " + e.Message);
            return false;
        }
    }
}

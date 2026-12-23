using System.Runtime.InteropServices;
using Avalonia;
using Avalonia.Animation.Easings;
using Avalonia.Controls;
using Avalonia.Threading;
using Avalonia.VisualTree;

namespace WVpn.Controls;

/// <summary>The motion of the web interface (web/src/lib/motion.js, style.css): the same durations and curves.</summary>
public static class Motion
{
    /// <summary>Milliseconds: press and hover; pop-ups, fades, pages; opening in height; the lens and connecting.</summary>
    public const double Fast = 120, Mid = 220, Reveal = 320, Slow = 420;

    public static readonly Easing Ease = new SplineEasing(0.2, 0.8, 0.2, 1);
    /// <summary>A slight overshoot, then it settles.</summary>
    public static readonly Easing Spring = new SplineEasing(0.34, 1.3, 0.64, 1);

    [DllImport("user32.dll", EntryPoint = "SystemParametersInfoW")]
    [return: MarshalAs(UnmanagedType.Bool)]
    static extern bool SystemParametersInfo(uint action, uint param, ref int value, uint flags);

    /// <summary>False when "Animation effects" are off in Windows; a browser asks the same (prefers-reduced-motion).</summary>
    public static bool Allowed
    {
        get
        {
            var on = 1;
            return !OperatingSystem.IsWindows() || !SystemParametersInfo(0x1042, 0, ref on, 0) || on != 0;
        }
    }

    /// <summary>Calls step with the time gone, in ms, before every frame until it returns false.</summary>
    public static void Run(Visual v, Func<double, bool> step)
    {
        TimeSpan? from = null;
        void Frame(TimeSpan now)
        {
            from ??= now;
            if (step((now - from.Value).TotalMilliseconds)) TopLevel.GetTopLevel(v)?.RequestAnimationFrame(Frame);
        }
        TopLevel.GetTopLevel(v)?.RequestAnimationFrame(Frame);
    }

    /// <summary>Does it once the size has stopped changing; a call before that puts it off.</summary>
    public static void Calm(Visual v, ref IDisposable? wait, Action then)
    {
        wait?.Dispose();
        wait = DispatcherTimer.RunOnce(() => { if (v.IsAttachedToVisualTree()) then(); }, TimeSpan.FromMilliseconds(180));
    }

    /// <summary>A part of a time line eased by itself, as between two CSS keyframes.</summary>
    public static double Part(double t, double from, double to) => Ease.Ease(Math.Clamp((t - from) / (to - from), 0, 1));
}

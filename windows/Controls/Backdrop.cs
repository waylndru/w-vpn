using Avalonia;
using Avalonia.Controls;
using Avalonia.Media;
using Avalonia.Media.Imaging;
using Avalonia.Platform;
using Avalonia.Rendering.SceneGraph;
using Avalonia.Skia;
using Avalonia.Styling;
using Avalonia.VisualTree;
using SkiaSharp;

namespace WVpn.Controls;

/// <summary>
/// The logo's arrows flying behind everything: web/src/components/ArrowField.svelte, number for number. Two moods:
/// flight (dark), few big arrows rising in depth; weave (light), many small ones crossing on the diagonals, each cutting
/// a gap in the one below. 30 frames a second; nothing while the window is hidden, a still picture without animations.
/// The glass shows a blurred copy, made at a quarter of the size: that is what keeps the blur cheap.
/// </summary>
public sealed class Backdrop : Control
{
    sealed record Depth(double Size, double Speed, double Alpha);
    sealed record Mood(SKColor Ground, SKColor[] Colors, Depth[] Depths, double MinLen, double MaxLen, double PerArea, int Min, int Max,
        Func<Random, double> Heading, double Shaft, double Tail, float Outline, double FadeIn);
    record struct Arrow(Depth Depth, double Len, SKColor Color, double Angle, double Turn, double Speed, double Age, double X, double Y, double Rank, bool Shown);

    static readonly SKColor Light = new(74, 163, 234), Middle = new(31, 95, 174);
    static readonly Mood Flight = new(new(6, 13, 26), [Light, Middle, new(44, 92, 160)], [new(0.6, 16, 0.24), new(1, 26, 0.34), new(1.6, 40, 0.44)],
        130, 240, 80000, 7, 18, r => -Math.PI / 2 + (r.NextDouble() * 2 - 1) * (Math.PI / 3), 0.16, 0, 0, 0);
    static readonly Mood Weave = new(new(246, 249, 254), [Light, Middle, new(120, 186, 240)], [new(0.8, 22, 0.75), new(1, 28, 0.85), new(1.2, 34, 0.95)],
        38, 70, 24000, 16, 64, r => Math.PI / 4 * (1 + 2 * r.Next(4)) + (r.NextDouble() * 2 - 1) * 0.2, 0.22, 0.45, 3, 1.2);

    const double FrameMs = 1000 / 30.0 - 2; // a little less, or every third frame of a 60 Hz screen comes late
    const int Shrink = 4;
    readonly Random rnd = new();
    Mood mood = Flight;
    Arrow[] arrows = [];
    // The arrows fly over a field wider than the window, and the window looks at a part of it: resizing it shows more or
    // less of the same flight. None is made or taken away where it can be seen.
    const double Beyond = 300;
    Rect field;
    double share = 1; // a big window shows only a part of them, as the web, which has at most mood.Max
    WriteableBitmap? blurred;
    SKImage? ground; // what does not move: painted once per size; a frame on its way may still hold the last one, so no Dispose
    Window? window;
    int run; // the loop in progress; another number ends it

    /// <summary>The blurred copy, over the whole of the backdrop.</summary>
    public IImage? Blurred => blurred;
    public event Action? Changed;
    /// <summary>Changed comes 30 times a second.</summary>
    public bool Moving => moving;
    public static Backdrop? Of(Visual v) => TopLevel.GetTopLevel(v)?.GetVisualDescendants().OfType<Backdrop>().FirstOrDefault();

    public Backdrop() => ActualThemeVariantChanged += (_, _) => Fill(true);

    protected override void OnAttachedToVisualTree(VisualTreeAttachmentEventArgs e)
    {
        base.OnAttachedToVisualTree(e);
        window = TopLevel.GetTopLevel(this) as Window;
        if (window != null) { window.PropertyChanged += WindowChanged; window.Activated += Wake; }
        Fill(true);
        Start();
    }

    protected override void OnDetachedFromVisualTree(VisualTreeAttachmentEventArgs e)
    {
        base.OnDetachedFromVisualTree(e);
        if (window != null) { window.PropertyChanged -= WindowChanged; window.Activated -= Wake; }
        window = null;
        run++;
    }

    protected override void OnSizeChanged(SizeChangedEventArgs e)
    {
        base.OnSizeChanged(e);
        Fill(false);
        Motion.Calm(this, ref calm, Paint);
    }

    IDisposable? calm;
    // while the window is being stretched, so is the ground; it has nothing in it that would show that
    void Paint() { ground = Still(mood, Bounds.Size); Redraw(); }

    void WindowChanged(object? s, AvaloniaPropertyChangedEventArgs e)
    {
        if (e.Property == Window.WindowStateProperty || e.Property == IsVisibleProperty) Start();
    }

    bool moving;
    void Wake(object? s, EventArgs e) { if (moving != Motion.Allowed) Start(); }

    void Start()
    {
        var mine = ++run;
        moving = false;
        if (window is not { IsVisible: true } || window.WindowState == WindowState.Minimized || !Motion.Allowed) return;
        moving = true;
        var last = 0.0;
        Motion.Run(this, now =>
        {
            if (mine != run) return false;
            if (now - last < FrameMs) return true;
            Step(Math.Min((now - last) / 1000, 0.1));
            last = now;
            Redraw();
            return true;
        });
    }

    void Fill(bool anew)
    {
        mood = ActualThemeVariant == ThemeVariant.Light ? Weave : Flight;
        var (w, h) = (Bounds.Width, Bounds.Height);
        if (w < 1 || h < 1) return;
        var need = new Rect(-Beyond, -Beyond, w + 2 * Beyond, h + 2 * Beyond);
        var was = anew ? default : field;
        field = anew ? need : field.Union(need);
        share = Math.Min(1, mood.Max * mood.PerArea / (w * h));
        if (anew || ground == null) ground = Still(mood, Bounds.Size);
        if (anew) arrows = [];
        if (field != was)
        {
            // as many over every part of the field; the new ones lie in the part that is new
            var more = Math.Max(0, (int)Math.Round(field.Width * field.Height / mood.PerArea) - arrows.Length);
            // far ones first, so near ones pass over them
            arrows = [.. arrows.Concat(Enumerable.Range(0, more).Select(_ => Spawn(null, was))).OrderBy(a => a.Depth.Size)];
        }
        Redraw();
    }

    double Between(double a, double b) => a + rnd.NextDouble() * (b - a);

    /// <summary>Without a depth: already somewhere in the field, but not in the part that has its arrows. With one: it flies in from outside, aimed at a point inside.</summary>
    Arrow Spawn(Depth? depth, Rect not = default)
    {
        var d = depth ?? mood.Depths[rnd.Next(mood.Depths.Length)];
        var rank = rnd.NextDouble();
        var a = new Arrow(d, Between(mood.MinLen, mood.MaxLen) * d.Size, mood.Colors[rnd.Next(mood.Colors.Length)], mood.Heading(rnd),
            Between(-0.012, 0.012), d.Speed * Between(0.8, 1.2), depth == null ? 99 : 0, 0, 0, rank, rank < share);
        Point At(double edge) => new(field.X + Between(edge, 1 - edge) * field.Width, field.Y + Between(edge, 1 - edge) * field.Height);
        if (depth == null)
        {
            var p = At(0);
            while (not.Contains(p)) p = At(0);
            return a with { X = p.X, Y = p.Y };
        }
        var (to, back) = (At(0.1), new Vector(Math.Cos(a.Angle), Math.Sin(a.Angle)));
        var from = to - back * (Math.Sqrt(field.Width * field.Width + field.Height * field.Height) * 0.6 + a.Len);
        while (field.Contains(from)) from -= back * 100;
        return a with { X = from.X, Y = from.Y };
    }

    /// <summary>All of it is out of the window.</summary>
    static bool Away(Arrow a, Size window)
    {
        var far = a.Len * 1.1;
        return a.X < -far || a.Y < -far || a.X > window.Width + far || a.Y > window.Height + far;
    }

    void Step(double dt)
    {
        var margin = mood.MaxLen * 1.8;
        for (var i = 0; i < arrows.Length; i++)
        {
            var a = arrows[i];
            var angle = a.Angle + a.Turn * dt;
            var (dx, dy) = (Math.Cos(angle), Math.Sin(angle));
            var shown = Away(a, Bounds.Size) ? a.Rank < share : a.Shown;
            a = a with { Age = a.Age + dt, Shown = shown, Angle = angle, X = a.X + dx * a.Speed * dt, Y = a.Y + dy * a.Speed * dt };
            var gone = dy < 0 && a.Y < field.Y - margin || dy > 0 && a.Y > field.Bottom + margin || dx < 0 && a.X < field.X - margin || dx > 0 && a.X > field.Right + margin;
            arrows[i] = gone ? Spawn(a.Depth) : a;
        }
    }

    void Redraw()
    {
        Blur();
        InvalidateVisual();
        Changed?.Invoke();
    }

    /// <summary>backdrop-filter: blur() saturate() brightness() of the web's glass.</summary>
    void Blur()
    {
        var (w, h) = ((int)Math.Ceiling(Bounds.Width / Shrink), (int)Math.Ceiling(Bounds.Height / Shrink));
        var info = new SKImageInfo(w, h, SKColorType.Bgra8888, SKAlphaType.Premul);
        using var small = SKSurface.Create(info);
        small.Canvas.Scale((float)(w / Bounds.Width), (float)(h / Bounds.Height));
        Draw(small.Canvas, mood, ground!, arrows, Bounds.Size);
        using var picture = small.Snapshot();

        var dark = mood == Flight;
        var (sigma, s, b) = dark ? (5f, 1.85f, 1.06f) : (6f, 1.9f, 1f);
        float r = 0.213f * (1 - s), g = 0.715f * (1 - s), l = 0.072f * (1 - s);
        using var colour = SKColorFilter.CreateColorMatrix([
            (r + s) * b, g * b, l * b, 0, 0,
            r * b, (g + s) * b, l * b, 0, 0,
            r * b, g * b, (l + s) * b, 0, 0,
            0, 0, 0, 1, 0]);
        using var soft = SKImageFilter.CreateBlur(sigma / Shrink, sigma / Shrink, SKShaderTileMode.Clamp);
        using var filter = SKImageFilter.CreateColorFilter(colour, soft);
        using var paint = new SKPaint { ImageFilter = filter };
        // a new one each time: the last may be on its way to the screen, and lives until it is there
        var next = new WriteableBitmap(new PixelSize(w, h), new Vector(96, 96), PixelFormat.Bgra8888, AlphaFormat.Premul);
        using (var pixels = next.Lock())
        using (var to = SKSurface.Create(info, pixels.Address, pixels.RowBytes))
            to.Canvas.DrawImage(picture, 0, 0, paint);
        blurred?.Dispose();
        blurred = next;
    }

    public override void Render(DrawingContext ctx)
    {
        if (ground != null) ctx.Custom(new Picture(mood, ground, [.. arrows], Bounds.Size));
    }

    sealed class Picture(Mood mood, SKImage ground, Arrow[] arrows, Size size) : ICustomDrawOperation
    {
        public Rect Bounds => new(size);
        public bool HitTest(Point p) => false;
        public bool Equals(ICustomDrawOperation? other) => ReferenceEquals(this, other);
        public void Dispose() { }

        public void Render(ImmediateDrawingContext ctx)
        {
            if (ctx.TryGetFeature<ISkiaSharpApiLeaseFeature>() is not { } skia) return;
            using var lease = skia.Lease();
            var canvas = lease.SkCanvas;
            canvas.Save();
            canvas.ClipRect(new SKRect(0, 0, (float)size.Width, (float)size.Height));
            Draw(canvas, mood, ground, arrows, size);
            canvas.Restore();
        }
    }

    static SKImage Still(Mood mood, Size size)
    {
        var (w, h) = ((int)Math.Ceiling(size.Width), (int)Math.Ceiling(size.Height));
        using var on = SKSurface.Create(new SKImageInfo(w, h, SKColorType.Bgra8888, SKAlphaType.Opaque));
        on.Canvas.Clear(mood.Ground);
        if (mood == Flight)
        {
            // two faint, wide pools of light
            Pool(on.Canvas, w, h, 0.75f * w, -0.15f * h, 1400, 800, Light, 0.07);
            Pool(on.Canvas, w, h, -0.1f * w, 1.1f * h, 1100, 700, Middle, 0.08);
        }
        return on.Snapshot();
    }

    static void Draw(SKCanvas c, Mood mood, SKImage ground, Arrow[] arrows, Size size)
    {
        c.DrawImage(ground, new SKRect(0, 0, (float)size.Width, (float)size.Height));
        foreach (var a in arrows)
        {
            var fade = mood.FadeIn > 0 ? Math.Min(1, a.Age / mood.FadeIn) : 1;
            var alpha = a.Depth.Alpha * fade * fade * (3 - 2 * fade);
            if (alpha <= 0 || !a.Shown || Away(a, size)) continue;
            c.Save();
            c.Translate((float)a.X, (float)a.Y);
            c.RotateRadians((float)a.Angle);
            using var shape = Shape((float)a.Len, (float)(a.Len * mood.Shaft));
            if (mood.Outline > 0)
            {
                // the ground's colour around it cuts a clean gap in whatever it crosses
                using var gap = new SKPaint { IsAntialias = true, Style = SKPaintStyle.Stroke, StrokeWidth = mood.Outline * 2, StrokeJoin = SKStrokeJoin.Round, Color = Of(mood.Ground, fade) };
                c.DrawPath(shape, gap);
            }
            using var along = SKShader.CreateLinearGradient(new SKPoint((float)-a.Len, 0), new SKPoint(0, 0),
                [Of(a.Color, alpha * mood.Tail), Of(a.Color, alpha * (0.6 + 0.4 * mood.Tail)), Of(a.Color, alpha)], [0, 0.55f, 1], SKShaderTileMode.Clamp);
            using var fill = new SKPaint { IsAntialias = true, Shader = along };
            c.DrawPath(shape, fill);
            c.Restore();
        }
    }

    static SKColor Of(SKColor c, double alpha) => c.WithAlpha((byte)Math.Round(Math.Clamp(alpha, 0, 1) * 255));

    static void Pool(SKCanvas c, float w, float h, float x, float y, float rx, float ry, SKColor colour, double alpha)
    {
        using var light = SKShader.CreateRadialGradient(new SKPoint(0, 0), 1, [Of(colour, alpha), Of(colour, 0)], [0, 0.65f], SKShaderTileMode.Clamp,
            SKMatrix.CreateScale(rx, ry).PostConcat(SKMatrix.CreateTranslation(x, y)));
        using var paint = new SKPaint { Shader = light, IsDither = true };
        c.DrawRect(0, 0, w, h, paint);
    }

    /// <summary>The logo's arrow: a thick shaft and a wide head, the tip at the origin.</summary>
    static SKPath Shape(float len, float shaft)
    {
        float head = shaft * 2.7f, headLen = shaft * 1.9f;
        var p = new SKPath();
        p.AddPoly([new(0, 0), new(-headLen, head / 2), new(-headLen, shaft / 2), new(-len, shaft / 2), new(-len, -shaft / 2), new(-headLen, -shaft / 2), new(-headLen, -head / 2)]);
        return p;
    }
}

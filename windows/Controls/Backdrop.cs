using Avalonia;
using Avalonia.Controls;
using Avalonia.Media;
using Avalonia.Media.Imaging;
using Avalonia.Media.Immutable;
using Avalonia.Styling;
using Avalonia.VisualTree;

namespace WVpn.Controls;

/// <summary>
/// The logo's arrows behind everything, as in the web interface, but standing still: an open window costs no CPU.
/// The picture is drawn once per size, and once more tiny, which stretched is what the glass shows blurred.
/// </summary>
public sealed class Backdrop : Control
{
    public static readonly StyledProperty<bool> LitProperty = AvaloniaProperty.Register<Backdrop, bool>(nameof(Lit));
    /// <summary>Brighter while the VPN works.</summary>
    public bool Lit { get => GetValue(LitProperty); set => SetValue(LitProperty, value); }

    const double Shrink = 14;
    RenderTargetBitmap? sharp, blurred;
    (Size, ThemeVariant, bool, double) drawn;

    public event Action? Changed;
    public IImage? Blurred { get { Prepare(); return blurred; } }

    static Backdrop() => AffectsRender<Backdrop>(LitProperty);

    public Backdrop()
    {
        ActualThemeVariantChanged += (_, _) => Again();
        PropertyChanged += (_, e) => { if (e.Property == LitProperty || e.Property == BoundsProperty) Again(); };
    }

    void Again()
    {
        InvalidateVisual();
        Changed?.Invoke();
    }

    void Prepare()
    {
        var scale = TopLevel.GetTopLevel(this)?.RenderScaling ?? 1;
        var key = (Bounds.Size, ActualThemeVariant, Lit, scale);
        if (key == drawn || Bounds.Width < 1 || Bounds.Height < 1) return;
        drawn = key;
        sharp?.Dispose();
        blurred?.Dispose();
        sharp = Picture(scale);
        blurred = Picture(1 / Shrink);
    }

    RenderTargetBitmap Picture(double scale)
    {
        var px = new PixelSize(Math.Max(1, (int)Math.Ceiling(Bounds.Width * scale)), Math.Max(1, (int)Math.Ceiling(Bounds.Height * scale)));
        var bmp = new RenderTargetBitmap(px, new Vector(96, 96));
        using var ctx = bmp.CreateDrawingContext();
        using (ctx.PushTransform(Matrix.CreateScale(scale, scale))) Draw(ctx);
        return bmp;
    }

    public override void Render(DrawingContext ctx)
    {
        Prepare();
        if (sharp != null) ctx.DrawImage(sharp, new Rect(Bounds.Size));
    }

    void Draw(DrawingContext ctx)
    {
        var dark = ActualThemeVariant != ThemeVariant.Light;
        var all = new Rect(Bounds.Size);
        ctx.FillRectangle(new ImmutableSolidColorBrush(Color.Parse(dark ? "#060d1a" : "#f1f6fd")), all);
        if (dark)
        {
            Pool(ctx, all, new RelativePoint(0.75, -0.15, RelativeUnit.Relative), Color.FromArgb(Lit ? (byte)46 : (byte)20, 74, 163, 234));
            Pool(ctx, all, new RelativePoint(-0.1, 1.1, RelativeUnit.Relative), Color.FromArgb(Lit ? (byte)42 : (byte)22, 31, 95, 174));
        }
        // the same picture every time: a field that jumps on a resize would be a nuisance
        var rnd = new Random(11);
        Color[] colors = [Color.FromRgb(74, 163, 234), Color.FromRgb(31, 95, 174), Color.FromRgb(44, 92, 160)];
        (double Size, double Alpha)[] depths = [(0.6, 0.24), (1, 0.34), (1.6, 0.44)];
        var strength = (dark ? 1 : 0.55) * (Lit ? 1.15 : 0.6);
        var arrows = Enumerable.Range(0, 15).Select(i =>
        {
            var d = depths[i % 3];
            return (d, len: (130 + rnd.NextDouble() * 110) * d.Size, color: colors[rnd.Next(3)], x: (i * 0.381966 + rnd.NextDouble() * 0.12) % 1,
                y: rnd.NextDouble() * 1.15, angle: -90 + (rnd.NextDouble() * 2 - 1) * 50);
        }).OrderBy(a => a.d.Size).ToList();
        foreach (var a in arrows)
        {
            var at = Matrix.CreateRotation(Matrix.ToRadians(a.angle)) * Matrix.CreateTranslation(a.x * all.Width, a.y * all.Height);
            var tip = (byte)Math.Min(255, 255 * a.d.Alpha * strength);
            var c = a.color;
            var fill = new LinearGradientBrush
            {
                StartPoint = new RelativePoint(0, 0.5, RelativeUnit.Relative), EndPoint = new RelativePoint(1, 0.5, RelativeUnit.Relative),
                GradientStops = { new(Color.FromArgb(0, c.R, c.G, c.B), 0), new(Color.FromArgb((byte)(tip * 0.6), c.R, c.G, c.B), 0.55), new(Color.FromArgb(tip, c.R, c.G, c.B), 1) },
            };
            using (ctx.PushTransform(at)) ctx.DrawGeometry(fill, null, Arrow(a.len, a.len * 0.16));
        }
    }

    static void Pool(DrawingContext ctx, Rect r, RelativePoint center, Color c) => ctx.FillRectangle(new RadialGradientBrush
    {
        Center = center, GradientOrigin = center,
        RadiusX = new RelativeScalar(1, RelativeUnit.Relative), RadiusY = new RelativeScalar(1, RelativeUnit.Relative),
        GradientStops = { new(c, 0), new(Color.FromArgb(0, c.R, c.G, c.B), 0.7) },
    }, r);

    /// <summary>The logo's arrow: a thick shaft and a wide head, the tip at the origin.</summary>
    static StreamGeometry Arrow(double len, double shaft)
    {
        double head = shaft * 2.7, headLen = shaft * 1.9;
        var g = new StreamGeometry();
        using var c = g.Open();
        c.BeginFigure(new Point(0, 0), true);
        foreach (var p in new Point[] { new(-headLen, head / 2), new(-headLen, shaft / 2), new(-len, shaft / 2), new(-len, -shaft / 2), new(-headLen, -shaft / 2), new(-headLen, -head / 2) })
            c.LineTo(p);
        c.EndFigure(true);
        return g;
    }
}

/// <summary>A pane of glass: the backdrop behind it blurred, a lit rim, a sheen.</summary>
public sealed class Glass : Decorator
{
    public static readonly StyledProperty<double> RadiusProperty = AvaloniaProperty.Register<Glass, double>(nameof(Radius), 16);
    public static readonly StyledProperty<bool> SolidProperty = AvaloniaProperty.Register<Glass, bool>(nameof(Solid));
    public double Radius { get => GetValue(RadiusProperty); set => SetValue(RadiusProperty, value); }
    /// <summary>For what lies over other content: nearly opaque.</summary>
    public bool Solid { get => GetValue(SolidProperty); set => SetValue(SolidProperty, value); }

    Backdrop? behind;

    public Glass()
    {
        ClipToBounds = true;
        // scrolling moves the pane over the backdrop without asking it to draw
        EffectiveViewportChanged += (_, _) => InvalidateVisual();
        ActualThemeVariantChanged += (_, _) => InvalidateVisual();
    }

    protected override void OnAttachedToVisualTree(VisualTreeAttachmentEventArgs e)
    {
        base.OnAttachedToVisualTree(e);
        behind = TopLevel.GetTopLevel(this)?.GetVisualDescendants().OfType<Backdrop>().FirstOrDefault();
        if (behind != null) behind.Changed += InvalidateVisual;
    }

    protected override void OnDetachedFromVisualTree(VisualTreeAttachmentEventArgs e)
    {
        base.OnDetachedFromVisualTree(e);
        if (behind != null) behind.Changed -= InvalidateVisual;
        behind = null;
    }

    public override void Render(DrawingContext ctx)
    {
        var dark = ActualThemeVariant != ThemeVariant.Light;
        var r = new Rect(Bounds.Size);
        var clip = new RoundedRect(r, Radius);
        using (ctx.PushClip(clip))
        {
            if (!Solid && behind?.Blurred is { } img && this.TranslatePoint(default, behind) is { } at)
                using (ctx.PushRenderOptions(new RenderOptions { BitmapInterpolationMode = BitmapInterpolationMode.HighQuality }))
                    ctx.DrawImage(img, new Rect(-at.X, -at.Y, behind.Bounds.Width, behind.Bounds.Height));
            ctx.FillRectangle(new ImmutableSolidColorBrush(Solid
                ? Color.Parse(dark ? "#f40e1826" : "#f8fbfdff")
                : dark ? Color.FromArgb(9, 255, 255, 255) : Color.FromArgb(120, 255, 255, 255)), r);
            ctx.FillRectangle(new LinearGradientBrush
            {
                StartPoint = RelativePoint.TopLeft, EndPoint = new RelativePoint(0, 1, RelativeUnit.Relative),
                GradientStops = { new(Color.FromArgb(dark ? (byte)13 : (byte)90, 255, 255, 255), 0), new(Color.FromArgb(0, 255, 255, 255), 0.4) },
            }, r);
        }
        var rim = new Pen(new LinearGradientBrush
        {
            StartPoint = RelativePoint.TopLeft, EndPoint = RelativePoint.BottomRight,
            GradientStops = dark
                ? [new(Color.FromArgb(105, 255, 255, 255), 0), new(Color.FromArgb(30, 255, 255, 255), 0.35), new(Color.FromArgb(18, 255, 255, 255), 0.65), new(Color.FromArgb(50, 255, 255, 255), 1)]
                : [new(Color.FromArgb(255, 255, 255, 255), 0), new(Color.FromArgb(34, 16, 42, 84), 0.4), new(Color.FromArgb(34, 16, 42, 84), 1)],
        });
        ctx.DrawRectangle(null, rim, new RoundedRect(r.Deflate(0.5), Math.Max(0, Radius - 0.5)));
    }
}

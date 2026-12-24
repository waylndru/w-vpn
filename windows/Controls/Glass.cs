using Avalonia;
using Avalonia.Animation;
using Avalonia.Controls;
using Avalonia.Media;
using Avalonia.Media.Imaging;
using Avalonia.Rendering;
using Avalonia.Styling;

namespace WVpn.Controls;

/// <summary>
/// A pane of glass, by the web's recipe (.card in style.css): the backdrop blurred, light along the edges, a sheen, a shadow.
/// All but the backdrop is painted once per size and kept as a picture: the arrows behind move 30 times a second.
/// </summary>
public sealed class Glass : Decorator, ICustomHitTest
{
    public static readonly StyledProperty<double> RadiusProperty = AvaloniaProperty.Register<Glass, double>(nameof(Radius), 18);
    public static readonly StyledProperty<bool> SolidProperty = AvaloniaProperty.Register<Glass, bool>(nameof(Solid));
    public static readonly StyledProperty<bool> FrostedProperty = AvaloniaProperty.Register<Glass, bool>(nameof(Frosted));
    public static readonly StyledProperty<double> GlowProperty = AvaloniaProperty.Register<Glass, double>(nameof(Glow));
    public double Radius { get => GetValue(RadiusProperty); set => SetValue(RadiusProperty, value); }
    /// <summary>For what lies over other content: nearly opaque.</summary>
    public bool Solid { get => GetValue(SolidProperty); set => SetValue(SolidProperty, value); }
    /// <summary>A solid one whose content behind is blurred: it may be clearer.</summary>
    public bool Frosted { get => GetValue(FrostedProperty); set => SetValue(FrostedProperty, value); }
    /// <summary>0 to 1: the light under the card of a working connection.</summary>
    public double Glow { get => GetValue(GlowProperty); set => SetValue(GlowProperty, value); }

    const double Around = 64; // room for the shadows
    Backdrop? behind;
    RenderTargetBitmap? pane, glow;
    (Size Size, ThemeVariant, double, double Scale, bool) painted;
    IDisposable? calm;

    /// <summary>Only the pane is in the pointer's way: the picture is bigger, and its shadow lies over what is next to it.</summary>
    public bool HitTest(Point p) => new Rect(Bounds.Size).Contains(p);

    static Glass() => AffectsRender<Glass>(RadiusProperty, SolidProperty, GlowProperty);

    public Glass()
    {
        // scrolling moves the pane over the backdrop without asking it to draw
        EffectiveViewportChanged += (_, _) => InvalidateVisual();
        ActualThemeVariantChanged += (_, _) => InvalidateVisual();
    }

    protected override void OnAttachedToVisualTree(VisualTreeAttachmentEventArgs e)
    {
        base.OnAttachedToVisualTree(e);
        behind = Backdrop.Of(this);
        if (behind != null && !Solid) behind.Changed += InvalidateVisual;
    }

    protected override void OnDetachedFromVisualTree(VisualTreeAttachmentEventArgs e)
    {
        base.OnDetachedFromVisualTree(e);
        if (behind != null) behind.Changed -= InvalidateVisual;
        behind = null;
        Forget();
    }

    void Forget()
    {
        pane?.Dispose();
        glow?.Dispose();
        (pane, glow, painted) = (null, null, default);
    }

    public override void Render(DrawingContext ctx)
    {
        if (Bounds.Width < 1 || Bounds.Height < 1) return;
        var r = new Rect(Bounds.Size);
        if (!Solid && behind?.Blurred is { } picture && this.TranslatePoint(default, behind) is { } at)
            using (ctx.PushClip(new RoundedRect(r, Radius)))
            using (ctx.PushRenderOptions(new RenderOptions { BitmapInterpolationMode = BitmapInterpolationMode.LowQuality }))
                ctx.DrawImage(picture, new Rect(-at.X, -at.Y, behind.Bounds.Width, behind.Bounds.Height));

        var scale = TopLevel.GetTopLevel(this)?.RenderScaling ?? 1;
        var key = (Bounds.Size, ActualThemeVariant, Radius, scale, Solid);
        if (key != painted)
        {
            // only the size: painting takes long, so the pictures are stretched until it stops changing
            if (pane != null && key == painted with { Size = Bounds.Size } && Math.Min(painted.Size.Width, r.Width) > 2 * Corner && Math.Min(painted.Size.Height, r.Height) > 2 * Corner)
                Motion.Calm(this, ref calm, () => { Forget(); InvalidateVisual(); });
            else { Forget(); painted = key; }
        }
        pane ??= Picture(scale, Pane);
        Lay(ctx, pane, r, scale);
        if (Glow <= 0) return;
        using (ctx.PushOpacity(Math.Min(1, Glow)))
            Lay(ctx, glow ??= Picture(scale, c => c.DrawRectangle(null, null, new RoundedRect(new Rect(painted.Size), Radius), BoxShadows.Parse("0 20 60 -30 #734aa3ea"))), r, scale);
    }

    const double Corner = 26; // the radius and the light along the edges

    /// <summary>The picture over the pane; of another size, in nine parts: the corners as they are, the rest stretched.</summary>
    void Lay(DrawingContext ctx, RenderTargetBitmap picture, Rect r, double scale)
    {
        // exactly as big as the picture: a copy, not a rescaling
        if (painted.Size == r.Size) { ctx.DrawImage(picture, new Rect(new Point(-Around, -Around), picture.PixelSize.ToSize(scale))); return; }
        double Whole(double v) => Math.Round(v * scale) / scale; // parts meet between pixels, or a seam shows
        double[] Cuts(double size) => [0, Around + Corner, Whole(Around + size - Corner), size + 2 * Around];
        var (sx, sy, dx, dy) = (Cuts(painted.Size.Width), Cuts(painted.Size.Height), Cuts(r.Width), Cuts(r.Height));
        for (var i = 0; i < 3; i++)
            for (var j = 0; j < 3; j++)
                ctx.DrawImage(picture, new Rect(sx[i], sy[j], sx[i + 1] - sx[i], sy[j + 1] - sy[j]), new Rect(dx[i] - Around, dy[j] - Around, dx[i + 1] - dx[i], dy[j + 1] - dy[j]));
    }

    RenderTargetBitmap Picture(double scale, Action<DrawingContext> paint)
    {
        var px = new PixelSize((int)Math.Ceiling((painted.Size.Width + 2 * Around) * scale), (int)Math.Ceiling((painted.Size.Height + 2 * Around) * scale));
        var bmp = new RenderTargetBitmap(px, new Vector(96 * scale, 96 * scale));
        using var ctx = bmp.CreateDrawingContext();
        using (ctx.PushTransform(Matrix.CreateTranslation(Around, Around))) paint(ctx);
        return bmp;
    }

    static Color White(double alpha) => Color.FromArgb((byte)Math.Round(alpha * 255), 255, 255, 255);
    static RelativePoint At(double x, double y) => new(x, y, RelativeUnit.Relative);
    static RelativeScalar Part(double v) => new(v, RelativeUnit.Relative);

    static LinearGradientBrush Linear(RelativePoint to, params (double Alpha, double At)[] stops)
    {
        var b = new LinearGradientBrush { StartPoint = At(0, 0), EndPoint = to };
        foreach (var (a, at) in stops) b.GradientStops.Add(new(White(a), at));
        return b;
    }

    static RadialGradientBrush Sheen(double x, double y, double rx, double ry, Color c, double end) => new()
    {
        Center = At(x, y), GradientOrigin = At(x, y), RadiusX = Part(rx), RadiusY = Part(ry),
        GradientStops = { new(c, 0), new(Color.FromArgb(0, c.R, c.G, c.B), end) },
    };

    void Pane(DrawingContext ctx)
    {
        var dark = ActualThemeVariant != ThemeVariant.Light;
        var r = new RoundedRect(new Rect(painted.Size), Radius);
        IBrush fill = Solid ? new SolidColorBrush(Color.Parse(Frosted && Fade.Blurs ? dark ? "#d10e151b" : "#b8ffffff" : dark ? "#f40e1826" : "#f8fbfdff"))
            : dark ? Linear(At(0, 1), (0.035, 0), (0.01, 0.45), (0.02, 1)) : Linear(At(0, 1), (0.3, 0), (0.06, 0.5), (0.16, 1));
        // --shadow, then --glass-rim
        ctx.DrawRectangle(fill, null, r, BoxShadows.Parse(dark
            ? "0 18 44 -12 #bf000000, inset 0 1 0 0 #52ffffff, inset 1 0 0 0 #14ffffff, inset -1 0 0 0 #0dffffff, inset 0 0 22 0 #0bffffff, inset 0 14 26 -18 #29ffffff, inset 0 -16 28 -20 #47000000, inset 0 -1 0 0 #1affffff"
            : "0 14 34 -16 #47102a54, 0 0 0 0.5 #1f102a54, inset 0 1 0 0 #f2ffffff, inset 0 -1 0 0 #99ffffff, inset 0 0 0 1 #59ffffff, inset 0 0 24 0 #59ffffff"));
        ctx.DrawRectangle(Sheen(0.15, -0.2, 1.2, 0.7, White(dark ? 0.09 : 0.4), 0.55), null, r);
        if (dark) ctx.DrawRectangle(Sheen(1, 1.2, 0.8, 0.5, Color.FromArgb(13, 74, 163, 234), 0.6), null, r);
        var edge = new RoundedRect(r.Rect.Deflate(0.5), Math.Max(0, Radius - 0.5));
        ctx.DrawRectangle(null, new Pen(new SolidColorBrush(White(dark ? 0.09 : 0.55))), edge);
        ctx.DrawRectangle(null, new Pen(dark ? Linear(At(1, 1), (0.55, 0), (0.08, 0.3), (0, 0.55), (0.22, 1)) : Linear(At(1, 1), (1, 0), (0.3, 0.3), (0.1, 0.55), (0.8, 1))), edge);
    }
}

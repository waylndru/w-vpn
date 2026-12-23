using Avalonia;
using Avalonia.Controls;
using Avalonia.Media;

namespace WVpn.Controls;

/// <summary>
/// The ring around the power button (.power-ring in the web's style.css): an arc runs while the VPN starts, closes when it
/// is up, with one soft bloom of light; changing the server is one quick turn of the arc.
/// </summary>
public sealed class PowerRing : Control
{
    public static readonly StyledProperty<bool> PendingProperty = AvaloniaProperty.Register<PowerRing, bool>(nameof(Pending));
    public static readonly StyledProperty<bool> OnProperty = AvaloniaProperty.Register<PowerRing, bool>(nameof(On));
    public static readonly StyledProperty<int> SwitchesProperty = AvaloniaProperty.Register<PowerRing, int>(nameof(Switches));
    public static readonly StyledProperty<IBrush?> StrokeProperty = AvaloniaProperty.Register<PowerRing, IBrush?>(nameof(Stroke));
    public bool Pending { get => GetValue(PendingProperty); set => SetValue(PendingProperty, value); }
    public bool On { get => GetValue(OnProperty); set => SetValue(OnProperty, value); }
    /// <summary>Counts the changes of the server under a working VPN.</summary>
    public int Switches { get => GetValue(SwitchesProperty); set => SetValue(SwitchesProperty, value); }
    public IBrush? Stroke { get => GetValue(StrokeProperty); set => SetValue(StrokeProperty, value); }

    const double Turn = 1100, Close = 900, Bloom = 1000, Sweep = 800, Arc = 70 / 295.3;
    double turning, appeared, closing = -1, sweeping = -1; // times in ms; below zero: not playing
    bool running;
    object? about; // the device: its state on arrival is not a change

    public PowerRing() { IsHitTestVisible = false; DataContextChanged += (_, _) => about = null; }

    protected override void OnPropertyChanged(AvaloniaPropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        var known = about != null && ReferenceEquals(about, DataContext);
        if (e.Property == PendingProperty && Pending) (turning, appeared, closing) = (0, 0, -1);
        else if (e.Property == OnProperty) closing = On && known && e.OldValue is false ? 0 : -1;
        else if (e.Property == SwitchesProperty && known) sweeping = 0;
        else return;
        Go();
    }

    protected override void OnAttachedToVisualTree(VisualTreeAttachmentEventArgs e)
    {
        base.OnAttachedToVisualTree(e);
        Settle();
        Go();
    }

    protected override void OnDetachedFromVisualTree(VisualTreeAttachmentEventArgs e)
    {
        base.OnDetachedFromVisualTree(e);
        (running, closing, sweeping) = (false, -1, -1);
    }

    /// <summary>Bindings come one after another; what they bring first is how things are, not news.</summary>
    void Settle() => Avalonia.Threading.Dispatcher.UIThread.Post(() => about = DataContext, Avalonia.Threading.DispatcherPriority.Background);

    void Go()
    {
        if (about == null) Settle();
        InvalidateVisual();
        if (running || !Busy || TopLevel.GetTopLevel(this) == null) return;
        if (!Motion.Allowed) { (closing, sweeping) = (-1, -1); return; }
        running = true;
        double last = 0;
        Motion.Run(this, now =>
        {
            var dt = now - last;
            last = now;
            (turning, appeared) = (turning + dt, appeared + dt);
            if (closing >= 0 && (closing += dt) > Bloom) closing = -1;
            if (sweeping >= 0 && (sweeping += dt) > Sweep) sweeping = -1;
            InvalidateVisual();
            return running = Busy;
        });
    }

    bool Busy => Pending || closing >= 0 || sweeping >= 0;

    public override void Render(DrawingContext ctx)
    {
        var c = new Rect(Bounds.Size).Center;
        if (closing >= 0)
        {
            var t = Motion.Part(closing, 0, Bloom);
            var r = 46 * (0.8 + 1.3 * t);
            var light = Color.FromRgb(74, 163, 234);
            using (ctx.PushOpacity(0.9 * (1 - t)))
                // to the farthest corner, as a CSS gradient goes
                ctx.DrawEllipse(new RadialGradientBrush
                {
                    RadiusX = new RelativeScalar(0.7071, RelativeUnit.Relative), RadiusY = new RelativeScalar(0.7071, RelativeUnit.Relative),
                    GradientStops = { new(Color.FromArgb(140, light.R, light.G, light.B), 0), new(Color.FromArgb(0, light.R, light.G, light.B), 0.7) },
                }, null, c, r, r);
        }
        if (sweeping >= 0)
        {
            var o = sweeping < Sweep / 4 ? Motion.Part(sweeping, 0, Sweep / 4) : 1 - Motion.Part(sweeping, Sweep / 4, Sweep);
            Draw(ctx, c, Motion.Part(sweeping, 0, Sweep), Arc, o);
        }
        else if (closing is >= 0 and < Close)
            Draw(ctx, c, 0, Arc + (1 - Arc) * Motion.Part(closing, 0, 0.45 * Close), 1 - Motion.Part(closing, 0.45 * Close, Close));
        else if (Pending) Draw(ctx, c, turning / Turn % 1, Arc, Motion.Allowed ? Math.Min(1, appeared / Motion.Mid) : 1);
    }

    /// <summary>A part of the circle, from three o'clock on, all in turns.</summary>
    void Draw(DrawingContext ctx, Point c, double from, double length, double opacity)
    {
        const double r = 47 * 1.06;
        var pen = new Pen(Stroke, 2.5 * 1.06, lineCap: PenLineCap.Round);
        using var _ = ctx.PushOpacity(Math.Clamp(opacity, 0, 1));
        if (length >= 0.999) { ctx.DrawEllipse(null, pen, c, r, r); return; }
        Point At(double turns) => new(c.X + r * Math.Cos(turns * 2 * Math.PI), c.Y + r * Math.Sin(turns * 2 * Math.PI));
        var g = new StreamGeometry();
        using (var s = g.Open())
        {
            s.BeginFigure(At(from), false);
            s.ArcTo(At(from + length), new Size(r, r), 0, length > 0.5, SweepDirection.Clockwise);
            s.EndFigure(false);
        }
        ctx.DrawGeometry(null, pen, g);
    }
}

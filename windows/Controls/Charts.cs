using System.Collections.Specialized;
using System.Globalization;
using Avalonia;
using Avalonia.Controls;
using Avalonia.Controls.Documents;
using Avalonia.Input;
using Avalonia.Media;
using Avalonia.Threading;
using Avalonia.VisualTree;
using WVpn.Core;

namespace WVpn.Controls;

/// <summary>
/// The speed of the last five minutes, as SpeedChart.svelte: download filled, upload a line. It shows the past with a delay a
/// little longer than the poll, so a new sample slides in from the edge instead of the line growing in jumps.
/// </summary>
public sealed class SpeedChart : Control
{
    public static readonly StyledProperty<IReadOnlyList<Sample>?> SamplesProperty = AvaloniaProperty.Register<SpeedChart, IReadOnlyList<Sample>?>(nameof(Samples));
    public static readonly StyledProperty<IBrush?> DownProperty = AvaloniaProperty.Register<SpeedChart, IBrush?>(nameof(Down));
    public static readonly StyledProperty<IBrush?> UpProperty = AvaloniaProperty.Register<SpeedChart, IBrush?>(nameof(Up));
    public static readonly StyledProperty<IBrush?> MutedProperty = AvaloniaProperty.Register<SpeedChart, IBrush?>(nameof(Muted));
    public IReadOnlyList<Sample>? Samples { get => GetValue(SamplesProperty); set => SetValue(SamplesProperty, value); }
    public IBrush? Down { get => GetValue(DownProperty); set => SetValue(DownProperty, value); }
    public IBrush? Up { get => GetValue(UpProperty); set => SetValue(UpProperty, value); }
    public IBrush? Muted { get => GetValue(MutedProperty); set => SetValue(MutedProperty, value); }

    const double Span = 300_000, Lag = 2500, Gap = 7000; // ms; samples further apart than Gap were not polled: a break
    static double Now => DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();
    readonly double start = Now;
    Backdrop? beat; // redraws the window 30 times a second anyway, so the chart glides along with it
    DispatcherTimer? timer;
    double top = 125_000;
    int run;
    INotifyCollectionChanged? heard; // only while on the screen: the samples live longer than a window
    bool there;
    Sample? hover;
    (Size, double) drawn;
    List<(Geometry Line, Geometry? Area)>? down, up;

    static SpeedChart() => AffectsRender<SpeedChart>(DownProperty, UpProperty, MutedProperty);

    public SpeedChart() => Cursor = new Cursor(StandardCursorType.Cross);

    protected override void OnAttachedToVisualTree(VisualTreeAttachmentEventArgs e)
    {
        base.OnAttachedToVisualTree(e);
        there = true;
        Listen();
        (down, top) = (null, Top());
        beat = Backdrop.Of(this);
        if (beat != null) beat.Changed += InvalidateVisual;
        timer = new DispatcherTimer(TimeSpan.FromSeconds(1), DispatcherPriority.Background, (_, _) => { if (beat is not { Moving: true }) InvalidateVisual(); });
        timer.Start();
    }

    protected override void OnDetachedFromVisualTree(VisualTreeAttachmentEventArgs e)
    {
        base.OnDetachedFromVisualTree(e);
        if (beat != null) beat.Changed -= InvalidateVisual;
        timer?.Stop();
        there = false;
        Listen();
    }

    void Listen()
    {
        if (heard != null) heard.CollectionChanged -= Fresh;
        heard = there ? Samples as INotifyCollectionChanged : null;
        if (heard != null) heard.CollectionChanged += Fresh;
    }

    protected override void OnPropertyChanged(AvaloniaPropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (e.Property != SamplesProperty) return;
        Listen();
        top = Top();
        down = null;
        InvalidateVisual();
    }

    // at least 1 Mbit/s, so silence looks like silence
    double Top() => Math.Max(125_000, 1.1 * (Samples is { Count: > 0 } s ? s.Max(x => Math.Max(x.Down, x.Up)) : 0));

    void Fresh(object? s, NotifyCollectionChangedEventArgs e)
    {
        down = null;
        InvalidateVisual();
        var (mine, from, to) = (++run, top, Top());
        if (from == to) return;
        if (!Motion.Allowed || !IsEffectivelyVisible) { top = to; return; }
        // when the scale changes, the line stretches to it
        Motion.Run(this, t =>
        {
            if (mine != run) return false;
            top = from + (to - from) * Motion.Part(t, 0, Motion.Slow);
            InvalidateVisual();
            return t < Motion.Slow;
        });
    }

    protected override void OnPointerMoved(PointerEventArgs e)
    {
        base.OnPointerMoved(e);
        var t = Now - Lag - Span + e.GetPosition(this).X / Bounds.Width * Span;
        hover = Samples?.MinBy(s => Math.Abs(s.T - t));
        InvalidateVisual();
    }

    protected override void OnPointerExited(PointerEventArgs e) { base.OnPointerExited(e); hover = null; InvalidateVisual(); }

    public override void Render(DrawingContext ctx)
    {
        var (w, h) = (Bounds.Width, Bounds.Height);
        ctx.FillRectangle(Brushes.Transparent, new Rect(Bounds.Size)); // the pointer is seen everywhere
        if (w < 40 || Samples is not { Count: > 0 } list) return;
        double X(double t) => (t - start) / Span * w;
        List<(Geometry, Geometry?)> Lines(Func<Sample, long> of, bool fill)
        {
            var all = new List<(Geometry, Geometry?)>();
            Point P(Sample s) => new(X(s.T), h - of(s) / top * (h - 4));
            for (var i = 0; i < list.Count;)
            {
                var from = i;
                var points = new List<Point>();
                do points.Add(P(list[i++])); while (i < list.Count && list[i].T - list[i - 1].T <= Gap);
                Geometry Draw(bool area)
                {
                    var g = new StreamGeometry();
                    using var c = g.Open();
                    c.BeginFigure(points[0], area);
                    foreach (var p in points.Skip(1)) c.LineTo(p);
                    if (area) { c.LineTo(new Point(points[^1].X, h)); c.LineTo(new Point(points[0].X, h)); }
                    c.EndFigure(area);
                    return g;
                }
                if (i - from > 1) all.Add((Draw(false), fill ? Draw(true) : null));
            }
            return all;
        }
        // drawn once per sample; only the shift changes from frame to frame
        if (down == null || drawn != (Bounds.Size, top)) (down, up, drawn) = (Lines(s => s.Down, true), Lines(s => s.Up, false), (Bounds.Size, top));
        var view = Now - Lag;
        using (ctx.PushClip(new Rect(Bounds.Size)))
        using (ctx.PushTransform(Matrix.CreateTranslation(w - X(view), 0)))
        {
            foreach (var (line, area) in down)
            {
                using (ctx.PushOpacity(0.22)) ctx.DrawGeometry(Down, null, area!);
                ctx.DrawGeometry(null, new Pen(Down, 1.6, lineCap: PenLineCap.Round, lineJoin: PenLineJoin.Round), line);
            }
            foreach (var (line, _) in up!) ctx.DrawGeometry(null, new Pen(Up, 1.4, lineCap: PenLineCap.Round, lineJoin: PenLineJoin.Round), line);
        }
        if (hover is not { } at) return;
        var x = Math.Clamp((at.T - (view - Span)) / Span, 0, 1) * w;
        ctx.DrawLine(new Pen(Muted), new Point(x, 0), new Point(x, h));
        var text = new FormattedText($"↓ {Format.Speed(at.Down)} · ↑ {Format.Speed(at.Up)} · {Math.Max(0, Math.Round((Now - at.T) / 1000))} {L.T("s ago", "с назад")}",
            CultureInfo.InvariantCulture, FlowDirection.LeftToRight, new Typeface(TextElement.GetFontFamily(this)), 12.5, Muted);
        ctx.DrawText(text, new Point(w - text.Width, -4 - text.Height));
    }
}

/// <summary>The last delay tests of a server, as bars; a failed one is a red dot. A new test moves the bars, it does not redraw them.</summary>
public sealed class DelayBars : Control
{
    public static readonly StyledProperty<IReadOnlyList<int>?> ValuesProperty = AvaloniaProperty.Register<DelayBars, IReadOnlyList<int>?>(nameof(Values));
    public static readonly StyledProperty<IBrush?> BarProperty = AvaloniaProperty.Register<DelayBars, IBrush?>(nameof(Bar));
    public static readonly StyledProperty<IBrush?> BadProperty = AvaloniaProperty.Register<DelayBars, IBrush?>(nameof(Bad));
    public IReadOnlyList<int>? Values { get => GetValue(ValuesProperty); set => SetValue(ValuesProperty, value); }
    public IBrush? Bar { get => GetValue(BarProperty); set => SetValue(BarProperty, value); }
    public IBrush? Bad { get => GetValue(BadProperty); set => SetValue(BadProperty, value); }

    const int Most = 12;
    const double Step = 5, Wide = 3, High = 18;
    double[] heights = [];
    object? about;
    int run;

    static DelayBars() => AffectsRender<DelayBars>(BarProperty, BadProperty);

    protected override void OnPropertyChanged(AvaloniaPropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (e.Property != ValuesProperty) return;
        var to = (Values ?? []).TakeLast(Most).Select(d => d <= 0 ? Wide : Math.Clamp(d / 800.0, 0.12, 1) * High).ToArray();
        var from = heights;
        var same = ReferenceEquals(about, DataContext);
        (about, heights) = (DataContext, to);
        InvalidateVisual();
        var mine = ++run;
        if (!same || from.Length == 0 || !Motion.Allowed || !this.IsAttachedToVisualTree()) return;
        double[] At(double t) => [.. to.Select((h, i) => i < from.Length ? from[i] + (h - from[i]) * t : h)];
        heights = At(0);
        Motion.Run(this, t =>
        {
            if (mine != run) return false;
            heights = At(Motion.Part(t, 0, Motion.Mid));
            InvalidateVisual();
            return t < Motion.Mid;
        });
    }

    public override void Render(DrawingContext ctx)
    {
        if (Values is not { Count: > 1 } v) return;
        for (var i = 0; i < heights.Length; i++)
        {
            var bad = v[v.Count - heights.Length + i] <= 0;
            ctx.DrawRectangle(bad ? Bad : Bar, null, new RoundedRect(new Rect(Bounds.Width - (heights.Length - i) * Step, Bounds.Height - heights[i], Wide, heights[i]), 1.5));
        }
    }
}

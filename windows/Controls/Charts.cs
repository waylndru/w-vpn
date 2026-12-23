using System.Collections.Specialized;
using Avalonia;
using Avalonia.Controls;
using Avalonia.Media;
using WVpn.Core;

namespace WVpn.Controls;

/// <summary>The speed of the last five minutes: download filled, upload a line.</summary>
public sealed class SpeedChart : Control
{
    public static readonly StyledProperty<IReadOnlyList<Sample>?> SamplesProperty = AvaloniaProperty.Register<SpeedChart, IReadOnlyList<Sample>?>(nameof(Samples));
    public static readonly StyledProperty<IBrush?> DownProperty = AvaloniaProperty.Register<SpeedChart, IBrush?>(nameof(Down));
    public static readonly StyledProperty<IBrush?> UpProperty = AvaloniaProperty.Register<SpeedChart, IBrush?>(nameof(Up));
    public IReadOnlyList<Sample>? Samples { get => GetValue(SamplesProperty); set => SetValue(SamplesProperty, value); }
    public IBrush? Down { get => GetValue(DownProperty); set => SetValue(DownProperty, value); }
    public IBrush? Up { get => GetValue(UpProperty); set => SetValue(UpProperty, value); }

    static SpeedChart() => AffectsRender<SpeedChart>(SamplesProperty, DownProperty, UpProperty);

    protected override void OnPropertyChanged(AvaloniaPropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (e.Property != SamplesProperty) return;
        if (e.OldValue is INotifyCollectionChanged o) o.CollectionChanged -= Redraw;
        if (e.NewValue is INotifyCollectionChanged n) n.CollectionChanged += Redraw;
    }

    void Redraw(object? s, NotifyCollectionChangedEventArgs e) => InvalidateVisual();

    public override void Render(DrawingContext ctx)
    {
        if (Samples is not { Count: > 1 } list) return;
        const double span = 300_000;
        var (w, h, end) = (Bounds.Width, Bounds.Height - 2, list[^1].T);
        var top = Math.Max(125_000, list.Max(s => Math.Max(s.Down, s.Up)) * 1.1); // at least 1 Mbit/s, so silence looks like silence
        StreamGeometry Line(Func<Sample, long> of, bool fill)
        {
            var g = new StreamGeometry();
            using var c = g.Open();
            Point P(Sample s) => new(w - (end - s.T) / span * w, h + 1 - of(s) / top * h);
            var first = P(list[0]);
            if (fill) { c.BeginFigure(new Point(first.X, h + 1), true); c.LineTo(first); }
            else c.BeginFigure(first, false);
            var prev = first;
            foreach (var s in list.Skip(1))
            {
                var p = P(s);
                var mid = (prev.X + p.X) / 2; // eased steps: smooth and never past the values
                c.CubicBezierTo(new Point(mid, prev.Y), new Point(mid, p.Y), p);
                prev = p;
            }
            if (fill) c.LineTo(new Point(w, h + 1));
            c.EndFigure(fill);
            return g;
        }
        using (ctx.PushClip(new Rect(Bounds.Size)))
        {
            using (ctx.PushOpacity(0.22)) ctx.DrawGeometry(Down, null, Line(s => s.Down, true));
            ctx.DrawGeometry(null, new Pen(Down, 1.6), Line(s => s.Down, false));
            ctx.DrawGeometry(null, new Pen(Up, 1.4), Line(s => s.Up, false));
        }
    }
}

/// <summary>The last delay tests of a server, as bars; a failed one is a red dot.</summary>
public sealed class DelayBars : Control
{
    public static readonly StyledProperty<IReadOnlyList<int>?> ValuesProperty = AvaloniaProperty.Register<DelayBars, IReadOnlyList<int>?>(nameof(Values));
    public static readonly StyledProperty<IBrush?> BarProperty = AvaloniaProperty.Register<DelayBars, IBrush?>(nameof(Bar));
    public static readonly StyledProperty<IBrush?> BadProperty = AvaloniaProperty.Register<DelayBars, IBrush?>(nameof(Bad));
    public IReadOnlyList<int>? Values { get => GetValue(ValuesProperty); set => SetValue(ValuesProperty, value); }
    public IBrush? Bar { get => GetValue(BarProperty); set => SetValue(BarProperty, value); }
    public IBrush? Bad { get => GetValue(BadProperty); set => SetValue(BadProperty, value); }

    static DelayBars() => AffectsRender<DelayBars>(ValuesProperty, BarProperty, BadProperty);

    public override void Render(DrawingContext ctx)
    {
        if (Values is not { Count: > 1 } v) return;
        const double step = 5, width = 3;
        var n = Math.Min(v.Count, (int)(Bounds.Width / step));
        for (var i = 0; i < n; i++)
        {
            var d = v[v.Count - n + i];
            var x = Bounds.Width - (n - i) * step;
            var h = d < 0 ? width : Math.Clamp(d / 800.0, 0.12, 1) * Bounds.Height;
            ctx.DrawRectangle(d < 0 ? Bad : Bar, null, new RoundedRect(new Rect(x, Bounds.Height - h, width, h), 1.5));
        }
    }
}

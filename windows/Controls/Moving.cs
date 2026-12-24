using System.Runtime.CompilerServices;
using Avalonia;
using Avalonia.Controls;
using Avalonia.Input;
using Avalonia.Media;
using Avalonia.Media.Immutable;
using Avalonia.Styling;
using Avalonia.Threading;
using Avalonia.VisualTree;
using WVpn.Core;

namespace WVpn.Controls;

/// <summary>Opens and closes in height, as Svelte's slide. What is open when it comes to the screen does not play.</summary>
public sealed class Slide : Decorator
{
    public static readonly StyledProperty<bool> IsOpenProperty = AvaloniaProperty.Register<Slide, bool>(nameof(IsOpen));
    public bool IsOpen { get => GetValue(IsOpenProperty); set => SetValue(IsOpenProperty, value); }

    double shown;
    int run;
    bool settled;

    public Slide() { ClipToBounds = true; DataContextChanged += (_, _) => Settle(); }

    protected override void OnAttachedToVisualTree(VisualTreeAttachmentEventArgs e) { base.OnAttachedToVisualTree(e); Settle(); }

    void Settle()
    {
        settled = false;
        Dispatcher.UIThread.Post(() => settled = true, DispatcherPriority.Background);
    }

    protected override void OnPropertyChanged(AvaloniaPropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (e.Property != IsOpenProperty) return;
        var (mine, from, to) = (++run, shown, IsOpen ? 1.0 : 0.0);
        if (!settled || !Motion.Allowed || !this.IsAttachedToVisualTree()) { Show(to); return; }
        Motion.Run(this, t =>
        {
            if (mine != run) return false;
            Show(from + (to - from) * Motion.Part(t, 0, Motion.Reveal));
            return t < Motion.Reveal;
        });
    }

    void Show(double part)
    {
        shown = part;
        ClipToBounds = part < 1; // open, it may be drawn over: the line of numbers above the speed chart
        if (Child != null) Child.IsVisible = part > 0;
        InvalidateMeasure();
    }

    protected override Size MeasureOverride(Size room)
    {
        if (Child == null || shown <= 0) return default;
        Child.Measure(room.WithHeight(double.PositiveInfinity));
        return Child.DesiredSize.WithHeight(Child.DesiredSize.Height * shown);
    }

    protected override Size ArrangeOverride(Size size)
    {
        Child?.Arrange(new Rect(0, 0, size.Width, Child.DesiredSize.Height));
        return size;
    }
}

/// <summary>Shows only the top of its child, as much as there is Room for; the child itself keeps its size.</summary>
public sealed class Curtain : Decorator
{
    public static readonly StyledProperty<double> RoomProperty = AvaloniaProperty.Register<Curtain, double>(nameof(Room), double.PositiveInfinity);
    public double Room { get => GetValue(RoomProperty); set => SetValue(RoomProperty, value); }

    static Curtain() => AffectsMeasure<Curtain>(RoomProperty);
    public Curtain() => ClipToBounds = true;

    protected override Size MeasureOverride(Size room)
    {
        if (Child == null) return default;
        Child.Measure(room.WithHeight(double.PositiveInfinity));
        return Child.DesiredSize.WithHeight(Math.Min(Room, Child.DesiredSize.Height));
    }

    protected override Size ArrangeOverride(Size size)
    {
        Child?.Arrange(new Rect(0, 0, size.Width, Child.DesiredSize.Height));
        return size;
    }
}

/// <summary>Shows its Value; when that becomes null, the last one fades out first. For dialogs: it holds the keyboard meanwhile.</summary>
public sealed class Fade : ContentControl
{
    public static readonly StyledProperty<object?> ValueProperty = AvaloniaProperty.Register<Fade, object?>(nameof(Value));
    public static readonly StyledProperty<Control?> BehindProperty = AvaloniaProperty.Register<Fade, Control?>(nameof(Behind));
    public object? Value { get => GetValue(ValueProperty); set => SetValue(ValueProperty, value); }
    /// <summary>What is blurred meanwhile, if there is a graphics card to do it.</summary>
    public Control? Behind { get => GetValue(BehindProperty); set => SetValue(BehindProperty, value); }
    public static bool Blurs { get; set; } = OperatingSystem.IsWindows() && Graphics.HasCard;
    protected override Type StyleKeyOverride => typeof(ContentControl);

    double shown;
    int run;

    IInputElement? before; // had the keyboard when the dialog opened
    bool holds;

    public Fade()
    {
        IsVisible = false;
        KeyboardNavigation.SetTabNavigation(this, KeyboardNavigationMode.Cycle); // Tab stays inside
        // the button that was pressed is disabled while the dialog works, and loses the keyboard
        AddHandler(LostFocusEvent, (_, e) =>
        {
            if (Value != null && e.Source is InputElement { IsEffectivelyEnabled: false }) Dispatcher.UIThread.Post(Hold);
        });
    }

    /// <summary>The keyboard goes to the first text field, or to the dialog's own panel, and back when it closes.</summary>
    void Hold()
    {
        if (TopLevel.GetTopLevel(this)?.FocusManager is not { } keys) return;
        var now = keys.GetFocusedElement();
        if (Value == null)
        {
            if (holds && (now is not Visual v || this.IsVisualAncestorOf(v))) before?.Focus();
            (holds, before) = (false, null);
            return;
        }
        if (!holds) (holds, before) = (true, now);
        UpdateLayout();
        var inside = this.GetVisualDescendants().OfType<InputElement>().Where(c => c.IsEffectivelyVisible && c.IsEffectivelyEnabled).ToList();
        (inside.Find(c => c is TextBox) ?? inside.Find(c => c is Panel { Focusable: true }))?.Focus();
    }

    protected override void OnPropertyChanged(AvaloniaPropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (e.Property != ValueProperty) return;
        if (Value != null) (Content, IsVisible) = (Value, true);
        IsHitTestVisible = Value != null;
        Dispatcher.UIThread.Post(Hold, DispatcherPriority.Loaded); // later: the content is made by then, and a menu has closed
        var (mine, from, to) = (++run, shown, Value != null ? 1.0 : 0.0);
        if (!Motion.Allowed || TopLevel.GetTopLevel(this) == null) { Show(to); return; }
        Motion.Run(this, t =>
        {
            if (mine != run) return false;
            Show(from + (to - from) * Motion.Part(t, 0, Motion.Fast));
            return t < Motion.Fast;
        });
    }

    void Show(double part)
    {
        Opacity = shown = part;
        // a radius of 19 is CSS's blur(6px)
        if (Behind != null) Behind.Effect = Blurs && part > 0 ? new ImmutableBlurEffect(19 * part) : null;
        if (part <= 0 && Value == null) (Content, IsVisible) = (null, false);
    }
}

/// <summary>A number that flows from one reading to the next instead of jumping every 2 s.</summary>
public sealed class Flow : TextBlock
{
    public static readonly StyledProperty<double> ValueProperty = AvaloniaProperty.Register<Flow, double>(nameof(Value));
    public double Value { get => GetValue(ValueProperty); set => SetValue(ValueProperty, value); }
    public bool Percent { get; set; }
    protected override Type StyleKeyOverride => typeof(TextBlock);

    double shown;
    int run;

    protected override void OnInitialized() { base.OnInitialized(); Show(Value); }

    protected override void OnPropertyChanged(AvaloniaPropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (e.Property != ValueProperty) return;
        var (mine, from, to) = (++run, shown, Value);
        if (!Motion.Allowed || !IsEffectivelyVisible || TopLevel.GetTopLevel(this) == null) { Show(to); return; }
        Motion.Run(this, t =>
        {
            if (mine != run) return false;
            Show(from + (to - from) * Motion.Part(t, 0, Motion.Slow));
            return t < Motion.Slow;
        });
    }

    void Show(double v)
    {
        shown = v;
        Text = Percent ? $"{v:0}%" : Format.Speed(v);
    }
}

/// <summary>A value being measured: a soft light running across a placeholder.</summary>
public sealed class Shimmer : Control
{
    const double Wide = 44, Period = 1300;
    double at;
    bool running;

    public Shimmer() => (Width, Height) = (Wide, 8);

    protected override void OnAttachedToVisualTree(VisualTreeAttachmentEventArgs e) { base.OnAttachedToVisualTree(e); Go(); }

    protected override void OnDetachedFromVisualTree(VisualTreeAttachmentEventArgs e) { base.OnDetachedFromVisualTree(e); running = false; }

    protected override void OnPropertyChanged(AvaloniaPropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (e.Property == IsVisibleProperty) Go();
    }

    void Go()
    {
        if (running || !IsVisible || !Motion.Allowed || TopLevel.GetTopLevel(this) == null) return;
        running = true;
        Motion.Run(this, t =>
        {
            at = t / Period % 1;
            InvalidateVisual();
            return running = running && IsEffectivelyVisible;
        });
    }

    public override void Render(DrawingContext ctx)
    {
        var light = ActualThemeVariant == ThemeVariant.Light;
        var (dim, bright) = light ? (Color.FromArgb(13, 16, 42, 84), Color.FromArgb(242, 255, 255, 255)) : (Color.FromArgb(20, 255, 255, 255), Color.FromArgb(46, 255, 255, 255));
        var x = at * 2 * Wide;
        ctx.DrawRectangle(new LinearGradientBrush
        {
            StartPoint = new RelativePoint(x, 0, RelativeUnit.Absolute), EndPoint = new RelativePoint(x + 2 * Wide, 0, RelativeUnit.Absolute), SpreadMethod = GradientSpreadMethod.Repeat,
            GradientStops = { new(dim, 0), new(bright, 0.5), new(dim, 1) },
        }, null, new RoundedRect(new Rect(Bounds.Size), 4));
    }
}

/// <summary>
/// On a panel of an ItemsControl: items that trade places glide there, and with Appear new ones fade in (Svelte's flip and fade).
/// From="Bottom" for a panel that grows upwards.
/// </summary>
public sealed class Flip
{
    public static readonly AttachedProperty<string?> FromProperty = AvaloniaProperty.RegisterAttached<Flip, Panel, string?>("From");
    public static readonly AttachedProperty<bool> AppearProperty = AvaloniaProperty.RegisterAttached<Flip, Panel, bool>("Appear");
    public static string? GetFrom(Panel p) => p.GetValue(FromProperty);
    public static void SetFrom(Panel p, string? v) => p.SetValue(FromProperty, v);
    public static bool GetAppear(Panel p) => p.GetValue(AppearProperty);
    public static void SetAppear(Panel p, bool v) => p.SetValue(AppearProperty, v);

    // by item: a container may be made anew when its item moves
    sealed class Item { public Point At; public Vector Off; public int Run; }
    sealed class Known { public Dictionary<object, Item> Items = []; public double Width; }
    static readonly ConditionalWeakTable<Panel, Known> panels = [];

    static Flip() => FromProperty.Changed.AddClassHandler<Panel>((p, e) => { if (e.NewValue != null) p.LayoutUpdated += (_, _) => Look(p); });

    static void Look(Panel p)
    {
        if (!p.IsEffectivelyVisible) return;
        var known = panels.GetOrCreateValue(p);
        // another width puts everything elsewhere: that is no move
        var quiet = known.Width != p.Bounds.Width && GetFrom(p) != "Bottom" || !Motion.Allowed;
        var first = known.Width == 0;
        known.Width = p.Bounds.Width;
        var now = new HashSet<object>();
        foreach (var c in p.Children)
        {
            if (c.DataContext is not { } key || !now.Add(key)) continue;
            var at = GetFrom(p) == "Bottom" ? c.Bounds.Position - new Point(0, p.Bounds.Height) : c.Bounds.Position;
            if (!known.Items.TryGetValue(key, out var item))
            {
                known.Items[key] = new Item { At = at };
                if (GetAppear(p) && !first && !quiet) Motion.Run(c, t => { c.Opacity = Motion.Part(t, 0, Motion.Mid); return t < Motion.Mid; });
                continue;
            }
            if (item.At == at) continue;
            var from = item.At + item.Off - at;
            item.At = at;
            if (quiet) continue;
            var mine = ++item.Run;
            void Put(double left)
            {
                item.Off = new Vector(from.X, from.Y) * left;
                c.RenderTransform = left > 0 ? new ImmutableTransform(Matrix.CreateTranslation(item.Off)) : null;
            }
            Put(1);
            Motion.Run(c, t =>
            {
                if (mine != item.Run) return false;
                Put(1 - Motion.Part(t, 0, Motion.Reveal));
                return t < Motion.Reveal;
            });
        }
        foreach (var gone in known.Items.Keys.Where(k => !now.Contains(k)).ToList()) known.Items.Remove(gone);
    }
}

/// <summary>Anew="{Binding X}": the control fades in when X changes, unless it is about another item now.</summary>
public sealed class FadeOn
{
    public static readonly AttachedProperty<object?> AnewProperty = AvaloniaProperty.RegisterAttached<FadeOn, Control, object?>("Anew");
    static readonly AttachedProperty<object?> AboutProperty = AvaloniaProperty.RegisterAttached<FadeOn, Control, object?>("About");
    public static object? GetAnew(Control c) => c.GetValue(AnewProperty);
    public static void SetAnew(Control c, object? v) => c.SetValue(AnewProperty, v);

    static FadeOn() => AnewProperty.Changed.AddClassHandler<Control>((c, _) =>
    {
        var same = ReferenceEquals(c.GetValue(AboutProperty), c.DataContext);
        c.SetValue(AboutProperty, c.DataContext);
        if (same && Motion.Allowed && c.IsAttachedToVisualTree())
            Motion.Run(c, t => { c.Opacity = Motion.Part(t, 0, Motion.Mid); return t < Motion.Mid; });
    });
}

/// <summary>As many equal columns as fit: CSS's repeat(auto-fill, minmax(210px, 1fr)).</summary>
public sealed class Columns : Panel
{
    const double Least = 210, GapX = 16, GapY = 2;

    static (int N, double Width) Split(double width)
    {
        var n = Math.Max(1, (int)((width + GapX) / (Least + GapX)));
        return (n, (width - GapX * (n - 1)) / n);
    }

    protected override Size MeasureOverride(Size room)
    {
        var (n, w) = Split(room.Width);
        double all = 0, row = 0;
        for (var i = 0; i < Children.Count; i++)
        {
            Children[i].Measure(new Size(w, double.PositiveInfinity));
            row = Math.Max(row, Children[i].DesiredSize.Height);
            if (i % n < n - 1 && i < Children.Count - 1) continue;
            (all, row) = (all + row + GapY, 0);
        }
        return new Size(room.Width, Math.Max(0, all - GapY));
    }

    protected override Size ArrangeOverride(Size size)
    {
        var (n, w) = Split(size.Width);
        double y = 0;
        for (var i = 0; i < Children.Count; i += n)
        {
            var row = Children.Skip(i).Take(n).ToList();
            var h = row.Max(c => c.DesiredSize.Height);
            for (var j = 0; j < row.Count; j++) row[j].Arrange(new Rect(j * (w + GapX), y, w, h));
            y += h + GapY;
        }
        return size;
    }
}

using Avalonia;
using Avalonia.Controls;
using Avalonia.Media;
using Avalonia.Styling;
using Avalonia.Threading;
using Avalonia.VisualTree;
using WVpn.ViewModels;

namespace WVpn.Controls;

/// <summary>
/// The glass that marks the chosen item of a list and glides to the next one (web/src/lib/lens.js). It lies behind the
/// list and looks in it for a button of the class Item that is also "on".
/// </summary>
public sealed class Lens : Control
{
    public static readonly StyledProperty<Control?> OfProperty = AvaloniaProperty.Register<Lens, Control?>(nameof(Of));
    public static readonly StyledProperty<object?> KeyProperty = AvaloniaProperty.Register<Lens, object?>(nameof(Key));
    public static readonly StyledProperty<double> RadiusProperty = AvaloniaProperty.Register<Lens, double>(nameof(Radius), 10);
    public Control? Of { get => GetValue(OfProperty); set => SetValue(OfProperty, value); }
    /// <summary>Anything that changes when the choice does.</summary>
    public object? Key { get => GetValue(KeyProperty); set => SetValue(KeyProperty, value); }
    public double Radius { get => GetValue(RadiusProperty); set => SetValue(RadiusProperty, value); }
    public string Item { get; set; } = "";

    /// <summary>A lens lies where the item is in the scrolled content; one that is left behind fades out there.</summary>
    sealed class Spot
    {
        public Rect From, To, Now;
        public double Moved = 1, Opacity; // the progress of the move and of the fade, 0 to 1
        public double Cut = double.PositiveInfinity; // how much of the item its group shows while it opens or closes
        public object? On, Group, List;
    }

    Spot? spot;
    /// <summary>Where it is now.</summary>
    public Rect? Now => spot?.Now;
    readonly List<Spot> leaving = [];
    ScrollViewer? scrolling;
    double scrolled;
    Rect window; // the part of the list that is not scrolled out of view
    bool running;

    public Lens() { IsHitTestVisible = false; ClipToBounds = true; ActualThemeVariantChanged += (_, _) => InvalidateVisual(); }

    protected override void OnPropertyChanged(AvaloniaPropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (e.Property == OfProperty)
        {
            if (e.OldValue is Control o) o.LayoutUpdated -= Laid;
            if (e.NewValue is Control n) n.LayoutUpdated += Laid;
        }
        // later: the class "on" is bound to the same choice
        if (e.Property == KeyProperty) Dispatcher.UIThread.Post(Place, DispatcherPriority.Render);
    }

    void Laid(object? s, EventArgs e) => Place();

    void Place()
    {
        if (Of is not { } list || !this.IsAttachedToVisualTree()) return;
        var item = list.GetVisualDescendants().OfType<Button>().FirstOrDefault(b => b.Classes.Contains("on") && b.Classes.Contains(Item) && b.IsEffectivelyVisible);
        // the item's own scroller, if it has one; with no item to be seen, the list's
        var scroller = item != null ? item.GetVisualAncestors().TakeWhile(a => a != list.GetVisualParent()).OfType<ScrollViewer>().FirstOrDefault()
            : list.GetVisualDescendants().OfType<ScrollViewer>().FirstOrDefault();
        var offset = scroller?.Offset.Y ?? 0;
        var same = ReferenceEquals(scroller, scrolling);
        var byScroll = same && offset != scrolled;
        var jump = same ? 0 : offset - scrolled; // places are counted from another start now
        var see = scroller?.TranslatePoint(default, this) is { } sp ? new Rect(sp, scroller.Bounds.Size) : new Rect(Bounds.Size);
        if (byScroll || see != window) InvalidateVisual();
        (scrolling, scrolled, window) = (scroller, offset, see);

        if (item?.TranslatePoint(default, this) is not { } at || item.Bounds.Width < 1 || item.Bounds.Height < 1)
        {
            if (spot != null) Leave(byScroll);
            return;
        }
        var cut = item.FindAncestorOfType<Curtain>() is { Room: < double.PositiveInfinity } curtain ? curtain.Bounds.Height : double.PositiveInfinity;
        if (cut <= 0)
        {
            if (spot != null) Leave(true);
            return;
        }
        if (spot != null && spot.Cut != cut) { spot.Cut = cut; InvalidateVisual(); }
        var to = new Rect(at.X, at.Y + offset, item.Bounds.Width, item.Bounds.Height);
        object on = item.DataContext is ServerRow row ? row : item.DataContext is Shell && Item == "page" ? item : item.DataContext ?? item;
        var group = (item.DataContext as ServerRow)?.SubId;
        // another device has other servers; the menu stays the same one, and its lens glides
        if (Item == "server" && spot != null && !Equals(spot.List, list.DataContext)) { spot = null; leaving.Clear(); }
        if (spot != null && !Equals(spot.Group, group)) Leave(false); // each group has its own lens
        if (spot == null)
        {
            // it appears where the item is: no flight from the corner
            spot = new Spot { From = to, To = to, Now = to, Opacity = byScroll ? 1 : 0, On = on, Group = group, List = list.DataContext, Cut = cut };
        }
        else if (!ReferenceEquals(spot.On, on))
        {
            (spot.On, spot.From, spot.To, spot.Moved) = (on, spot.Now.Translate(new Vector(0, jump)), to, 0);
        }
        else if (to != spot.To)
        {
            // the list itself has changed: stay on the item
            spot.To = to;
            if (spot.Moved >= 1) spot.Now = to;
        }
        else return;
        InvalidateVisual();
        Go();
    }

    void Leave(bool atOnce)
    {
        if (!atOnce) leaving.Add(spot!);
        spot = null;
        InvalidateVisual();
        Go();
    }

    void Go()
    {
        if (running) return;
        if (!Motion.Allowed)
        {
            leaving.Clear();
            if (spot != null) (spot.Now, spot.Moved, spot.Opacity) = (spot.To, 1, 1);
            return;
        }
        running = true;
        double last = 0;
        Motion.Run(this, now =>
        {
            var dt = Math.Min(now - last, 50); // a new page takes long to make: the glide waits for it
            last = now;
            foreach (var s in leaving) s.Opacity = Math.Max(0, s.Opacity - dt / Motion.Mid);
            leaving.RemoveAll(s => s.Opacity <= 0);
            if (spot != null)
            {
                spot.Opacity = Math.Min(1, spot.Opacity + dt / Motion.Mid);
                spot.Moved = Math.Min(1, spot.Moved + dt / Motion.Slow);
                var t = spot.Moved >= 1 ? 1 : Motion.Spring.Ease(spot.Moved);
                double Mix(double a, double b) => a + (b - a) * t;
                spot.Now = new Rect(Mix(spot.From.X, spot.To.X), Mix(spot.From.Y, spot.To.Y), Math.Max(0, Mix(spot.From.Width, spot.To.Width)), Math.Max(0, Mix(spot.From.Height, spot.To.Height)));
            }
            InvalidateVisual();
            return running = leaving.Count > 0 || spot is { Moved: < 1 } or { Opacity: < 1 };
        });
    }

    protected override void OnDetachedFromVisualTree(VisualTreeAttachmentEventArgs e)
    {
        base.OnDetachedFromVisualTree(e);
        (spot, running) = (null, false);
        leaving.Clear();
    }

    public override void Render(DrawingContext ctx)
    {
        foreach (var s in leaving) Paint(ctx, s);
        if (spot != null) Paint(ctx, spot);
    }

    void Paint(DrawingContext ctx, Spot s)
    {
        var dark = ActualThemeVariant != ThemeVariant.Light;
        var list = Item == "server";
        var (top, bottom) = !dark ? ("#d9ffffff", "#8cffffff") : list ? ("#16ffffff", "#0dffffff") : ("#14ffffff", "#14ffffff");
        var fill = new LinearGradientBrush
        {
            StartPoint = RelativePoint.TopLeft, EndPoint = new RelativePoint(0, 1, RelativeUnit.Relative),
            GradientStops = { new(Color.Parse(top), 0), new(Color.Parse(bottom), 1) },
        };
        var edges = BoxShadows.Parse(!dark ? "inset 0 1 0 0 #ffffff, 0 0 0 0.5 #1a102a54, 0 6 16 -10 #59102a54"
            : list ? "inset 0 1 0 0 #24ffffff, 0 6 16 -10 #b3000000" : "inset 0 1 0 0 #1fffffff, inset 0 0 0 1 #0affffff");
        // items scrolled half out of view: so is the lens
        using (ctx.PushClip(s.Moved < 1 ? new Rect(Bounds.Size) : window.Inflate(new Thickness(8, 0))))
        using (ctx.PushClip(s.Cut < s.Now.Height ? new Rect(0, 0, Bounds.Width, Math.Max(0, s.Now.Y - scrolled + s.Cut)) : new Rect(Bounds.Size)))
        using (ctx.PushOpacity(Motion.Ease.Ease(s.Opacity)))
            ctx.DrawRectangle(fill, null, new RoundedRect(s.Now.Translate(new Vector(0, -scrolled)), Radius), edges);
    }
}

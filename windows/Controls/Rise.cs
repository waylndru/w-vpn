using Avalonia;
using Avalonia.Animation;
using Avalonia.Media;
using Avalonia.Styling;

namespace WVpn.Controls;

/// <summary>A page settles in as on the web (.page-enter): it fades in and rises a little; the old one is gone at once.</summary>
public sealed class Rise : IPageTransition
{
    public async Task Start(Visual? from, Visual? to, bool forward, CancellationToken ct)
    {
        if (from != null) from.IsVisible = false;
        if (to == null) return;
        to.IsVisible = true;
        if (!Motion.Allowed) return;
        await new Animation
        {
            Duration = TimeSpan.FromMilliseconds(Motion.Mid), Easing = Motion.Ease,
            Children =
            {
                new KeyFrame { Cue = new Cue(0), Setters = { new Setter(Visual.OpacityProperty, 0.0), new Setter(TranslateTransform.YProperty, 6.0) } },
                new KeyFrame { Cue = new Cue(1), Setters = { new Setter(Visual.OpacityProperty, 1.0), new Setter(TranslateTransform.YProperty, 0.0) } },
            },
        }.RunAsync(to, ct);
    }
}

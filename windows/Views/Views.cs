using System.Collections.Specialized;
using Avalonia;
using Avalonia.Animation;
using Avalonia.Controls;
using Avalonia.Data.Converters;
using Avalonia.Input;
using Avalonia.Input.Platform;
using Avalonia.Interactivity;
using Avalonia.Media.Imaging;
using Avalonia.Platform.Storage;
using Avalonia.Styling;
using Avalonia.Threading;
using WVpn.Core;
using WVpn.ViewModels;
using Page = WVpn.ViewModels.Page;

namespace WVpn.Views;

public static class Is
{
    public static readonly IValueConverter Page = new FuncValueConverter<Page, string, bool>((p, name) => p.ToString() == name);
}

public static class Copying
{
    /// <summary>Copies, and says so. Another program may be holding the clipboard: then nothing is copied.</summary>
    public static async Task Copy(Visual from, Shell? shell, string text, string done)
    {
        if (TopLevel.GetTopLevel(from)?.Clipboard is not { } c) return;
        try { await c.SetTextAsync(text); }
        catch (Exception e) { shell?.Say(L.T("Not copied: ", "Не скопировано: ") + e.Message, true); return; }
        shell?.Say(done);
    }
}

public partial class MainWindow : Window
{
    readonly ContentControl body;
    readonly Image before;

    public MainWindow()
    {
        InitializeComponent();
        body = this.FindControl<ContentControl>("Body")!;
        before = this.FindControl<Image>("Before")!;
        body.Content = new MainView();
        KeyDown += (_, e) =>
        {
            if (DataContext is not Shell { Dialog: not null } s) return;
            if (e.Key == Key.Escape) s.DismissCommand.Execute(null);
            else if (e.Key == Key.Enter && e.Source is not TextBox { AcceptsReturn: true } and not Button) s.AcceptCommand.Execute(null);
        };
    }

    protected override void OnOpened(EventArgs e)
    {
        base.OnOpened(e);
        Ground();
        ActualThemeVariantChanged += (_, _) => Ground();
    }

    [System.Runtime.InteropServices.DllImport("user32.dll", EntryPoint = "SetClassLongPtrW")]
    static extern nint SetClassLongPtr(nint window, int index, nint value);
    [System.Runtime.InteropServices.DllImport("gdi32.dll")]
    static extern nint CreateSolidBrush(int color);
    [System.Runtime.InteropServices.DllImport("gdi32.dll")]
    static extern bool DeleteObject(nint brush);

    /// <summary>What Windows fills a growing window with before it is drawn: the backdrop's colour, not nothing.</summary>
    void Ground()
    {
        if (!OperatingSystem.IsWindows() || TryGetPlatformHandle()?.Handle is not { } window) return;
        const int background = -10;
        var old = SetClassLongPtr(window, background, CreateSolidBrush(ActualThemeVariant == ThemeVariant.Light ? 0xfef9f6 : 0x1a0d06));
        if (old > 32) DeleteObject(old); // smaller ones are Windows' own colours
    }

    int blends;

    /// <summary>Changes the look, the window as it was fading away over the new one. The texts are fixed when a view is made.</summary>
    public async void Blend(Action change, bool texts)
    {
        var n = ++blends;
        RenderTargetBitmap? was = null;
        if (IsVisible && body.Bounds is { Width: >= 1, Height: >= 1 } b)
        {
            var px = new PixelSize((int)Math.Ceiling(b.Width * RenderScaling), (int)Math.Ceiling(b.Height * RenderScaling));
            was = new RenderTargetBitmap(px, new Vector(96 * RenderScaling, 96 * RenderScaling));
            was.Render(body);
            (before.Source, before.Opacity, before.IsVisible) = (was, 1, true);
        }
        change();
        if (texts) body.Content = new MainView();
        if (was == null) return;
        await new Animation
        {
            Duration = TimeSpan.FromMilliseconds(350), FillMode = FillMode.Forward,
            Children =
            {
                new KeyFrame { Cue = new Cue(0), Setters = { new Setter(OpacityProperty, 1.0) } },
                new KeyFrame { Cue = new Cue(1), Setters = { new Setter(OpacityProperty, 0.0) } },
            },
        }.RunAsync(before);
        if (n == blends) (before.IsVisible, before.Source) = (false, null);
        was.Dispose();
    }
}

public partial class MainView : UserControl
{
    public MainView() => InitializeComponent();

}

/// <summary>A field for JSON that checks and formats it.</summary>
public partial class JsonBox : UserControl
{
    public static readonly StyledProperty<string> TextProperty = AvaloniaProperty.Register<JsonBox, string>(nameof(Text), "", defaultBindingMode: Avalonia.Data.BindingMode.TwoWay);
    public static readonly StyledProperty<bool> IsReadOnlyProperty = AvaloniaProperty.Register<JsonBox, bool>(nameof(IsReadOnly));
    public static readonly StyledProperty<string> LabelProperty = AvaloniaProperty.Register<JsonBox, string>(nameof(Label), "JSON");
    public static readonly StyledProperty<string> FlawProperty = AvaloniaProperty.Register<JsonBox, string>(nameof(Flaw), "");
    public static readonly StyledProperty<bool> IsGoodProperty = AvaloniaProperty.Register<JsonBox, bool>(nameof(IsGood));
    public string Text { get => GetValue(TextProperty); set => SetValue(TextProperty, value); }
    public bool IsReadOnly { get => GetValue(IsReadOnlyProperty); set => SetValue(IsReadOnlyProperty, value); }
    public string Label { get => GetValue(LabelProperty); set => SetValue(LabelProperty, value); }
    /// <summary>What is wrong with the text, "" if nothing.</summary>
    public string Flaw { get => GetValue(FlawProperty); set => SetValue(FlawProperty, value); }
    public bool IsGood { get => GetValue(IsGoodProperty); set => SetValue(IsGoodProperty, value); }

    public JsonBox()
    {
        InitializeComponent();
        // Tab indents instead of leaving the field
        Box.AddHandler(KeyDownEvent, (_, e) =>
        {
            if (e.Key != Key.Tab || e.KeyModifiers != KeyModifiers.None || IsReadOnly) return;
            Box.SelectedText = "  ";
            e.Handled = true;
        }, RoutingStrategies.Tunnel);
    }

    protected override void OnPropertyChanged(AvaloniaPropertyChangedEventArgs e)
    {
        base.OnPropertyChanged(e);
        if (e.Property != TextProperty) return;
        Flaw = string.IsNullOrWhiteSpace(Text) ? "" : JsonText.Flaw(Text);
        IsGood = Flaw == "" && !string.IsNullOrWhiteSpace(Text);
    }

    async void Copy(object? sender, RoutedEventArgs e) =>
        await Copying.Copy(this, TopLevel.GetTopLevel(this)?.DataContext as Shell, Text, L.T("Copied", "Скопировано"));

    void Format(object? sender, RoutedEventArgs e) => Text = JsonText.Pretty(Text);
}

public partial class ServersView : UserControl
{
    public ServersView()
    {
        InitializeComponent();
        DataContextChanged += (_, _) =>
        {
            if (DataContext is not ServersPage page) return;
            page.Ease = Controls.Motion.Ease.Ease;
            var high = 54.0;
            page.RowHeight = () => high = List.GetRealizedContainers().FirstOrDefault(c => c.DataContext is ServerRow { Room: double.PositiveInfinity } && c.Bounds.Height > 20)?.Bounds.Height ?? high;
            page.Clock = step =>
            {
                if (!Controls.Motion.Allowed || TopLevel.GetTopLevel(this) == null) { step(double.MaxValue); return; }
                // the page left in the middle: to the end at once, or the group would stay half open
                Controls.Motion.Run(this, t => step(TopLevel.GetTopLevel(this) == null ? double.MaxValue : t));
            };
        };
    }

    void Pick(object? sender, RoutedEventArgs e)
    {
        // the row's own buttons are inside it, and their click comes here too
        if (!ReferenceEquals(e.Source, sender)) return;
        if (sender is Button { DataContext: ServerRow row } && DataContext is ServersPage page) _ = page.Shell.Select(row);
    }

    async void CopyLink(object? sender, RoutedEventArgs e)
    {
        if (sender is MenuItem { DataContext: ServerRow { Link: { } link } } && DataContext is ServersPage page)
            await Copying.Copy(this, page.Shell, link, L.T("Link copied", "Ссылка скопирована"));
    }
}

public partial class SubscriptionsView : UserControl
{
    public SubscriptionsView() => InitializeComponent();
}

public partial class SystemView : UserControl
{
    public SystemView() => InitializeComponent();
}

public partial class SettingsView : UserControl
{
    public SettingsView() => InitializeComponent();

    static readonly FilePickerFileType[] Kind = [new("JSON") { Patterns = ["*.json"] }];

    // else Windows offers the folder the window was started in, System32 for one started at sign-in
    static Task<IStorageFolder?> Documents(IStorageProvider files) => files.TryGetWellKnownFolderAsync(WellKnownFolder.Documents);

    async void CopyHwid(object? sender, RoutedEventArgs e)
    {
        if (DataContext is SettingsPage page) await Copying.Copy(this, page.Shell, page.Hwid, L.T("Copied", "Скопировано"));
    }

    async void SaveBackup(object? sender, RoutedEventArgs e)
    {
        if (DataContext is not SettingsPage page || TopLevel.GetTopLevel(this)?.StorageProvider is not { } files) return;
        await page.Shell.Try(async () =>
        {
            var text = await page.Backup();
            using var f = await files.SaveFilePickerAsync(new() { SuggestedStartLocation = await Documents(files), SuggestedFileName = $"w-vpn-{page.FileTag}{DateTime.Now:yyyy-MM-dd}.json", DefaultExtension = "json", FileTypeChoices = Kind });
            if (f == null) return;
            try
            {
                await using var s = await f.OpenWriteAsync();
                s.SetLength(0);
                await using var w = new StreamWriter(s);
                await w.WriteAsync(text);
            }
            catch (Exception x) when (x is IOException or UnauthorizedAccessException) { throw new ApiException(x.Message); }
            page.Shell.Say(L.T("Saved: ", "Сохранено: ") + f.Name);
        });
    }

    async void LoadBackup(object? sender, RoutedEventArgs e)
    {
        if (DataContext is not SettingsPage page || TopLevel.GetTopLevel(this)?.StorageProvider is not { } files) return;
        await page.Shell.Try(async () =>
        {
            if (await files.OpenFilePickerAsync(new() { SuggestedStartLocation = await Documents(files), FileTypeFilter = Kind }) is not [var f, ..]) return;
            try
            {
                using var r = new StreamReader(await f.OpenReadAsync());
                page.Restore(await r.ReadToEndAsync());
            }
            catch (Exception x) when (x is IOException or UnauthorizedAccessException) { throw new ApiException(x.Message); }
        });
    }
}

public partial class RoutesView : UserControl
{
    public RoutesView() => InitializeComponent();
}

public partial class LogsView : UserControl
{
    public LogsView()
    {
        InitializeComponent();
        // follow the end, unless the user has scrolled up to read
        List.ItemsView.CollectionChanged += (_, e) =>
        {
            if (e.Action == NotifyCollectionChangedAction.Add && AtEnd()) ToEnd();
        };
        AttachedToVisualTree += (_, _) => ToEnd();
    }

    bool AtEnd() => List.Scroll is not ScrollViewer s || s.Offset.Y >= s.Extent.Height - s.Viewport.Height - 40;

    void ToEnd() => Dispatcher.UIThread.Post(() => { if (List.ItemCount > 0) List.ScrollIntoView(List.ItemCount - 1); }, DispatcherPriority.Background);

    async void CopyAll(object? sender, RoutedEventArgs e)
    {
        if (DataContext is LogsPage page) await Copying.Copy(this, page.Shell, page.Everything, L.T("Copied", "Скопировано"));
    }
}

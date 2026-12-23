using System.Collections.Specialized;
using Avalonia.Controls;
using Avalonia.Data.Converters;
using Avalonia.Input;
using Avalonia.Input.Platform;
using Avalonia.Interactivity;
using Avalonia.Platform.Storage;
using Avalonia.Threading;
using WVpn.Core;
using WVpn.ViewModels;
using Page = WVpn.ViewModels.Page;

namespace WVpn.Views;

public static class Is
{
    public static readonly IValueConverter Page = new FuncValueConverter<Page, string, bool>((p, name) => p.ToString() == name);
}

public partial class MainWindow : Window
{
    public MainWindow()
    {
        InitializeComponent();
        KeyDown += (_, e) =>
        {
            if (DataContext is not Shell { Dialog: not null } s) return;
            if (e.Key == Key.Escape) s.DismissCommand.Execute(null);
            else if (e.Key == Key.Enter && e.Source is not TextBox { AcceptsReturn: true } and not Button) s.AcceptCommand.Execute(null);
        };
    }

    async void CopyJson(object? sender, RoutedEventArgs e)
    {
        if (sender is not Button { DataContext: JsonDialog d } || Clipboard is not { } c) return;
        await c.SetTextAsync(d.Text);
        (DataContext as Shell)?.Say(L.T("Copied", "Скопировано"));
    }
}

public partial class ServersView : UserControl
{
    public ServersView() => InitializeComponent();

    void Pick(object? sender, RoutedEventArgs e)
    {
        // the row's own buttons are inside it, and their click comes here too
        if (!ReferenceEquals(e.Source, sender)) return;
        if (sender is Button { DataContext: ServerRow row } && DataContext is ServersPage page) _ = page.Shell.Select(row);
    }

    async void CopyLink(object? sender, RoutedEventArgs e)
    {
        if (sender is not MenuItem { DataContext: ServerRow { Link: { } link } } || DataContext is not ServersPage page) return;
        if (TopLevel.GetTopLevel(this)?.Clipboard is { } c) await c.SetTextAsync(link);
        page.Shell.Say(L.T("Link copied", "Ссылка скопирована"));
    }
}

public partial class SubscriptionsView : UserControl
{
    public SubscriptionsView() => InitializeComponent();
}

public partial class SettingsView : UserControl
{
    public SettingsView() => InitializeComponent();

    static readonly FilePickerFileType[] Kind = [new("JSON") { Patterns = ["*.json"] }];

    // else Windows offers the folder the window was started in, System32 for one started at sign-in
    static Task<IStorageFolder?> Documents(IStorageProvider files) => files.TryGetWellKnownFolderAsync(WellKnownFolder.Documents);

    async void SaveBackup(object? sender, RoutedEventArgs e)
    {
        if (DataContext is not SettingsPage page || TopLevel.GetTopLevel(this)?.StorageProvider is not { } files) return;
        await page.Shell.Try(async () =>
        {
            var text = await page.Backup();
            using var f = await files.SaveFilePickerAsync(new() { SuggestedStartLocation = await Documents(files), SuggestedFileName = $"w-vpn-{DateTime.Now:yyyy-MM-dd}.json", DefaultExtension = "json", FileTypeChoices = Kind });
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
        if (DataContext is not LogsPage page || TopLevel.GetTopLevel(this)?.Clipboard is not { } c) return;
        await c.SetTextAsync(page.Everything);
    }
}

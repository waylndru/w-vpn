using System.Globalization;

namespace WVpn.Core;

/// <summary>The window's texts. The language is set before a window is made; a change makes a new window.</summary>
public static class L
{
    public static bool Ru { get; private set; }
    public static CultureInfo Culture { get; private set; } = CultureInfo.InvariantCulture;

    public static void Use(string language)
    {
        Ru = (language == "" ? CultureInfo.InstalledUICulture.TwoLetterISOLanguageName : language) == "ru";
        try { Culture = CultureInfo.GetCultureInfo(Ru ? "ru-RU" : "en-GB"); } catch (CultureNotFoundException) { }
    }

    public static string T(string en, string ru) => Ru ? ru : en;

    public static string Servers => T("Servers", "Серверы");
    public static string Subscriptions => T("Subscriptions", "Подписки");
    public static string Logs => T("Log", "Журнал");
    public static string Settings => T("Settings", "Настройки");

    public static string Connect => T("Connect", "Подключить");
    public static string Disconnect => T("Disconnect", "Отключить");
    public static string Open => T("Open w-vpn", "Открыть w-vpn");
    public static string Quit => T("Quit", "Выйти");
    public static string QuitKeep => T("Quit, keep the VPN on", "Выйти, VPN оставить");
    public static string QuitOff => T("Disconnect and quit", "Отключить и выйти");

    public static string Download => T("Download", "Приём");
    public static string Upload => T("Upload", "Отдача");
    public static string Uptime => T("Time", "Время");
    public static string Search => T("Search servers", "Найти сервер");
    public static string Add => T("Add", "Добавить");
    public static string TestAll => T("Test all", "Проверить все");
    public static string TestHint => T("Test the delay", "Проверить задержку");
    public static string More => T("More", "Ещё");
    public static string NoServers => T("No servers yet", "Серверов пока нет");
    public static string NoServersHint => T("Add a subscription address or a server link: vless, vmess, trojan, ss, hy2.",
        "Добавьте адрес подписки или ссылку на сервер: vless, vmess, trojan, ss, hy2.");
    public static string NothingFound => T("Nothing found", "Ничего не найдено");
    public static string CopyLink => T("Copy link", "Скопировать ссылку");
    public static string Rename => T("Rename", "Переименовать");
    public static string Delete => T("Delete", "Удалить");
    public static string Cancel => T("Cancel", "Отмена");
    public static string Save => T("Save", "Сохранить");
    public static string Edit => T("Edit", "Изменить");
    public static string Update => T("Update", "Обновить");
    public static string Name => T("Name", "Название");

    public static string AddTitle => T("Add servers", "Добавить серверы");
    public static string AddText => T("Subscription address, server links or an Xray config", "Адрес подписки, ссылки на серверы или конфиг Xray");
    public static string AddName => T("Name (optional)", "Название (необязательно)");

    public static string NoSubs => T("No subscriptions yet", "Подписок пока нет");
    public static string NoSubsHint => T("A subscription brings its servers and keeps them up to date.", "Подписка приносит серверы и сама их обновляет.");
    public static string Support => T("Support", "Поддержка");
    public static string SubEdit => T("Subscription", "Подписка");
    public static string Address => T("Address", "Адрес");
    public static string AutoUpdate => T("Update on its own", "Обновлять автоматически");
    public static string Every => T("Hours between updates (0: as the subscription says)", "Часов между обновлениями (0: как указано в подписке)");

    public static string LogFilter => T("Filter", "Фильтр");
    public static string Copy => T("Copy all", "Скопировать всё");
    public static string LogEmpty => T("Nothing here yet", "Здесь пока пусто");

    public static string Connection => T("Connection", "Подключение");
    public static string ModeLabel => T("What goes through the VPN", "Что идёт через VPN");
    public static string ModeTun => T("Whole PC", "Весь компьютер");
    public static string ModeProxy => T("Browsers", "Браузеры");
    public static string ModeBoth => T("Both ways", "Оба способа");
    public static string KillSwitch => T("Block the internet if the VPN drops", "Блокировать интернет, если VPN упал");
    public static string Kill => "Kill switch";
    public static string ProxyPort => T("Proxy port", "Порт прокси");
    public static string AppSection => T("App", "Приложение");
    public static string StartUp => T("Open in the tray when Windows starts", "Запускать в трее вместе с Windows");
    public static string StartUpHint => T("The VPN itself comes back after a restart either way: its service does that.",
        "Сам VPN после перезагрузки включается в любом случае, этим занимается служба.");
    public static string ThemeLabel => T("Theme", "Тема");
    public static string AsWindows => T("As Windows", "Как в Windows");
    public static string Dark => T("Dark", "Тёмная");
    public static string Light => T("Light", "Светлая");
    public static string LanguageLabel => T("Language", "Язык");
    public static string Tests => T("Delay tests", "Проверка задержки");
    public static string AutoTest => T("Test the servers in the background", "Проверять серверы в фоне");
    public static string AutoTestEvery => T("Minutes between tests", "Минут между проверками");
    public static string TestUrl => T("Address to open", "Какой адрес открывать");
    public static string Requests => T("Subscription requests", "Запросы подписок");
    public static string RequestsHint => T("The panel chooses the format by User-Agent and counts devices by HWID.",
        "По User-Agent панель выбирает формат ответа, по HWID считает устройства.");
    public static string SendHwid => T("Send the HWID", "Отправлять HWID");
    public static string WebHint => T("Routing, DNS, Xray versions and backups are still in the web interface on this PC.",
        "Маршруты, DNS, версии Xray и резервные копии пока в веб-интерфейсе на этом компьютере.");
    public static string OpenWeb => T("Open the web interface", "Открыть веб-интерфейс");
}

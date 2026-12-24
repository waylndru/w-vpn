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
    public static string Uptime => T("Uptime", "Время работы");
    public static string Processor => T("CPU", "Процессор");
    public static string NotUpdated => T("not updated", "не обновилась");
    public static string BalancerTitle => T("Balancer", "Балансировщик");
    public static string Search => T("Search servers", "Найти сервер");
    public static string Add => T("Add", "Добавить");
    public static string TestAll => T("Test all", "Проверить все");
    public static string UpdateSub => T("Update the subscription", "Обновить подписку");
    public static string TestHint => T("Test the delay", "Проверить задержку");
    public static string More => T("More", "Ещё");
    public static string NoServers => T("No servers yet", "Серверов пока нет");
    public static string NoServersHint => T("Add a subscription address, a server link (vless, vmess, trojan, ss, hy2) or an Xray config.",
        "Добавьте адрес подписки, ссылку на сервер (vless, vmess, trojan, ss, hy2) или конфиг Xray.");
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
    public static string WebPage => T("Web page", "Сайт");
    public static string Support => T("Support", "Поддержка");
    public static string SubUserAgent => T("User-Agent (empty: the one from Settings)", "User-Agent (пусто: как в настройках)");
    public static string SubEdit => T("Subscription", "Подписка");
    public static string Address => T("Address", "Адрес");
    public static string AutoUpdate => T("Update on its own", "Обновлять автоматически");
    public static string Every => T("Hours between updates (0: as the subscription says)", "Часов между обновлениями (0: как указано в подписке)");

    public static string LogFilter => T("Filter", "Фильтр");
    public static string Copy => T("Copy all", "Скопировать всё");
    public static string LogPause => T("Pause", "Пауза");
    public static string LogResume => T("Resume", "Продолжить");
    public static string LogClear => T("Clear", "Очистить");
    public static string LogEmpty => T("Nothing here yet", "Здесь пока пусто");

    public static string Connection => T("Connection", "Подключение");
    public static string ModeLabel => T("What goes through the VPN", "Что идёт через VPN");
    public static string ModeTun => T("Whole PC", "Весь компьютер");
    public static string ModeProxy => T("Browsers", "Браузеры");
    public static string ModeBoth => T("Both ways", "Оба способа");
    public static string Kill => "Kill switch";
    public static string ProxyPort => T("Proxy port", "Порт прокси");
    public static string SystemTitle => T("System", "Система");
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
    public static string AutoTestHint => T("One at a time; the VPN keeps running, the tests take some CPU.", "По одному. VPN при этом работает, проверки занимают процессор.");
    public static string AutoTestEvery => T("Minutes between tests", "Минут между проверками");
    public static string TestUrl => T("Address to open", "Какой адрес открывать");
    public static string Requests => T("Subscription requests", "Запросы подписок");
    public static string RequestsHint => T("The panel chooses the format by User-Agent and counts devices by HWID.",
        "По User-Agent панель выбирает формат ответа, по HWID считает устройства.");
    public static string SendHwid => T("Send the HWID", "Отправлять HWID");
    public static string OpenWeb => T("Open the web interface", "Открыть веб-интерфейс");

    public static string Routes => T("Routing", "Маршруты");
    public static string RoutesFor => T("For servers added by a link. Servers that come as Xray JSON follow the rules of their provider.",
        "Для серверов, добавленных ссылкой. Серверы в формате Xray JSON работают по правилам провайдера.");
    public static string RulesTitle => T("Where traffic goes", "Куда идёт трафик");
    public static string RulesAll => T("All through the VPN", "Всё через VPN");
    public static string RulesRussia => T("Russia direct", "Россия напрямую");
    public static string RulesBlocked => T("Only blocked sites", "Только заблокированное");
    public static string RulesOwn => T("Own rules", "Свои правила");
    public static string RulesHint => T("The Xray \"routing\" object. Tags: proxy is the server, direct is past the VPN, block. What no rule names goes to proxy.",
        "Объект routing из Xray. Теги: proxy это сервер, direct мимо VPN, block запрет. Всё, чего нет в правилах, идёт в proxy.");

    public static string GeoTitle => T("Geo files", "Geo-файлы");
    public static string GeoHint => T("Lists of sites and addresses by country for the rules.", "Списки сайтов и адресов по странам для правил.");
    public static string GeoUpdate => T("Update now", "Обновить");
    public static string GeoIpUrl => T("Address of geoip.dat", "Адрес geoip.dat");
    public static string GeoSiteUrl => T("Address of geosite.dat", "Адрес geosite.dat");
    public static string CoreTitle => T("Xray version", "Версия Xray");
    public static string CoreHint => T("The new version is tried with the current config first. The VPN restarts.",
        "Новая версия сначала проверяется на текущем конфиге. VPN перезапустится.");
    public static string CoreOther => T("Another version", "Другая версия");
    public static string CoreSwitch => T("Switch", "Сменить");
    public static string CoreCheck => T("Check for updates", "Проверить обновления");
    public static string BackupTitle => T("Backup", "Резервная копия");
    public static string BackupHint => T("Servers, subscriptions and settings in one file, also for w-vpn on a router. It holds addresses and keys: do not share it. The HWID stays out of it.",
        "Серверы, подписки и настройки одним файлом, подходит и для w-vpn на роутере. Внутри адреса и ключи, никому его не отдавайте. HWID в него не входит.");
    public static string BackupSave => T("Save to a file…", "Сохранить в файл…");
    public static string BackupLoad => T("Restore…", "Восстановить…");
    public static string ServerJson => T("Config (JSON)", "Конфиг (JSON)");
    public static string Format => T("Format", "Выровнять");
    public static string CopyText => T("Copy", "Скопировать");

    public static string ThisPc => T("This PC", "Этот компьютер");
    public static string Router => T("Router", "Роутер");
    public static string RouterAdd => T("Add a router", "Добавить роутер");
    public static string RouterWait => T("Connecting to the router…", "Соединение с роутером…");
    public static string RouterRemove => T("Remove", "Убрать");
    public static string RouterAddress => T("Address of w-vpn on the router, in the local network", "Адрес w-vpn на роутере, в локальной сети");
    public static string SignInName => T("User name", "Имя для входа");
    public static string Password => T("Password", "Пароль");
    public static string PasswordSame => T("Leave the password empty to keep it", "Пустой пароль: оставить прежний");
    public static string PasswordKept => T("The password is kept on this PC, encrypted by Windows.", "Пароль хранится на этом компьютере в зашифрованном Windows виде.");
    public static string PasswordNew => T("New password, at least 6 characters", "Новый пароль, не короче 6 символов");
    public static string PasswordAgain => T("The new password again", "Новый пароль ещё раз");
    public static string PasswordDefault => T("The password is still the default one.", "Пароль всё ещё стандартный.");
    public static string PasswordDefaultGo => T("Change it in Settings", "Сменить в настройках");
    public static string PasswordChange => T("Change the password", "Сменить пароль");
    public static string Lan => T("Local network", "Локальная сеть");
    public static string Dns => T("DNS server", "DNS-сервер");
    public static string DnsServerHint => T("Answers the network's DNS requests through Xray. Off: the router resolves names as before.", "Отвечает на DNS-запросы сети через Xray. Выключен: роутер определяет адреса как раньше.");
    public static string DnsPort => T("DNS port", "Порт DNS");
    public static string Proxy => T("SOCKS5 and HTTP proxy", "Прокси SOCKS5 и HTTP");
    public static string ProxyHint => T("For devices and apps that use the VPN without changes to the routes of the router.", "Для устройств и программ, которым нужен VPN без изменения маршрутов на роутере.");
    public static string Mtu => T("MTU of the tunnel", "MTU туннеля");
    public static string TestTimeout => T("Seconds to wait for an answer", "Сколько секунд ждать ответа");
    public static string HwidNew => T("New", "Новый");
    public static string DeviceModel => T("Device model", "Модель устройства");
    public static string DeviceOs => T("System", "Система");
    public static string OsVersion => T("System version", "Версия системы");
    public static string LogHint => T("Kept in memory only, the newest 3000 lines: nothing is written to the disk. A restart clears it.", "Хранится только в памяти, последние 3000 строк: на диск ничего не пишется. После перезапуска начинается заново.");
    public static string LogLevel => T("Log level", "Уровень логирования");
    public static string AccessLog => T("List every connection", "Записывать все соединения");
    public static string AccessLogHint => T("Which device opened what and where it went: proxy, direct or block. To look for a problem; it takes CPU and soon pushes out the other messages.", "Какое устройство куда обратилось и как пошло: proxy, direct или block. Для поиска проблем: занимает процессор и быстро вытесняет остальные сообщения.");
    public static string RunningConfig => T("Running config", "Рабочий конфиг");
}

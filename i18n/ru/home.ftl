# Messages start with "home-".

home-title = Главная
home-navigation = Навигация
home-done = Готово
home-undo = Отменить
home-open = Открыть
home-unknown = Неизвестно
home-was = Было: { $name }
home-no-data = Нет данных
home-for = { $what }: { $name }
home-see-why = Причина по нажатию
home-shared = Общее
home-others = Другие аккаунты:
home-others-count = Другие аккаунты: { $count }
home-has-warnings = { $name }, есть предупреждения
home-failed = Не удалось изменить «{ $name }»
home-more = Другие действия: { $name }
home-fold = Свернуть плитки «{ $name }»
home-unfold = Показать плитки «{ $name }»
home-login = Войти
home-copy-proxy = Скопировать адрес SOCKS5 «{ $name }»
home-copy-ip = Скопировать адрес «{ $name }»
home-choose-exit = Выбрать exit node
home-open-accounts = Открыть аккаунты
home-open-settings = Открыть настройки
home-open-diagnostics = Открыть диагностику

home-sent = Ждём ответа…
home-browser = Ждём вход в браузере…
home-approval = Его одобряет администратор tailnet
home-reason = Причина
home-log = Журнал
home-wait-start = Запуск идёт дольше обычного
home-wait-start-info = tailscaled ещё не сообщил, что делает. Почему, может быть видно в журнале. Остановить аккаунт можно в меню рядом с большой кнопкой.
home-wait-connect = Подключение идёт дольше обычного
home-wait-server = Сервер не отвечает, пробуем ещё
home-wait-info =
    Соединению могут мешать программы обхода блокировок (например, zapret), прокси или другой VPN.
    tailscaled сам продолжает попытки. Подробности есть в журнале.
home-wait-browser = Уже вошли? Ответ может идти пару минут
home-wait-browser-info =
    Если вы ещё не вошли, закончите вход в браузере.
    Если уже вошли, подождите. Если соединение оборвалось, tailscaled заметит это примерно через 3 минуты и сам спросит ещё раз. Не запрашивайте новую ссылку: вход по прежней тогда не сработает.
    Мешать могут программы обхода блокировок (например, zapret), прокси или другой VPN.

home-view = Вид главной
home-view-hint = У каждого вида свои плитки. Если сменить вид, они не изменятся.
home-view-phone = Как в телефоне
home-view-accounts = По аккаунтам
home-view-one = Один аккаунт
home-view-all = Общий обзор
home-edit = Изменить главную
home-edit-short = Изменить
home-edit-title = Изменение главной
home-edit-title-hint = Порядок, размер и набор плиток, число колонок. Скрытое можно там же вернуть, и оно всегда есть в навигации.
home-edit-hint = Перетащите плитку или откройте её меню
home-edit-how = Как менять плитки
home-edit-keys = { $os ->
        [macos]
            Клавиша Tab выбирает плитку, стрелки переходят между плитками, а с Option двигают плитку.
            Return меняет размер, Delete скрывает, Command+Z отменяет последнее изменение.
            Всё это есть и в меню по правому клику или Control+Return. Изменения сохраняются сразу.
       *[other]
            Клавиша Tab выбирает плитку, стрелки переходят между плитками, а с Alt двигают плитку.
            Enter меняет размер, Delete скрывает, Ctrl+Z отменяет последнее изменение.
            Всё это есть и в меню по правому клику или Shift+F10. Изменения сохраняются сразу.
    }
home-columns = Колонок, не больше
home-nothing-now = Сейчас показывать нечего
home-columns-auto = Авто
home-order-up = Поднять «{ $name }»
home-order-down = Опустить «{ $name }»
home-add-tile = Добавить плитку…
home-add-title = Что добавить
home-add-none = Все плитки уже на главной.
home-reset = Сбросить…
home-reset-title = Сбросить «{ $name }»?
home-reset-text = Плитки, колонки и порядок в этом виде станут обычными. Пока окно открыто, это можно отменить.
home-reset-yes = Сбросить
home-damaged = Не удалось полностью прочитать раскладку главной
home-damaged-text = То, что не прочиталось, выглядит как обычно. Файл не изменится, пока вы не измените эту часть или не сбросите этот вид.
home-not-saved = Изменения не сохраняются

home-menu-earlier = Переместить раньше
home-menu-later = Переместить дальше
home-menu-widen = На всю строку
home-menu-narrow = В одну ячейку
home-menu-hide = Скрыть
home-menu-fixed = Нельзя скрыть
home-tile-more = Действия: { $name }
home-tile-hide = Скрыть: { $name }
home-tile-fixed = Нельзя скрыть: { $name }
home-tile-widen = На всю строку: { $name }
home-tile-narrow = В одну ячейку: { $name }

home-tile-status = Подключение
home-tile-exit = Exit node
home-tile-devices = Устройства
home-tile-files = Файлы
home-tile-proxy = Адрес прокси
home-tile-kill = Kill switch
home-tile-send = Отправить файл
home-tile-check = Проверка прокси
home-tile-system-proxy = Системный прокси
home-tile-accounts = Аккаунты
home-tile-diagnostics = Диагностика
home-tile-apps = Программы
home-tile-add = Добавить аккаунт
home-tile-settings = Настройки
home-about-status = Состояние аккаунта, главная кнопка и exit node
home-about-exit = Exit node для программ с прокси и то, что его защищает
home-about-devices = Сколько устройств в сети, как до них дойти и самые активные
home-about-files = Что сейчас отправляется и принимается
home-about-proxy = Адреса SOCKS5 и HTTP, у каждого кнопка копирования
home-about-kill = Включён ли он и блокирует ли сейчас
home-about-send = Открывает страницу отправки файлов
home-about-check = Открывает страницу, где можно проверить прокси
home-about-system-proxy = Менял ли его TailSocks и для какого аккаунта
home-about-accounts = Сколько аккаунтов подключено
home-about-diagnostics = Есть ли предупреждения, для всех аккаунтов
home-about-apps = Браузер через прокси и настройки для программ
home-about-add = Открывает форму нового аккаунта
home-about-settings = Все настройки, в том числе главной

# They open a page.
home-tile-log = Журнал
home-tile-dns = DNS
home-tile-netcheck = Проверка сети
home-tile-serve = Что доступно
home-tile-tailnet-map = Карта сети
home-tile-drive = Общие папки
home-tile-managed = Управляемые устройства
home-tile-lock = Tailnet Lock
home-tile-dns-settings = Настройки DNS
home-tile-speed = Скорость
home-tile-history = История связи
home-tile-tailcat = TailCat
home-tile-admin = Админ-консоль
home-tile-scan = QR-код
home-about-log = Предупреждения tailscaled и последняя строка журнала
home-about-dns = MagicDNS, кто отвечает на прочие имена, и split DNS
home-about-netcheck = Последняя проверка сети: UDP, NAT и ближайший relay. Сама не начинается
home-about-serve = Подсети, открытые службы и открыто ли что-то в интернет
home-about-tailnet-map = Маленькая карта устройств вокруг этого
home-about-drive = Даёт ли этот компьютер доступ к папкам
home-about-managed = Сколько устройств управляется отсюда. Без них на главной не видна
home-about-lock = Открывает состояние Tailnet Lock
home-about-dns-settings = Открывает настройки DNS аккаунта
home-about-speed = Скорость и график за минуту. Измеряет, только пока плитка видна
home-about-history = Какой была связь последние 6 часов
home-about-tailcat = Сколько туннелей TailCat включено
home-about-admin = Открывает админ-консоль
home-about-scan = Открывает чтение QR-кода

# Shorter than the same "accounts-state-…".
home-state-waiting = Сбой, скоро запустится снова
home-state-failed = Не работает
home-state-no-state = Ждёт управляющий сервер
home-state-needs-approval = Устройство ждёт одобрения
home-state-other-user = Занят другим пользователем
home-state-unknown = Неизвестно: { $state }
home-connected-blocked = Kill switch блокирует
home-exit-line = Exit node: { $name }
home-exit-line-gone = Exit node: { $name }, недоступен
home-exit-line-none = Exit node не выбран
home-exit-none = Не выбран
home-exit-direct = Сайты открываются напрямую
home-exit-gone = { $name } недоступен
home-exit-waits = Напрямую, пока не вернётся { $name }
home-exit-waits-text = Exit node не выбран, поэтому программы с прокси этого аккаунта подключаются напрямую. Когда узел вернётся, он будет выбран снова сам.
home-exit-may-be-direct = Подключения могут идти напрямую
home-exit-kill = Kill switch включён
home-exit-no-kill = Без kill switch
home-exit-blocked = Kill switch блокирует
home-exit-kill-unknown = Работает ли kill switch, неизвестно
home-devices-online = { $online } из { $all } в сети
home-devices-others = Кроме этого устройства
home-files-old = Об этом не сообщается
home-files-waiting = Полученные файлы ждут
home-files-sending = Отправляется: { $count }%
home-files-sending-some = Отправляется
home-files-to = { $file } на { $name }
home-files-receiving = Принимается
home-files-queued = Ждут отправки: { $count }
home-files-failed = Не отправлено: { $count }
home-files-none = Передач нет
home-files-last = Последний полученный: { $name }
# With a no-break space, so that the port stays on the row of "HTTP".
home-proxy-ports = SOCKS5, HTTP:{ " " }{ $name }
home-proxy-no-tailnet = Нет подключения к tailnet
home-proxy-off = Прокси не работает
home-proxy-unknown = Работает ли он, неизвестно
home-kill-on = Включён
home-kill-off = Не включён
home-kill-off-hint = Возможны прямые подключения
home-kill-off-info = Если маршрута через exit node нет, подключения могут идти напрямую.
home-kill-blocking = Блокирует
home-kill-why = Нет маршрута
home-kill-no-route = Маршрута через exit node нет
home-kill-no-exit = Нет exit node
home-kill-direct = Подключения могут идти напрямую
home-kill-dns = Имена запрашивались напрямую
home-kill-ready = О блокировке не сообщалось
home-kill-not-running = Не защищает: tailscaled не запущен
home-kill-unknown = Работает ли он сейчас, неизвестно
home-send-choose = Выбрать файлы
home-send-drop = Или перетащите их в окно
home-send-not-now = Сейчас нельзя
home-check-hint = Сама не запускается
home-apps = Настроить программы
home-apps-hint = Браузер, SSH и другие
home-add = Добавить
home-add-hint = Tailscale или свой сервер
home-settings-hint = TailSocks и аккаунты
home-accounts = { $connected } из { $all } подключены
home-accounts-none = Пока нет
home-diagnostics-look = Есть что проверить
home-diagnostics-none = Проблем не сообщалось
home-diagnostics-running = По запущенным аккаунтам
home-diagnostics-no-account = Запущенных аккаунтов нет
home-system-off = TailSocks его не меняет
home-system-on = TailSocks включил его для «{ $name }»
home-system-look = Проверить: «Программы»
home-system-not-here = Здесь недоступен
home-system-folder = Нужна обычная папка данных
home-system-unreadable = Запись не читается
home-system-account-unknown = Состояние аккаунта неизвестно
home-system-not-connected = Аккаунт не подключён
home-system-no-account = Аккаунт удалён
home-system-moved = У аккаунта теперь другой порт

home-alert-more = ещё { $count }
home-alert-show = { $what }. Показать подробности
home-alert-hide = { $what }. Скрыть подробности
home-warn-problem = Есть проблема
home-warn-blocked = Маршрута через { $name } нет
home-warn-blocked-text = Kill switch отклоняет подключения и запросы имён через прокси этого аккаунта, которые пошли бы напрямую. Программы без этих прокси он не защищает.
home-warn-blocked-advice = Если это появилось при подключении, немного подождите. Если не проходит, выберите другой exit node или отключите его. Без exit node сайты увидят адрес этого устройства.
home-warn-gone-open = Kill switch не включён, поэтому программы с прокси этого аккаунта могут подключаться напрямую.
home-warn-gone-kill = Kill switch включён. Программы без прокси этого аккаунта он не защищает.
home-warn-no-exit = Kill switch включён, но exit node не выбран
home-warn-stop-not-saved = Не удалось сохранить остановку
home-warn-more = { $count ->
        [one] И ещё { $count } предупреждение
        [few] И ещё { $count } предупреждения
       *[other] И ещё { $count } предупреждений
    }
home-reach-may-be-open = Устройствам в tailnet может быть доступно то, что в настройках показано закрытым. У остановленного аккаунта открытых прокси нет.
home-reach-not-applied = То, что вы открыли для tailnet, ещё не открыто. Всё, что показано закрытым, недоступно.
home-reach-all-closed = Устройствам в tailnet сейчас ничего не доступно на этом компьютере, даже то, что в настройках показано открытым.

home-mac-style = Стиль macOS
home-mac-style-hint = Цвета, скругления и боковая панель. Настройка влияет только на вид в macOS.
home-mac-style-auto = Как в этой версии macOS
home-mac-style-previous = Прежний, до macOS 26
home-mac-style-new = Новый, с macOS 26
home-transparency = Прозрачность боковой панели
home-transparency-hint = Только если это разрешает система. Новое стекло macOS (Liquid Glass) TailSocks не использует.
home-transparency-system = Как в системе
home-transparency-less = Меньше
home-transparency-off = Выключена
home-back = Фон окна
home-back-hint = «Автоматически» — это Mica, если эта версия Windows официально её поддерживает. Иначе окно непрозрачное. Mica, Mica Alt и Acrylic Windows обычно показывает, только пока окно активно. «Сплошной» фон никогда не просвечивает. С «Оставить системе» TailSocks не ставит свой фон, чтобы его могла задать программа вроде мода Windhawk «Translucent Windows». Без такой программы сквозь окно видно то, что за ним.
home-back-auto = Автоматически
home-back-mica = Mica
home-back-mica-alt = Mica Alt
home-back-acrylic = Acrylic
home-back-blur = Размытие
home-back-undocumented = { $name } (официально не поддерживается)
home-back-slow = { $name } (официально не поддерживается, окно может двигаться рывками)
home-back-solid = Сплошной
home-back-system = Оставить системе (Translucent Windows)
home-back-restart = Окно станет прозрачным после перезапуска TailSocks.
home-tint = Плотность панелей
home-tint-hint = Насколько навигация и страницы закрывают фон окна. «Обычная» — как в Windows 11.
home-tint-none = Нет
home-tint-light = Слабая
home-tint-standard = Обычная
home-tint-opaque = Только для прозрачного окна.
home-titlebar = Заголовок окна
home-titlebar-hint = «Как в Windows 11» рисует сам TailSocks, со Snap Layouts на кнопке «Развернуть». «Системный» — обычный заголовок Windows. Если окно не двигается или не закрывается, запустите TailSocks с --system-frame.
home-titlebar-fluent = Как в Windows 11
home-titlebar-system = Системный
home-titlebar-restart = Изменится после перезапуска TailSocks.
home-opaque-choose = Окно непрозрачное: для этой версии Windows автоматически выбрать нечего. Фон можно выбрать ниже.
home-opaque-system =Сейчас окно непрозрачное: так заданы прозрачность или контраст в настройках системы.
home-opaque-no-material = Окно непрозрачное: в этой версии системы нет подходящего фона для него.
home-opaque-unknown = Окно непрозрачное: TailSocks не может прочитать настройки прозрачности и контраста системы.
home-opaque-failed = Окно непрозрачное: система не смогла сделать для него прозрачный фон:

# Что плитки говорят сверх двух строк.
home-info-direct-count = { $count } напрямую
home-info-relayed-count = { $count } через relay
home-info-direct = напрямую
home-info-relay = relay { $where }
home-info-peer-relay = peer relay
home-info-offline = Не в сети
home-info-not-measured = Ещё не измерялось
home-info-measure-hint = Кнопка измеряет один раз
home-info-measure = Измерить
home-info-measure-of = Измерить сеть «{ $name }»
home-info-measure-failed = Проверка не удалась
home-info-udp = UDP работает
home-info-udp-blocked = UDP заблокирован
home-info-udp-unknown = UDP: неизвестно
home-info-nat-hard = Сложный NAT
home-info-nat-easy = Простой NAT
home-info-dns-off = DNS tailnet выключен
home-info-dns-off-hint = На все имена отвечает система
home-info-dns-tailscaled = Прокси: DNS Tailscale
home-info-dns-doh = Прокси: ваш DNS-over-HTTPS
home-info-magic-on = MagicDNS включён
home-info-magic-off = MagicDNS выключен
home-info-dns-system = Прочие имена: система
home-info-dns-exit = Через выходной узел
home-info-dns-exit-or-system = Выходной узел или система
home-info-dns-servers = { $name } и ещё { $count }
home-info-dns-split = Split DNS: { $count ->
    [one] { $count } домен
    [few] { $count } домена
   *[other] { $count } доменов
}
home-info-funnel-on = Открыто в интернет
home-info-shared-none = Ничего не открыто
home-info-shared = Открыто: { $count }
home-info-routes = { $count ->
    [one] { $count } подсеть
    [few] { $count } подсети
   *[other] { $count } подсетей
}
home-info-routes-unknown = Подсети: неизвестно
home-info-funnel-ports = Порты Funnel: { $name }
home-info-no-warnings = Нет предупреждений
home-info-warnings = { $count ->
    [one] { $count } предупреждение
    [few] { $count } предупреждения
   *[other] { $count } предупреждений
}
home-info-and-more = { $name } и ещё { $count }
home-info-change-exit = Сменить
home-info-change-exit-of = Сменить выходной узел «{ $name }»
home-info-exit-none = Без выходного узла
home-info-exit-offline = { $name } (не в сети)
home-info-exit-all = Все выходные узлы…
home-info-sharing = { $count ->
    [one] Открыта { $count } папка
    [few] Открыто { $count } папки
   *[other] Открыто { $count } папок
}
home-info-sharing-problem = Общий доступ не работает
home-info-sharing-off = Папки не открыты
home-info-downloads = { $count ->
    [one] { $count } загрузка
    [few] { $count } загрузки
   *[other] { $count } загрузок
}
home-info-asking = Спрашиваем…
home-info-http = HTTP { $name }
home-info-copy = Скопировать { $name }
home-info-active = Активные устройства
home-info-active-none = Сейчас нет трафика к другим устройствам
home-info-mode = Режим
home-info-mode-proxy = Прокси
home-info-mode-hev = TUN через hev
home-info-mode-native = Нативный TUN
home-mode-unknown = Состояние TUN сейчас неизвестно, поэтому ни один режим не отмечен.
home-mode-no-owner = У TUN ещё нет владельца: первого назначает администратор.
home-mode-other-user = TUN принадлежит другому пользователю этого компьютера.
home-mode-changing = TUN включается или выключается, или нет уверенности, что его блокировка снята. Смотрите страницу TUN.
home-mode-held = TUN через hev включён для { $name }. TUN может быть только у одного аккаунта.
home-mode-one = Включён может быть только один режим TUN: сначала выключите текущий.
home-mode-native-own = У нативного TUN свой узел, он один для всех аккаунтов.

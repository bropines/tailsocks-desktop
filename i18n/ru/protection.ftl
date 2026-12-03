# Messages start with "protection-".

# The proxies' password
protection-password = Пароль прокси
protection-password-set = Задан для SOCKS5 и HTTP
protection-password-none = Не задан: прокси доступны всем на этом компьютере
protection-password-none-old = Не задан: прокси могут быть доступны и из tailnet
protection-password-off = Без пароля обоими прокси этого аккаунта могут пользоваться другие пользователи этого компьютера. Устройствам tailnet доступны только те, которые вы откроете для них в разделе «Локальные прокси».
protection-password-off-old = Без пароля обоими прокси этого аккаунта могут пользоваться другие пользователи этого компьютера. А также устройства tailnet, которым разрешено подключаться к этому компьютеру, если входящие подключения не заблокированы.
protection-password-on = Имя пользователя и пароль нужны для обоих прокси: SOCKS5 и HTTP.
protection-password-limits = Некоторые программы не умеют передавать пароль прокси. Например, браузеры на Chromium не передают его в SOCKS5, а системный прокси Windows не передаёт совсем.
protection-password-udp = UDP через SOCKS5 пароль защищает хуже: SOCKS5 проверяет только IP-адрес и порт программы. Если программа не сообщила порт, до её первого запроса её место может занять другая программа на этом компьютере. В редких случаях это может сделать и устройство из tailnet другого аккаунта.
protection-password-udp-title = UDP через SOCKS5
protection-password-udp-short = Не защищён от tailnet
protection-password-udp-off = SOCKS5 открыт для tailnet, а защита его UDP выключена. Другое устройство tailnet этого аккаунта может отправлять данные через прокси без пароля или получать ответы программы. Защита находится в разделе «Локальные прокси».
protection-password-visible = Программы вашего же пользователя всё равно могут прочитать пароль: в окружении запущенного tailscaled и в файле в папке аккаунта.
protection-restarts = При каждом изменении запущенный аккаунт один раз перезапускается, и его подключения прерываются.
protection-password-generate = Создать
protection-password-regenerate = Создать новый
protection-password-own = Свой пароль
protection-password-enter = Ввести…
protection-password-see = Текущий пароль
protection-password-show = Показать
protection-password-hide = Скрыть
protection-password-without = Прокси без пароля
protection-password-remove = Убрать пароль
protection-user = Имя пользователя
protection-secret = Пароль
protection-unclear = Не удалось прочитать пароль из ответа.

# On the accounts page
protection-urls = Для прокси нужны имя пользователя и пароль. Эти кнопки копируют адрес целиком, вместе с паролем:
protection-url-socks = Копировать URL SOCKS5 с паролем
protection-url-http = Копировать URL HTTP с паролем
protection-url-copied = Скопировано вместе с паролем

# On the devices page
protection-ssh = Команду SSH скопировать нельзя: для этих прокси нужен пароль. nc не умеет его передавать, а программы tailsocks рядом нет.

# The kill switch
protection-kill-switch = Kill switch
protection-kill-hint = Если exit node выбран, но маршрута через него нет, подключения и запросы имён через прокси этого аккаунта отклоняются. Иначе они пошли бы напрямую.
protection-kill-limits = Он не защищает программы, которые не используют эти прокси. Когда tailscaled этого аккаунта остановлен, защиты тоже нет: прокси закрыты, и программы могут подключаться напрямую, если так настроены.
protection-around = Разрешить мимо exit node
protection-around-on = Может идти мимо exit node
protection-needs = Сначала включите kill switch
protection-kill-dns = Публичные имена, если exit node их не нашёл
protection-kill-dns-hint = Публичные имена запрашиваются напрямую, но только когда не сработал ни один способ через exit node. Тогда их и адрес компьютера могут увидеть локальная сеть, её DNS-серверы и публичные DNS-серверы. Подключения останутся заблокированы.
protection-kill-cgnat = Другие сети в 100.64.0.0/10
protection-kill-cgnat-hint = Для сетей с теми же адресами, что у Tailscale, например сети провайдера. Если адреса из этого диапазона нет ни у одного устройства в tailnet, подключение к нему пойдёт напрямую, мимо exit node.
protection-kill-search = Имена с поисковыми доменами компьютера
protection-kill-search-hint = Ненайденное имя ищется ещё раз с поисковым доменом на конце, например после nas.office — nas.office.company.example. Длинное имя, в том числе из другой сети, может уйти напрямую, мимо exit node. Без этой настройки пишите такие имена полностью. Имена без точки работают как раньше.

# Its state in a few words, and as a whole
protection-short-off = Kill switch выключен
protection-short-ready = Включён, exit node выбран
protection-short-no-exit = Нет exit node, поэтому защиты нет
protection-short-blocking = Блокирует: нет маршрута
protection-short-direct-dns = Имена запрашивались мимо exit node
protection-short-not-running = Защиты нет: tailscaled не запущен
protection-short-unknown = Неизвестно, работает ли защита
protection-kill-not-running =tailscaled этого аккаунта не запущен, поэтому сейчас kill switch ничего не защищает.
protection-kill-unknown = Неизвестно, работает ли сейчас kill switch.
protection-kill-no-exit = Kill switch включён, но exit node не выбран, поэтому подключения могут идти напрямую.
protection-kill-ready = Kill switch включён для выбранного exit node. tailscaled не сообщает, что сейчас что-то блокирует.
protection-kill-blocking = Kill switch блокирует подключения: маршрута через выбранный exit node нет. Выберите другой exit node или отключите его.
protection-kill-direct-dns = DNS через exit node не работает. За последнюю минуту имена запрашивались напрямую, как разрешено в настройках.

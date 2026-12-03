# Messages start with "devices-".

# The account of both screens
devices-unknown = Список аккаунтов пока неизвестен.
devices-outdated = Это последнее известное состояние. Оно могло устареть.
devices-open-accounts = Открыть аккаунты
devices-account-stopped = Аккаунт «{ $name }» остановлен. Запустите его, чтобы увидеть устройства.
devices-account-waiting = Аккаунт «{ $name }» не работает. Он запустится снова.
devices-account-failed = Не удалось запустить аккаунт «{ $name }».
devices-account-connecting = Аккаунт «{ $name }» подключается…
devices-account-loading = Загружаются устройства аккаунта «{ $name }»…
devices-account-login = В аккаунт «{ $name }» не выполнен вход.
devices-account-approval = Администратор tailnet должен одобрить это устройство для аккаунта «{ $name }».
devices-account-off = Аккаунт «{ $name }» отключён. Подключите его, чтобы увидеть устройства.
devices-account-other = Аккаунт «{ $name }» не подключён. Его состояние: { $state }.

# Both lists
devices-search = Поиск по имени, адресу или системе
devices-online = В сети
devices-offline = Не в сети
devices-state-unknown = Неизвестно
devices-was-online = был в сети
devices-was-offline = был не в сети
devices-not-found = Ничего не найдено
devices-clear = Очистить поиск
devices-elsewhere = В других фильтрах: { $count }
devices-show-elsewhere = Показать
devices-filter = Фильтр
devices-more = Ещё
devices-search-short = Поиск
devices-choose = Выберите устройство
devices-kind-all = Все
devices-kind-online = В сети
devices-kind-mine = Мои
devices-kind-shared = Общие
devices-kind-tagged = С тегами
devices-kind-mullvad = Mullvad
devices-kind-own = Свои

# Devices
devices-this = Это устройство
devices-expired = Ключ истёк
devices-sort-state = Сначала в сети
devices-sort-name = По имени
devices-empty = Других устройств не видно
devices-copy = Копировать
devices-copy-name = Имя
devices-copy-full-name = Полное имя
devices-copy-ipv4 = Адрес IPv4
devices-copy-ipv6 = Адрес IPv6
devices-copy-ssh = Команда SSH
devices-ssh-nc = Подключается через прокси этого аккаунта. Нужна программа nc (в Linux — версия OpenBSD).
devices-ssh-windows = Работает, только если ssh настроен на прокси этого аккаунта: SOCKS5 { $proxy }.

# The page of one device. A reason is the end of the sentences that use it.
devices-of-account = Аккаунт «{ $name }»
devices-send = Отправить файл…
devices-send-not = Отправить файлы нельзя: { $reason }
devices-use-as-exit = Использовать как exit node
devices-use-as-exit-not = Использовать как exit node нельзя: { $reason }
devices-exit-this = Выбран как exit node
devices-open-exit-nodes = Открыть exit nodes
devices-reason-not-current = нет связи с фоновой программой TailSocks
devices-reason-offline = устройство не в сети
devices-reason-busy = exit node этого аккаунта уже меняется
devices-reason-no-id = у устройства нет ID

# Exit nodes. What begins with "devices-kill-" is the short line for the
# message of the settings with the same end.
devices-kill = Kill switch
devices-kill-dns = DNS
devices-kill-off = Выключен: трафик может пойти в обход exit node
devices-kill-not-running = Не работает: сейчас ничего не защищает
devices-kill-unknown = Неизвестно, работает ли он сейчас
devices-kill-no-exit = Включён, но без exit node: трафик может идти напрямую
devices-kill-ready = Включён, о блокировке не сообщает
devices-kill-blocking = Блокирует подключения: нет маршрута через exit node
devices-kill-direct-dns = Имена недавно запрашивались напрямую
devices-exit-now = Exit node
devices-exit-no-kill = Kill switch не включён. Если exit node не работает, подключения через прокси этого аккаунта могут идти напрямую.
devices-exit-last = Последний известный выбор: { $name }
devices-exit-was = последний известный выбор
devices-exit-proxy = В режиме прокси exit node действует только для программ, которые используют прокси этого аккаунта.
devices-exit-none = Без exit node
devices-exit-selected = Выбран: { $name }
devices-exit-selected-none = Exit node не выбран
devices-exit-switching = Переключение на { $name }…
devices-exit-turning-off = Exit node отключается…
devices-exit-failed = Не удалось переключиться на { $name }: { $reason }
devices-exit-none-failed = Не удалось отключить exit node: { $reason }
devices-exit-not-reported = TailSocks принял изменение, но всё ещё действует другой выбор.
devices-exit-close = Закрыть
devices-exit-unavailable = Выбранный exit node недоступен
devices-exit-offline = { $name } не в сети.
devices-exit-not-offered = { $name } не предлагает exit node.
devices-exit-missing = Этот аккаунт не видит устройство с ID { $name }.
devices-exit-choose = Выберите другой ниже или отключите exit node.
devices-exit-empty = Устройств с exit node нет
devices-exit-empty-why = Его включают на устройстве, а разрешает администратор.

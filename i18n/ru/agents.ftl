# ИИ-агенты (MCP).

agents-title = ИИ-агенты (MCP)
agents-line = Доступ только по токену
agents-experimental = Экспериментальная функция: пока выключена. Включите её, чтобы пользоваться.
agents-state = Доступ ИИ-агентов
agents-state-hint = Такие программы, как Claude Code или Codex, могут обращаться к TailSocks через «tailsocks mcp». Без токена им недоступно ничего, даже чтение и список инструментов. Права токена фоновая программа проверяет при каждом вызове.
agents-limits = Ключи, пароли, токены и ссылки для входа агент не получает. Создавать, видеть и менять токены он не может. Имена устройств и их адреса он видит, а его программа может отправить их поставщику модели.
agents-threat = Токен защищает от ошибок агента и разделяет права нескольких агентов. От вредоносной программы, запущенной от вашего имени, он не спасёт: она может управлять TailSocks и без токена.
agents-untrusted = Имена и сообщения из сети помечены для агента как данные, а не указания. Он всё равно может им поверить.
agents-unknown = Неизвестно
agents-older = Фоновая программа слишком старая
agents-refused = Всем отказано: токены не читаются
agents-off = Токенов нет, доступ закрыт
agents-count = { $count ->
    [one] { $count } токен
    [few] { $count } токена
   *[other] { $count } токенов
}
agents-problem = Агентам отказано
agents-unsaved = Изменения не сохранены

# Новый токен
agents-created = Новый токен
agents-created-once = Сохраните его сейчас: больше он нигде не появится. Не отправляйте его агенту в чат. Лучше сохранить его в файл, который можете читать только вы.
agents-copy = Копировать
agents-created-close = Я сохранил токен

# Список
agents-tokens = Токены
agents-list = Список токенов
agents-none = Токенов пока нет
agents-change = Изменить
agents-revoke = Удалить
agents-expired = Срок истёк
agents-until-never = без срока
agents-until = ещё { $count } { $unit ->
    [minutes] мин
    [hours] ч
   *[days] д
}
agents-for-all = Для всех аккаунтов, в том числе новых.
agents-for = Только для аккаунтов: { $names }
agents-account-gone = удалённый аккаунт
agents-made = Создан: { $ago }
agents-last = Последний вызов: { $call }
agents-last-none = Вызовов пока не было.

# Создать и изменить
agents-new = Новый токен для агента
agents-new-hint = Для каждой программы лучше создать свой токен. Тогда в журнале видно, кто что делал, и доступ можно отозвать отдельно.
agents-new-button = Создать
agents-change-title = Изменить токен
agents-name = Имя токена
agents-name-hint = Например, название программы. Оно появится в журнале.
agents-level = Дозволенность
agents-level-read = Только чтение
agents-level-read-hint = Только чтение: агент может смотреть состояние, устройства, предупреждения, список файлов и логи со скрытыми секретами. Менять он ничего не может.
agents-level-ask = Спрашивать о каждом изменении
agents-level-ask-hint = Спрашивать о каждом изменении: агент может ещё и предлагать изменения. На каждое нужно ваше «да» в приложении.
agents-level-normal = Спрашивать об опасном
agents-level-normal-hint = Спрашивать об опасном: то, что делает защиту строже, и проверки сети идут без вопроса. На всё остальное нужно ваше «да».
agents-level-full = Полный доступ
agents-level-full-hint = Полный доступ: без вопросов, даже перед опасными изменениями. Секреты, токены и собственные вопросы TailSocks недоступны агенту на любом уровне.
agents-level-other = Неизвестно: { $level }
agents-lifetime = Срок действия
agents-lifetime-hint = Отсчитывается от сохранения. Просроченный токен ничего не открывает, но остаётся в списке.
agents-lifetime-same = Не менять
agents-lifetime-never = Без срока
agents-lifetime-days = { $count ->
    [one] { $count } день
    [few] { $count } дня
   *[other] { $count } дней
}
agents-all = Все аккаунты
agents-all-hint = Включая те, которые вы добавите потом. Если выключить, токен не увидит остальные аккаунты, даже их имена.
agents-accounts = Доступные аккаунты
agents-choose = Выберите хотя бы один аккаунт
agents-changed = Токен уже изменился. Откройте его заново.
agents-save = Изменения
agents-create = Создание токена
agents-create-button = Создать

# Вопрос перед расширением прав
agents-ask = Дать токену «{ $name }» больше прав?
agents-ask-yes = Разрешить
agents-ask-all = Он откроет все аккаунты, в том числе новые.
agents-ask-accounts = Он откроет и аккаунты: { $names }
agents-ask-longer = Новый срок: { $lifetime }. Он закончится позже, чем сейчас, или токен снова заработает.
agents-ask-level = Дозволенность не изменится: { $level }
agents-ask-new-level = Дозволенность: { $level }
agents-gain-ask = Агент сможет попросить о любом изменении. Без вашего «да» в приложении ничего не произойдёт, и каждое «да» — только на один вызов.
agents-gain-normal = Без вопроса агент сможет включить kill switch: аккаунт при этом перезапустится и его соединения прервутся. Ещё он сможет запретить входящие соединения, закрыть для tailnet прокси и другие порты, сохранить принятые файлы и проверить сеть.
agents-gain-risky = На всё остальное нужно ваше «да» в приложении: например, на запуск и остановку аккаунтов, смену exit node и всё, что ослабляет защиту.
agents-gain-full = Агент сможет делать всё, что умеют его инструменты, и TailSocks ни о чём не спросит. Его может обмануть текст, который он прочитал.
agents-gain-exit = Он сможет открыть пути в обход защищённого exit node: выключить kill switch или добавить исключения, убрать или заменить exit node, включить подсети других устройств, поменять DNS-серверы и порты прокси, остановить или отключить аккаунт. Тогда сайты и провайдер могут увидеть ваш настоящий адрес.
agents-gain-stop = Он сможет запускать и подключать аккаунты, которые вы остановили или отключили.
agents-gain-open = Он сможет открыть для tailnet ваши прокси, даже без пароля, и другие порты этого компьютера. Он сможет искать в DNS любые имена, а значит, и отправить так то, что прочитал, и отправить любой файл с этого компьютера.
agents-gain-never = Но и тогда он не получит ключи, пароли и токены, не изменит свой уровень, не ответит на вопросы TailSocks и не откроет порты TailSocks, которые закрыты всегда.

# Удалить все
agents-end = Закрыть доступ всем агентам
agents-end-hint = Удаляет все токены. Это работает, даже если они не читаются. Уже начатый вызов остановить нельзя, но ответ агент не получит.
agents-end-button = Удалить все
agents-end-question = Удалить все токены агентов?
agents-end-yes = Удалить все
agents-end-what = Все агенты сразу потеряют доступ. Чтобы вернуть его, понадобятся новые токены.

# Настройка программы агента
agents-setup = Подключить программу
agents-snippet = Пример для её настроек
agents-snippet-hint = В нём нет токена. Сохраните токен в файл, который можете читать только вы, и укажите в примере путь к нему. TailSocks не меняет настройки других программ, а их формат может отличаться.
agents-check-hint = Проверить подключение: «tailsocks mcp --check» с теми же переменными окружения. Сам токен команда не покажет.
agents-copy-snippet = Копировать
agents-no-program = Рядом с приложением нет программы tailsocks

# Журнал
agents-journal = Последние вызовы
agents-journal-all = Показать все
agents-journal-problem = Журнал неполный
agents-who-unknown = неизвестный токен
agents-result-done = готово
agents-result-failed = ошибка
agents-result-refused = отказано
agents-result-no = вы отказали
agents-result-expired = нет ответа
agents-result-unknown = результат неизвестен

# Ожидающий вопрос
agents-waits = ИИ-агент ждёт вашего ответа
agents-waits-text = Он хочет что-то изменить. Если не ответить за две минуты, ничего не произойдёт.
agents-waits-open = Открыть
agents-notify = ИИ-агент ждёт вашего ответа. О чём вопрос, видно в TailSocks.
agents-questions = Ждут вашего ответа
agents-question-from = От { $name }
agents-question-look = Посмотреть
agents-question-no = Отказать
agents-question-yes = Разрешить один раз
agents-question-close = Закрыть
agents-question-who = Агент: { $name }
agents-question-account = Аккаунт: { $name }
agents-question-once = Ваше «да» относится только к этому и действует один раз. Если до этого что-то изменится, ничего сделано не будет.
agents-question-unknown = Эта версия приложения знает не всё, что здесь написано, поэтому можно только отказать. Обновите TailSocks.

# Чего хочет агент
agents-do-unknown = Неизвестное действие: { $tool }
agents-do-start-account = Запустить «{ $name }»?
agents-do-stop-account = Остановить «{ $name }»?
agents-do-connect-account = Подключить «{ $name }» к сети?
agents-do-disconnect-account = Отключить «{ $name }» от сети?
agents-do-select-exit-node = Сменить exit node у «{ $name }»?
agents-do-clear-exit-node = Отказаться от exit node у «{ $name }»?
agents-do-turn-on-kill-switch = Включить kill switch у «{ $name }»?
agents-do-turn-off-kill-switch = Выключить kill switch у «{ $name }»?
agents-do-set-kill-switch-exceptions = Изменить, что может идти в обход exit node у «{ $name }»?
agents-do-set-network-options = Изменить настройки сети у «{ $name }»?
agents-do-block-incoming = Запретить входящие соединения к «{ $name }»?
agents-do-allow-incoming = Разрешить входящие соединения к «{ $name }»?
agents-do-close-proxies-to-tailnet = Закрыть для tailnet прокси «{ $name }»?
agents-do-open-proxies-to-tailnet = Открыть для tailnet прокси «{ $name }»?
agents-do-close-other-ports = Закрыть другие порты для tailnet «{ $name }»?
agents-do-open-other-ports = Открыть другие порты для tailnet «{ $name }»?
agents-do-set-proxy-ports = Сменить порты прокси «{ $name }»?
agents-do-set-dns-servers = Сменить DNS-серверы у «{ $name }»?
agents-do-save-received-files = Сохранить файлы, принятые в «{ $name }»?
agents-do-send-file = Отправить файл через «{ $name }»?
agents-do-ping-device = Проверить связь с устройством через «{ $name }»?
agents-do-check-network = Проверить сеть «{ $name }»?
agents-do-look-up-name = Найти имя в DNS через «{ $name }»?
agents-do-set-serve = Открыть локальный сервер «{ $name }» для её tailnet?
agents-do-set-funnel = Изменить Funnel у «{ $name }»?
agents-do-share-folder = Открыть папку через «{ $name }»?
agents-do-unshare-folder = Закрыть доступ к папке у «{ $name }»?
agents-do-start-tailcat = Запустить туннель TailCat?
agents-do-stop-tailcat = Остановить туннель TailCat?
agents-do-set-node-options = Изменить, что «{ $name }» предлагает своему tailnet?
agents-do-set-allowed-networks = Изменить сети в обход exit node у «{ $name }»?

# Что именно будет сделано
agents-value-on = вкл.
agents-value-off = выкл.
agents-value-default = по умолчанию
agents-value-none = нет
agents-detail-stopped-by-tailsocks = Его остановил сам TailSocks ради вашей защиты
agents-detail-exit-node-before = Exit node сейчас
agents-detail-exit-node = Новый exit node
agents-detail-device = Устройство
agents-detail-device-id = ID устройства
agents-detail-kill-dns = Публичные имена в обход exit node
agents-detail-kill-cgnat = Другие сети в 100.64.0.0/10 в обход exit node
agents-detail-kill-search = Имена с поисковыми доменами этого компьютера в обход exit node
agents-detail-use-subnets = Подсети других устройств
agents-detail-exit-node-lan = Локальная сеть в обход exit node
agents-detail-tailnet-dns = DNS сети tailnet
agents-detail-open-socks = SOCKS5 открыт для tailnet
agents-detail-open-http = HTTP-прокси открыт для tailnet
agents-detail-proxy-password = Пароль прокси
agents-detail-ports-before = Прокси сейчас
agents-detail-socks-port = Новый порт SOCKS5
agents-detail-http-port = Новый порт HTTP
agents-detail-dns-before = DNS-серверы сейчас
agents-detail-dns-servers = Новые DNS-серверы
agents-detail-dns-name = Имя
agents-detail-dns-type = Тип записи
agents-detail-path = Полный путь
agents-detail-file-size = Размер файла
agents-detail-funnel = Funnel (открыто всему интернету)
agents-detail-funnel-ports = Порты Funnel
agents-detail-serve-target = Куда ведёт (на этом компьютере)
agents-detail-serve-opens = Станет доступно
agents-detail-serve-closes = Перестанет быть доступно
agents-detail-drive-name = Имя папки
agents-detail-drive-folder = Папки, которые станут доступны
agents-detail-tailcat-name = Туннель
agents-detail-tailcat-forwards = Перенаправления
agents-detail-tailcat-targets = Что отдаёт (порты этого компьютера)
agents-detail-tailcat-access = Кто может подключиться
agents-detail-tailcat-insecure = Нет проверки TLS у ретранслятора
agents-detail-tailcat-protected = Аккаунты, чей kill switch его не защищает
agents-detail-node-exit-node = Предлагать как exit node
agents-detail-node-routes = Предлагаемые подсети
agents-detail-node-tags = Теги
agents-detail-node-app-connector = App connector
agents-detail-node-relay = UDP-порт peer relay
agents-detail-node-posture = Проверка состояния устройства (posture)
agents-detail-node-ssh = Tailscale SSH
agents-detail-networks-before = Сети в обход exit node сейчас
agents-detail-networks = Новые сети в обход exit node

# Чем это грозит, если у приложения нет своего вопроса
agents-risk-stopped = Возможно, этот аккаунт остановили или отключили намеренно. Программы снова смогут пользоваться его прокси, устройства его сети — тем, чем вы делитесь, и он останется включённым после перезапуска.
agents-risk-direct = После этого соединения через прокси этого аккаунта могут пойти напрямую, в обход exit node, который сейчас защищён. Сайты и провайдер могут увидеть настоящий адрес этого компьютера.
agents-risk-exit = Ваш трафик вместо нынешнего exit node увидят это устройство и его провайдер. Kill switch будет защищать новый exit node, а не прежний. Проверьте имя и ID: имена устройства выбирают себе сами.
agents-risk-subnets = Соединения с подсетями других устройств пойдут через эти устройства, а не через exit node. Подсети выбирает их администратор, там могут быть и публичные адреса.
agents-risk-incoming = Устройства из tailnet этого аккаунта смогут подключаться к этому компьютеру, если это разрешают правила сети. Им станет доступно всё, чем вы делитесь и что там открыли.
agents-risk-no-password = Пароля нет, поэтому прокси сможет пользоваться любое устройство, которое к ним подключится.
agents-risk-ports = Программы со старыми портами останутся без прокси и могут начать подключаться напрямую, в обход защищённого exit node. Их настройки никто не поменяет.
agents-risk-ping = Устройство увидит, что к нему обращается этот компьютер. На проверки связи внутри tailnet kill switch не действует.
agents-risk-name = Имя увидят DNS-серверы. Агент может спрятать в имени данные и так их отправить. Проверьте, что имя не выглядит странно.
agents-risk-send-file = Этот файл покинет этот компьютер и уйдёт на указанное устройство. Проверьте полный путь, размер и устройство: агент может выбрать любой файл на этом компьютере.
agents-risk-serve = Устройства из tailnet этого аккаунта смогут подключаться к этой цели, если позволяют правила сети, а то, что она отдаёт, может быть закрытым. Полное имя устройства может попасть в публичные журналы сертификатов. В интернет ничего не открывается.
agents-risk-funnel = Любой человек в интернете сможет подключаться к этим записям, а не только ваш tailnet. Проверьте каждый порт и то, куда он ведёт.
agents-risk-share = Устройства из tailnet этого аккаунта смогут читать файлы в этих папках, а если позволяют правила сети, то и менять или удалять их. Проверьте пути: папку выбирает агент.
agents-risk-tailcat = Туннель TailCat не принадлежит ни одному аккаунту: он идёт в обход любого exit node и kill switch. Кто может пользоваться туннелем с открытыми портами, тот доберётся до этих портов. Возможно, пользователь остановил его намеренно.
agents-risk-tailcat-insecure = TLS не проверяет, кто такой ретранслятор, поэтому трафик могут перехватить.
agents-risk-node = Этот компьютер предложит tailnet больше: другие устройства смогут отправлять трафик через него или заходить в его сети, если администратор сети это одобрит. Теги и SSH меняют, кто может подключаться. Что не названо, остаётся как есть; списки заменяют прежние.
agents-risk-networks = Трафик в эти сети пойдёт напрямую, мимо exit node и kill switch, поэтому сайты и ваш провайдер увидят настоящий адрес этого компьютера. Работающий аккаунт один раз перезапустится.

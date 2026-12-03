# Messages start with "diag-".
diag-title = Диагностика
diag-tab-state = Состояние
diag-tab-logs = Журнал
diag-tab-report = Отчёт
diag-close = Закрыть
diag-no-service = Нет связи с фоновой программой
diag-needs-service = Для этого нужна фоновая программа TailSocks, а связи с ней нет.
diag-old-service = Возможно, работающая фоновая программа TailSocks старее этого окна и ещё не умеет этого. Тогда замените её: кнопка вверху окна или в настройках, в разделе «О программе».

diag-warnings = Предупреждения
diag-warnings-none = Tailscale не сообщает о проблемах
diag-warnings-unknown = Ни один аккаунт не запущен
diag-health-last-known = Последние известные предупреждения
diag-since-now = Меньше минуты
diag-since-minutes = Уже { $count ->
        [one] { $count } минуту
        [few] { $count } минуты
       *[other] { $count } минут
    }
diag-since-hours = Уже { $count ->
        [one] { $count } час
        [few] { $count } часа
       *[other] { $count } часов
    }
diag-since-days = Уже { $count ->
        [one] { $count } день
        [few] { $count } дня
       *[other] { $count } дней
    }

diag-checks = Проверка установки
diag-checks-hint = Проверки только смотрят: ничего не меняют и никуда не отправляют.
diag-checks-again = Проверить снова
diag-checks-fine = Проблем нет
diag-checks-fine-count = В порядке: { $count }
diag-checks-problems = Проблем: { $count }
diag-checks-unknown = Неизвестно: { $count }

diag-report = Отчёт
diag-report-line = Вы увидите его до копирования
diag-report-hint = Версии, состояния, настройки (только «да», «нет» и числа), проверки и последние строки логов без личных данных. Вы увидите весь отчёт, прежде чем скопировать его. TailSocks никуда его не отправляет.
diag-report-make = Составить отчёт
diag-report-read = TailSocks распознаёт не все личные данные. Прочитайте отчёт, прежде чем делиться им.
diag-report-copy = Копировать

diag-log-service = Фоновая программа
diag-log-search = Поиск
diag-log-pause = Пауза
diag-log-continue = Продолжить
diag-log-about = Копирование и сохранение
diag-log-hide = Скрывать личные данные
diag-log-hide-hint = Личные данные скрываются на экране, в поиске, копиях и файлах. Это ключи узлов, ссылки для входа, почту, названия tailnet, имя этого компьютера и пользователя и публичные IP-адреса. Локальные адреса, например 100.64.0.0/10, остаются. Другие личные данные тоже могут остаться. Ключи для входа и пароли скрыты всегда.
diag-log-not-hidden = Личные данные видны здесь и попадут в копии и файлы.
diag-log-copy = Копировать выделенное
diag-log-copy-all = Копировать показанное
diag-log-copy-hint = Нажмите на строку, чтобы выделить её. Нажмите с Shift, чтобы выделить все показанные строки до неё. Если ничего не выделено, копируются все показанные строки. Сохраняется весь журнал.
diag-log-save = Сохранить…
diag-log-older = Загрузить более старые
diag-log-many = Если строк очень много, на странице остаются только последние. В файле остаются все.
diag-log-gap = Часть строк пропущена: их удалили раньше, чем удалось прочитать.
diag-log-old = Могут быть строки новее: нет связи с фоновой программой.
diag-log-loading = Загружаем журнал…
diag-log-no-layer = Нет связи с фоновой программой
diag-log-no-layer-line = Журнал читает она. Строки появятся, когда она ответит.
diag-log-failed = Не удалось прочитать журнал
diag-log-again = TailSocks повторяет попытку каждые несколько секунд.
diag-log-empty = Этот журнал пуст
diag-log-empty-line = Новые строки появятся здесь сами.
diag-log-filtered = Фильтр скрыл все строки
diag-log-loaded = Загружено строк: { $count }
diag-log-reset = Сбросить
diag-level-all = Все строки
diag-level-warnings = От предупреждений
diag-level-errors = Ошибки
diag-level-hint = Уровень определяется по словам в строке. Строки с неизвестным уровнем видны всегда.
diag-save-path = Сохранить весь журнал в этот файл (полный путь):
diag-save-replace = Заменить существующий файл
diag-save = Сохранить
diag-saved = Сохранено: { $path }

# The warnings of tailscaled, as on Android.
diag-health-no-derp-connection = Нет связи с реле
diag-health-no-derp-home = Нет связи с реле
diag-health-derp-timed-out = Реле не отвечает
diag-health-derp-region-error = Регион реле недоступен
diag-health-not-in-map-poll = Координатор недоступен
diag-health-mapresponse-timeout = Координатор не отвечает
diag-health-tls-connection-failed = Не удалось установить защищённое соединение
diag-health-network-status = Нет сети
diag-health-no-udp4-bind = UDP недоступен
diag-health-magicsock-receive-func-error = Сетевая ошибка
diag-health-login-state = Нужен вход
diag-health-tailsocks-login-unconfirmed = Сервер входа не подтвердил вход
diag-health-dns-forward-failing = DNS Tailscale не отвечает
diag-health-local-log-config-error = Сеть требует журналы
diag-health-local-log-config-error-text = Эта сеть требует, чтобы устройства отправляли журналы. TailSocks этого никогда не делает, поэтому tailscaled отключается. Администратор сети может выключить журналы сетевых подключений (network flow logs).
diag-health-tailsocks-exit-guard = Kill switch блокирует трафик
diag-health-tailsocks-exit-guard-text = Нет маршрута через выбранный exit node, поэтому TailSocks не пускает трафик в обход. Если это появилось при подключении, немного подождите. Если не проходит, выберите другой exit node или отключите его. Без exit node сайты увидят адрес этого устройства.
diag-health-tailsocks-exit-guard-dns = DNS-запросы идут напрямую
diag-health-tailsocks-exit-guard-dns-text = DNS через exit node не сработал, поэтому TailSocks отправил запрос с этого устройства, как вы разрешили. DNS-сервер может увидеть имена сайтов и адрес этого устройства. Подключения к сайтам в обход exit node всё равно не пойдут.

# The checks. A Go test compares these with go/internal/doctor/findings.go.
diag-check-check-not-finished = Эта проверка не успела закончиться.
diag-check-check-not-finished-advice = Попробуйте снова. Возможно, не отвечает диск или сетевая папка.
diag-check-check-failed = Сбой проверки: { $reason }
diag-check-layer-ok = Номер версии у фоновой программы TailSocks такой же, как у этой программы ({ $version }).
diag-check-layer-old = Работающая фоновая программа TailSocks ({ $version }) старее этой программы ({ $client }).
diag-check-layer-old-advice = Нажмите «Заменить» вверху окна TailSocks. Работающий аккаунт один раз перезапустится, если изменился tailscaled или параметры его запуска, и его подключения ненадолго прервутся.
diag-check-layer-new = Эта программа ({ $client }) старее работающей фоновой программы TailSocks ({ $version }).
diag-check-layer-new-advice = Запустите новую версию этой программы.
diag-check-layer-unknown = Сравнить версии нельзя. Фоновая программа: { $version }, эта программа: { $client }
diag-check-tailscaled-ok = tailscaled из TailSocks на месте ({ $version }).
diag-check-tailscaled-missing = Нет tailscaled: { $path }
diag-check-tailscaled-missing-advice = Переустановите TailSocks.
diag-check-tailscaled-other = Рядом с TailSocks лежит чужой tailscaled ({ $version }). Он не поддерживает kill switch.
diag-check-tailscaled-other-advice = Переустановите TailSocks.
diag-check-tailscaled-version = Версия tailscaled — { $version }, а нужна { $wanted }.
diag-check-tailscaled-version-advice = Переустановите TailSocks.
diag-check-tailscaled-unknown = Версия tailscaled неизвестна: { $reason }
diag-check-daemon-ok = У работающего tailscaled правильная версия ({ $version }).
diag-check-daemon-other = Работающий tailscaled не из TailSocks ({ $version }). Он не поддерживает kill switch.
diag-check-daemon-other-advice = Остановите этот аккаунт и запустите снова. Подключения через его прокси прервутся.
diag-check-daemon-version = Всё ещё работает tailscaled версии { $version }, а не { $wanted }.
diag-check-daemon-version-advice = Остановите этот аккаунт и запустите снова. Подключения через его прокси прервутся.
diag-check-daemon-unknown = Версия работающего tailscaled неизвестна: { $reason }
diag-check-rights-ok = Папку с данными можете открыть только вы.
diag-check-rights-open = Права здесь есть не только у вас: { $path }. Возможно, другие пользователи этого компьютера могут что-то там увидеть или изменить.
diag-check-rights-open-advice = Оставьте доступ к папке с данными только себе.
diag-check-rights-owner = Это принадлежит другому пользователю: { $path }
diag-check-rights-owner-advice = Сделайте себя владельцем. Так бывает после запуска от имени администратора.
diag-check-rights-unknown = Неизвестно, кто может открыть папку с данными: { $reason }
diag-check-write-ok = Права на папку с данными разрешают запись.
diag-check-write-no = TailSocks не может записывать в { $path }
diag-check-write-no-advice = Разрешите себе запись и проверьте, что диск доступен не только для чтения.
diag-check-write-unknown = Неизвестно, может ли TailSocks записывать в папку с данными: { $reason }
diag-check-space-ok = Свободного места для папки с данными: { $free } МБ.
diag-check-space-low = Для папки с данными осталось только { $free } МБ. Без свободного места настройки и ключи не сохранятся.
diag-check-space-low-advice = Освободите место.
diag-check-space-unknown = Неизвестно, сколько свободного места: { $reason }
diag-check-place-ok = Папка с данными на локальном диске, а не в известных папках OneDrive или iCloud Drive.
diag-check-place-network = Папка с данными находится в сетевой папке ({ $name }). Настройки и ключи там могут потеряться.
diag-check-place-network-advice = Ничего не перемещайте, пока работает TailSocks. Сначала выключите его вместе с аккаунтами.
diag-check-place-cloud = Папка с данными находится в { $name }. Так копируются и ключи, а два компьютера не должны использовать одни и те же.
diag-check-place-cloud-advice = Ничего не перемещайте, пока работает TailSocks. Сначала выключите его вместе с аккаунтами.
diag-check-place-unknown = Неизвестно, на локальном ли диске папка с данными: { $reason }
diag-check-ports-unknown = Неизвестно, какие порты заняты: { $reason }
diag-check-port-ours = Порт { $port } использует tailscaled этого аккаунта.
diag-check-port-free = Порт { $port } свободен.
diag-check-port-others-unknown = Ваши программы не используют порт { $port }. Система не сообщает, занят ли он программой другого пользователя.
diag-check-port-others-unknown-advice = Если занят, аккаунт сообщит об этом при запуске.
diag-check-port-missing = tailscaled работает, но его порт { $port } никто не слушает.
diag-check-port-missing-advice = Если он запущен не только что, посмотрите его лог.
diag-check-port-busy = Порт { $port } занят другой программой: { $process }
diag-check-port-busy-advice = Закройте её. До этого аккаунт может не запуститься.
diag-check-port-busy-unknown = Порт { $port } занят другой программой. Её название неизвестно.
diag-check-port-busy-unknown-advice = Возможно, это программа другого пользователя. Пока она работает, аккаунт может не запуститься.
diag-check-port-user-unknown = Порт { $port } занят. Неизвестно, использует ли его tailscaled этого аккаунта.
diag-check-port-account-unknown = Неизвестно, кто должен использовать порт { $port }, потому что о tailscaled этого аккаунта ничего не известно: { $reason }
diag-check-tailscale-none = Других клиентов Tailscale не видно.
diag-check-tailscale-installed = Другой клиент Tailscale установлен, но не работает: { $what }
diag-check-tailscale-running = Работает другой клиент Tailscale: { $what }. Ими можно пользоваться одновременно.
diag-check-tailscale-running-advice = В одной сети могут появиться два устройства с похожими именами: оба — этот компьютер. Если другой клиент использует exit node или маршруты в другие сети, подключения TailSocks тоже пойдут через них.
diag-check-tailscale-unclear = Неизвестно, относится ли этот tailscaled к TailSocks: { $what }. { $reason }
diag-check-tailscale-unknown = Неизвестно, работает ли другой клиент Tailscale: { $reason }
diag-check-netbird-running = Работает NetBird: { $what }. Он не мешает TailSocks.
diag-check-netbird-running-advice = Оба могут использовать адреса из 100.64.0.0/10. Если включён kill switch, TailSocks не подключится к адресам NetBird, пока вы не разрешите его сеть в настройках аккаунта, в разделе «Сети в обход kill switch».
diag-check-clock-maybe-wrong = tailscaled сообщает, что сертификат сервера сейчас недействителен. Возможно, часы компьютера идут неправильно.
diag-check-clock-maybe-wrong-advice = Проверьте дату, время и часовой пояс.
diag-check-byedpi-ok = ByeDPI из этой сборки на месте.
diag-check-byedpi-missing = Аккаунт использует ByeDPI из этой сборки, но программы нет или её нельзя запустить. Без неё аккаунт не запустится.
diag-check-byedpi-missing-advice = Переустановите TailSocks. Если в этой сборке нет ByeDPI, укажите программу в настройках аккаунта или выключите там ByeDPI.
diag-check-share-ok = Папок, которыми могут пользоваться другие устройства: { $count }. Кто может их читать или изменять, решают правила сети.
diag-check-share-shields = Общие папки есть, но аккаунт блокирует входящие подключения, поэтому никто до них не доберётся.
diag-check-share-problem = Общий доступ к папкам включён, но ни одна папка не доступна: { $reason }
diag-check-share-problem-advice = Что можно сделать, написано на странице общих папок.
diag-check-share-folder = Общих папок, которые пропали или недоступны: { $count }
diag-check-share-folder-advice = Верните эти папки или уберите их из списка общих.
diag-check-share-new = Папок, которые добавила или изменила другая программа: { $count }. Доступ к ним не открыт.
diag-check-share-new-advice = Проверьте их на странице общих папок. Там же можно разрешить доступ или убрать их из списка.
diag-check-lan-open = Прокси открыты в локальную сеть: { $addresses }. Подключиться может любое устройство этой сети, но только с паролем. Пароль передаётся без шифрования.
diag-check-lan-closed = Прокси закрыты для локальной сети на { $address }: { $reason }
diag-check-lan-closed-advice = Если это та самая сеть, снова откройте адрес в настройках прокси. На этом компьютере прокси работают.
diag-check-lan-unknown = Неизвестно, открыты ли прокси в локальную сеть на { $address }.
diag-check-lan-problem = С доступом из локальной сети проблема: { $reason }
diag-check-lan-problem-advice = Пока она не решена, закройте этот доступ в настройках прокси.
diag-check-dpi-both = В аккаунте включён ByeDPI, и ещё одна программа тоже меняет подключения для обхода блокировок: { $what }. Вместе они могут нарушить связь.
diag-check-dpi-both-advice = Если нет связи с управляющим сервером, выключите одну из этих программ.
diag-check-dpi-other = Эта программа меняет подключения для обхода блокировок: { $what }. Ни в одном аккаунте ByeDPI не включён, поэтому они друг другу не мешают.
diag-check-dpi-unknown = В аккаунте включён ByeDPI. Неизвестно, меняет ли подключения ещё какая-нибудь программа, например zapret или GoodbyeDPI: { $reason }

# Messages start with "tailcat-". Ports are text, so that no language writes
# them like an amount.
tailcat-title = TailCat
tailcat-about = TailCat соединяет два компьютера без аккаунта. Клиент открывает здесь порты TailCat-сервера или выходит через него с помощью прокси SOCKS5. Адрес сервера — секрет: если сервер пускает всех, им сможет пользоваться любой, кто знает адрес, пока у сервера не появится новый. Этот трафик идёт мимо всех аккаунтов, exit node и kill switch. Подключение к relay может идти через системный прокси, а прямое соединение — никогда. UDP не поддерживается. Одновременно с TUN TailCat не запускается.
tailcat-row = Включено: { $on } из { $count }
tailcat-row-none = Туннелей нет
tailcat-tunnels = Туннели
tailcat-none = Туннелей пока нет
tailcat-none-line = Запустите TailCat-сервер на другом компьютере и добавьте сюда его адрес.
tailcat-add = Добавить туннель
tailcat-gone = Этого туннеля больше нет.
tailcat-unknown = Фоновая программа слишком старая, TailCat в ней нет.

# The state
tailcat-state = Состояние
tailcat-state-offline = Сейчас неизвестно
tailcat-state-stopped = Остановлен
tailcat-state-starting = Подключается…
tailcat-state-silent = Работает, но не сообщает состояние
tailcat-state-connected = Подключён
tailcat-state-direct = Подключён напрямую, { $ms } мс
tailcat-state-relay = Подключён через relay, { $ms } мс
tailcat-state-no-answer = Нет ответа: сервер выключен или не знает этот ключ
tailcat-state-waiting = Завершился, запускаем снова
tailcat-state-ask = Не работает, ждёт вашего ответа
tailcat-state-failed = Ошибка
tailcat-state-other = Неизвестное состояние: { $state }
tailcat-start = Запустить…
tailcat-stop = Остановить
tailcat-give-up = Больше не запускать
tailcat-give-up-line = Туннель всё ещё включён
tailcat-stop-first = Сначала остановите туннель

# One tunnel
tailcat-here = На этом компьютере
tailcat-to = На сервере: { $to }
tailcat-to-udp = UDP, на сервере: { $to }
tailcat-socks = Прокси SOCKS5
tailcat-socks-info = Копируется адрес прокси с именем пользователя и паролем. Сам сервер доступен по имени «server.tailcat». Другие адреса доступны, только если сервер — exit node. Их имена ищет этот компьютер, мимо туннеля. UDP не поддерживается.
tailcat-server = Сервер
tailcat-address = Адрес сервера
tailcat-address-info = Адрес начинается с «tc». Это секрет, поэтому он нигде не показывается. TailSocks хранит его в файле, который можете прочитать только вы.
tailcat-key = Ключ этого клиента
tailcat-key-info = Добавьте этот открытый ключ в список разрешённых клиентов на сервере. Тогда никто другой не подключится, даже если узнает адрес. У каждого туннеля свой ключ.
tailcat-relay = Relay
tailcat-relay-forget = Забыть
tailcat-change = Настройки
tailcat-change-do = Изменить…
tailcat-remove = Удаление туннеля
tailcat-remove-do = Удалить…

# The form
tailcat-form-title = Туннель
tailcat-form-name = Название
tailcat-form-keep = Если оставить пустым, адрес не изменится
tailcat-form-forwards = Порты
tailcat-form-forwards-info = «8080» открывает порт 8080 сервера здесь, на 127.0.0.1:8080. «18080:80» — здесь порт 18080, на сервере 80. Для «3001:192.168.1.5:3001» сервер должен быть exit node. Если портов несколько, разделите их запятыми. Этими портами без пароля могут пользоваться все программы и пользователи этого компьютера. Сами порты никогда не меняются, и устройствам ваших tailnet они недоступны.
tailcat-form-socks = Порт SOCKS5
tailcat-form-socks-info = Необязательно. Это прокси на 127.0.0.1, который работает через сервер, для TCP и UDP. TailSocks всегда защищает его именем пользователя и паролем.
tailcat-form-udp-forwards = Порты UDP
tailcat-form-udp-forwards-info = Необязательно. Пишутся так же, как порты выше, но для UDP, например «5353:53» для DNS. Порт UDP может совпадать с портом TCP. Открыт ли он на сервере, отсюда не видно: если нет, ответа просто не будет.
tailcat-form-port = Порт SOCKS5 — число от 1 до 65535
tailcat-form-no-name = Введите название
tailcat-form-no-address = Введите адрес сервера
tailcat-form-no-ports = Укажите порты TCP или UDP либо порт SOCKS5
tailcat-form-save-title = Сохранение не запускает туннель
tailcat-form-save = Сохранить

# Questions
tailcat-ask-start = Запустить «{ $name }»?
tailcat-start-yes = Запустить
tailcat-plan-forward = Адрес { $from } на этом компьютере будет вести к { $to } на сервере.
tailcat-plan-forward-udp = UDP: адрес { $from } на этом компьютере будет вести к { $to } на сервере.
tailcat-plan-users = Этими портами без пароля могут пользоваться все программы и пользователи этого компьютера.
tailcat-plan-socks = Прокси SOCKS5 { $address } будет вести к серверу. Если сервер — exit node, через прокси доступно и всё, что за ним. Прокси защищён паролем. Имена сайтов ищет этот компьютер, мимо туннеля.
tailcat-plan-outside = Этот трафик идёт мимо всех аккаунтов, exit node и kill switch.
tailcat-plan-protected = В этих аккаунтах kill switch включён или его состояние неизвестно: { $names }. Этот туннель он не защищает.
tailcat-plan-site = Relay пока неизвестен. Сначала TailSocks запросит его у https://{ $site }. Сайт увидит настоящий адрес этого компьютера. После этого relay будет известен.
tailcat-plan-relay = Relay: { $relays }
tailcat-plan-sees = Relay видит настоящий адрес этого компьютера. Через него может идти трафик, но прочитать его он не сможет. При прямом соединении настоящий адрес увидит и другой компьютер.
tailcat-plan-insecure = TLS не проверяет подлинность этого relay, поэтому его может подменить кто-то по пути. Соглашайтесь, только если это ваш relay.
tailcat-plan-proxy = Системный прокси { $proxy } может использоваться для relay и его поиска, но никогда для прямого соединения.
tailcat-ask-remove = Удалить этот туннель?
tailcat-ask-remove-text = Его адрес, ключи и пароль будут удалены с этого компьютера. Отменить это нельзя.
tailcat-remove-yes = Удалить туннель

# A server
tailcat-form-kind = Этот компьютер
tailcat-form-client = Клиент
tailcat-form-server = Сервер
tailcat-form-targets = Общие порты
tailcat-form-targets-info = Клиентам доступны только эти порты TCP и порты UDP ниже на 127.0.0.1 этого компьютера, например «22, 8080». Прокси и туннели TailSocks указать нельзя: через них клиенты попали бы в ваши сети, в том числе через ваш exit node.
tailcat-form-no-targets = Укажите хотя бы один порт TCP или UDP
tailcat-form-udp-targets = Общие порты UDP
tailcat-form-udp-targets-info = Необязательно. Порты UDP на 127.0.0.1 этого компьютера, например «53, 51820». Правила те же, что для портов TCP.
tailcat-form-access = Кто может подключаться
tailcat-form-access-info = Если выбраны ключи из списка, одного адреса для подключения мало. Пустой список означает «никто», и сервер не запустится.
tailcat-form-listed = По ключам
tailcat-form-anyone = Любой
tailcat-form-keys = Ключи клиентов
tailcat-form-keys-info = Открытые ключи начинаются с «nodekey:». В TailSocks такой ключ есть на странице каждого клиентского туннеля. Если ключей несколько, разделите их запятыми.
tailcat-for-clients = Для клиентов
tailcat-targets = Общие порты
tailcat-udp-targets = Общие порты UDP
tailcat-who = Кто может подключаться
tailcat-who-listed = Только по ключам из списка. Ключей: { $count }
tailcat-who-anyone = Любой, кто знает адрес
tailcat-own-address = Адрес для клиентов
tailcat-own-address-info = Адрес — секрет, поэтому он нигде не показывается. Давайте его только тем, кто должен подключаться. Он действует, пока вы не создадите новый.
tailcat-no-address = Адреса ещё нет
tailcat-new-address = Новый адрес
tailcat-create = Создать…
tailcat-create-yes = Создать адрес
tailcat-state-no-client = Работает, подключений ещё не было
tailcat-state-serving = Работает, открыто подключений: { $count }
tailcat-plan-targets = Другим компьютерам в интернете будут доступны только эти порты этого компьютера: { $targets }
tailcat-plan-udp-targets = Другим компьютерам в интернете будут доступны эти порты UDP этого компьютера: { $targets }
tailcat-ask-create = Создать адрес?
tailcat-ask-create-site = TailSocks запросит у https://tailcat.dev список relay и проверит, как быстро отвечает каждый. Все они увидят настоящий адрес этого компьютера. Самый быстрый станет relay этого сервера. Часть запросов может пойти через системный прокси.
tailcat-ask-create-old = Если адрес у сервера уже есть, он перестанет работать, даже для клиентов с ключами из списка. Пока вы не запустите сервер, порты никому не доступны.
tailcat-ask-anyone = Разрешить подключаться любому, кто знает адрес?
tailcat-ask-anyone-text = Любой, кто получит адрес, сможет пользоваться этими портами этого компьютера: { $ports }. В том числе те, кому его передаст кто-то другой. Адрес действует, пока вы не создадите новый.
tailcat-anyone-yes = Разрешить всем

# On the other pages
tailcat-waits = TailCat: «{ $name }» ждёт вашего ответа
tailcat-waits-text = Туннель не работает. С тех пор как вы разрешили его запуск, что-то изменилось: kill switch или relay. Посмотрите, что сделает запуск теперь.
tailcat-waits-show = Открыть туннель

# Messages start with "net-". They are about pings, the network test and DNS.

net-title = Сеть аккаунта
net-now = только что
net-ago = { $count } { $unit ->
    [minutes] мин
    [hours] ч
   *[days] дн.
} назад
net-ms = { $ms } мс
net-unknown = Неизвестно
net-not-understood = Приложение не понимает ответ
net-stop = Остановить
net-stopped = Остановлено
net-again = Измерить снова
net-more = Здесь не показано: { $count }
net-cut = Есть и другие данные, здесь они не показаны.
net-tun = Это об аккаунте в режиме прокси. У TUN свой tailscaled, о нём здесь ничего нет.

# Pings to one device
net-ping-title = Пинг
net-ping = Проверить
net-ping-again = Ещё раз
net-ping-hint = tailscaled этого аккаунта отправляет 5 пингов, как он делает и сам, когда ищет путь. Видно, отвечает ли устройство и каким путём. Программы могут идти другим путём. После «Остановить» новых пингов не будет. Ответа ждём до 5 секунд. Exit nodes Mullvad отвечать не могут.
net-ping-try = Пинг { $n } из { $count }
net-ping-none = { $count ->
    [one] Нет ответа на { $count } пинг
    [few] Нет ответа на { $count } пинга
   *[other] Нет ответа на { $count } пингов
}
net-ping-some = ответов: { $answered } из { $count }
net-ping-silent = Нет ответа
net-ping-impossible = Не может отвечать на пинг
net-ping-failed = Не удалось: { $reason }
net-way-direct = напрямую, { $addr }
net-way-relay = через relay { $addr }
net-way-peer-relay = через peer relay, { $addr }
net-way-unknown = путь неизвестен

# Pings to all exit nodes
net-all = Задержка
net-all-start = Проверить все
net-all-again = Проверить снова
net-all-hint = Проверяем до 50 exit nodes из списка ниже, по 4 одновременно. Выбрать другие можно поиском. Проверка идёт, только пока открыта эта страница, и ничего не выбирает. Проверяем только те, что в сети. Exit nodes Mullvad на пинг не отвечают, их сравнивает «Подобрать». Малая задержка не говорит о скорости интернета у exit node.
net-all-none = Здесь никто не может ответить на пинг
net-all-tested = проверено: { $n } из { $count }
net-all-fastest = Быстрее всех { $name }, { $time }
net-all-silent = Никто не ответил
net-all-sort = Сначала быстрые
net-all-this = быстрее всех
net-all-no-answer = нет ответа
net-all-failed = ошибка

# The network test
net-check = Проверка сети
net-measure = Измерить
net-check-hint = tailscaled этого аккаунта измеряет сеть сейчас, как он время от времени делает и сам. Он обращается к relay-серверам своего control-сервера и к роутеру обычным путём: прокси для control-сервера и kill switch действуют как всегда. Эти запросы никогда не идут через exit node. Relay-серверы, как обычно, видят адрес этого компьютера.
net-measured = Измерено: { $ago }
net-no-relays = Control-сервер не дал ни одного relay, измерять нечем
net-no-report = tailscaled не сообщил результат вовремя. Есть ли сеть?
net-connection = Соединение
net-works = Работает
net-works-not = Не работает
net-udp = UDP
net-udp-blocked = Закрыт: устройства доступны только через relay
net-udp-hint = Прямым соединениям с другими устройствами нужен UDP.
net-ipv4 = IPv4
net-ipv6 = IPv6
net-ipv6-off = Выключен в системе
net-ip-hint = Это внешний адрес компьютера, каким его видят relay-серверы. Это не адрес exit node.
net-nat = NAT
net-nat-easy = Простой: прямые соединения обычно возможны
net-nat-hard = Сложный: прямые соединения часто невозможны
net-nat-hint = При сложном NAT роутер берёт новый порт для каждого адреса. Может помочь проброс портов в роутере.
net-mapping = Проброс портов
net-mapping-none = Роутер его не предлагает
net-mapping-hint = С ним роутер пропускает прямые соединения от других устройств. Здесь видно, что роутер предлагает, а не то, что порт сейчас открыт.
net-mtu = MTU
net-mtu-fine = { $mtu }, нужно не меньше { $needed }
net-mtu-small = { $mtu } мало, нужно { $needed }
net-mtu-hint = Самый большой пакет интерфейса, который ведёт в интернет. Если значение мало, на прямых соединениях могут теряться большие пакеты: короткие запросы работают, а большие ответы не приходят. На relay это не влияет. Причиной может быть другой VPN или виртуальная машина.
net-portal = Страницы входа в сеть
net-portal-off = Не проверяются
net-portal-hint = Такие страницы (captive portal) часто бывают в гостиницах и кафе. Проверка обращалась бы к серверам Tailscale напрямую, мимо прокси для control-сервера. Поэтому TailSocks собран без неё.
net-relays = Relay-серверы: { $count }
net-relay-home = домашний
net-relay-unmeasured = В этот раз не измерен
net-relays-hint = Все relay-серверы tailscaled измеряет не чаще раза в 5 минут.

# DNS
net-dns = DNS
net-dns-network = Для программ, которые спрашивают 100.100.100.100
net-dns-state = DNS сети
net-dns-settings = Настройки DNS
net-dns-on = Включён
net-dns-none = Нет
net-dns-off = Здесь не используется
net-dns-off-line = Вы выключили DNS этой сети
net-dns-off-hint = Это касается только 100.100.100.100. Имена, которые ищут прокси, от этого не зависят. Остальное в этой карточке прислал control-сервер.
net-dns-magic = MagicDNS
net-dns-magic-off = В этой сети выключен
net-dns-magic-hint = tailscaled сам знает имена устройств и не спрашивает о них серверы.
net-dns-servers = DNS-серверы
net-dns-servers-hint = Для всех остальных имён. Если выбран exit node, обычно вместо них спрашивают его.
net-dns-with-exit = { $addr } (и с exit node)
net-dns-search = Домены поиска
net-dns-records = Другие имена от сервера
net-dns-routes = Свои серверы для доменов
net-dns-routes-hint = Об именах в этом домене спрашивают эти серверы. Если выбран exit node, они обычно не используются.
net-dns-route-none = Только имена, которые знает tailscaled
net-dns-proxies = Прокси аккаунта
net-dns-proxies-row = Имена вне этой сети
net-dns-proxies-hint = Прокси SOCKS5 и HTTP знают имена устройств и дополнительные имена от control-сервера. Остальное они ищут так, как показано здесь, и никогда через DNS этого компьютера. Программа может искать имя и сама, до обращения к прокси. Тогда это не действует.
net-dns-proxies-tailscaled = DNS Tailscale, как выше: split DNS, DNS у exit node или серверы выше, иначе { $servers }. DNS этого компьютера — никогда.
net-dns-proxies-doh = Сервер DNS-over-HTTPS { $server }, через exit node, если он выбран. Имена сети всё равно ищет DNS Tailscale.
net-dns-proxies-system = Обычный DNS этого компьютера
net-dns-proxies-exit = Exit node, а если он не отвечает за DNS, через него { $servers }. Настройки kill switch могут разрешать и другое.
net-dns-proxies-either = Exit node, а если он не отвечает за DNS, обычный DNS компьютера
net-dns-lookup = Поиск имени
net-dns-name = Имя
net-dns-kind = Тип
net-dns-result = Результат
net-dns-look-up = Найти
net-dns-lookup-hint = Запрос идёт в DNS tailscaled, как у программы, которая спрашивает 100.100.100.100. Серверы, запасной DNS и kill switch те же. Прокси аккаунта ищут имена иначе и могут найти другое. Если имя могут увидеть DNS-серверы вне защищённого exit node, сначала будет вопрос.
net-dns-empty = Записей этого типа нет
net-dns-found = Записей: { $count }
net-dns-no-name = Такого имени нет
net-dns-error = В ответе ошибка: { $code }
net-dns-answer = Ответ
net-dns-ttl = Действует { $seconds } с
net-dns-asked = Серверы для этого имени
net-dns-asked-hint = tailscaled не сообщает, какой из них ответил. Он может сам знать это имя или спросить запасной DNS.
net-dns-question = Искать это имя?
net-dns-question-text = Пока ничего не отправлено. Имя «{ $name }» могут увидеть DNS-серверы вне защищённого exit node:
net-dns-question-long = Они и сети по пути могут увидеть имя и адрес этого компьютера. Пока вы не уйдёте с этой страницы и не изменятся exit node или защита аккаунта, по тем же причинам вопроса больше не будет.
net-dns-question-yes = Найти это имя
net-dns-question-no = Отмена
net-dns-leaves-no_exit_node = Exit node не выбран, поэтому DNS-серверы сети или запасные могут получить запрос напрямую.
net-dns-leaves-no_kill_switch = Kill switch выключен, поэтому запрос может пойти мимо exit node.
net-dns-leaves-direct_dns = Если exit node не найдёт публичное имя, kill switch разрешает искать его напрямую. Тогда запрос получат запасные DNS-серверы.
net-dns-leaves-networks = Kill switch пропускает некоторые сети мимо exit node. DNS-сервер в такой сети может получить запрос напрямую.
net-dns-leaves-other = Другая причина: { $reason }

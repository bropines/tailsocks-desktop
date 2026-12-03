# Messages start with "routes-".
routes-title = Проверка маршрутов
routes-line = Куда на самом деле идут трафик и DNS
routes-hint = Здесь видно, что система говорит о своих маршрутах, DNS и прокси: TailSocks запускает её собственные программы, которые только читают. Ничего не меняется и не отправляется, особые права не нужны. Что не удалось прочитать, показано как неизвестное, а не как нормальное.
routes-copy = Скопировать как текст
routes-copy-hint = Копирует всё это текстом для отчёта. Личные данные, например публичные адреса и имена, скрыты. Прочитайте текст, прежде чем отдавать его.
routes-copy-button = Копировать

routes-verdicts = Итог
routes-verdict-hint = Сделан из фактов ниже.
routes-v-all-tun = Весь трафик идёт через интерфейс Tailscale ({ $subject })
routes-v-part-tun = Через интерфейс Tailscale идёт только часть трафика ({ $subject })
routes-v-tailnet-only = Через Tailscale идут только адреса тейлнета ({ $subject })
routes-v-proxy-only = Через Tailscale идут только программы с прокси
routes-v-other-vpn = Маршрут по умолчанию у другого VPN ({ $subject })
routes-v-no-route = У этого компьютера нет маршрута в интернет
routes-v-routes-unknown = Куда идёт трафик, неизвестно
routes-v-dns-leak = DNS может утекать на { $subject }, пока весь трафик идёт через Tailscale
routes-v-dns-tailnet = Все серверы DNS достигаются через Tailscale
routes-v-dns-system = DNS идёт на серверы сети ({ $subject })
routes-v-dns-unknown = Куда идёт DNS, неизвестно
routes-v-new = Неизвестно: { $code }

routes-ways = Маршруты
routes-ways-hint = Интерфейс и шлюз для каждого адреса выбирает сама система, со всеми своими таблицами и правилами. На эти адреса ничего не отправляется. «Tailscale» значит, что у интерфейса есть адрес Tailscale. «Похоже на другой VPN» значит, что он соединяет две точки или называется как интерфейс VPN. VPN, который притворяется Ethernet, не находится.
routes-default = Маршрут по умолчанию, { $family }
routes-public = Интернет, { $family }
routes-range = Адреса тейлнета { $range }
routes-peer = Устройство тейлнета { $address }
routes-magicdns = MagicDNS 100.100.100.100
routes-resolver = Сервер DNS { $address }
routes-none = Маршрута нет
routes-via = через { $gateway }
routes-mark-tailscale = Tailscale
routes-mark-vpn = похоже на другой VPN
routes-mark-scoped = только для программ, выбравших интерфейс

routes-dns = DNS
routes-dns-hint = Серверы, у которых система спрашивает имена, в её порядке. Система может спрашивать их одновременно, а программа может использовать свой DNS.
routes-dns-all = Серверы для всех имён
routes-resolver-n = Сервер { $n }
routes-magic = MagicDNS
routes-magic-hint = Есть ли 100.100.100.100 среди серверов системы.
routes-magic-default = Для всех имён
routes-magic-split = Только для некоторых имён
routes-magic-no = Не используется
routes-search = Домены поиска
routes-rules = DNS для отдельных доменов
routes-rules-hint = Раздельный DNS или правила NRPT: имена домена идут на эти серверы.

routes-proxy = Прокси
routes-proxy-hint = Прокси, которые называют система или среда этой программы. Программы могут ими пользоваться, а могут нет. Пароли скрыты.
routes-proxy-none = Прокси не задан
routes-rule = Правило таблицы маршрутов
routes-rule-hint = Правила Linux, которые выбирают таблицу маршрутов, например от wg-quick. Три стандартных не показаны.

routes-read = Откуда это известно
routes-read-title = Программы системы
routes-read-ok = Прочитано всё ({ $count })
routes-read-bad = Не удалось прочитать источников: { $count }
routes-read-hint = Что не удалось прочитать, делает факты выше неполными.

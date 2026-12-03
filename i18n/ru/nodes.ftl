# Messages start with "nodes-". They are about details of devices, and the
# suggested exit node.

# Rows and details
nodes-seen = последний раз { $count } { $unit ->
    [minutes] мин
    [hours] ч
   *[days] дн.
} назад
nodes-size = { $amount } { $unit ->
    [b] Б
    [kb] кБ
    [mb] МБ
    [gb] ГБ
   *[tb] ТБ
}
nodes-expired = ключ истёк
nodes-shared-in = поделились с вами
nodes-shared-out = может только подключаться к вашим устройствам
nodes-way-direct = напрямую
nodes-way-relay = через relay
nodes-way-peer-relay = через peer relay
nodes-way-idle = сейчас не используется
nodes-way-unknown = неизвестно

# Details
nodes-group-way = Соединение
nodes-group-addresses = Имя и адреса
nodes-group-owner = Владелец и доступ
nodes-group-system = Об устройстве
nodes-gone = Этого устройства больше нет в сети.
nodes-not-known = неизвестно
nodes-name = Полное имя
nodes-state = Состояние
nodes-way = Соединение сейчас
nodes-received = Получено
nodes-sent = Отправлено
nodes-addresses = Адреса
nodes-owner = Владелец
nodes-tags = Теги
nodes-shared = Общий доступ
nodes-key = Ключ
nodes-key-never = бессрочный
nodes-key-over = срок закончился
nodes-key-in = истекает через { $count } { $unit ->
    [minutes] мин
    [hours] ч
   *[days] дн.
}
nodes-system = Система
nodes-model = Модель
nodes-program = Программа
nodes-version = Версия Tailscale
nodes-exit-node = Exit node
nodes-exit-node-offered = предлагает
nodes-id = ID
nodes-way-problem = Как сейчас идёт соединение, неизвестно: { $reason }
nodes-more-problem = Подробности о системе неизвестны: { $reason }

# Copy as…
nodes-copy-http = Адрес HTTP
nodes-copy-https = Адрес HTTPS
nodes-copy-ssh-cmd = Команда SSH для командной строки
nodes-copy-ssh-powershell = Команда SSH для PowerShell
nodes-url-note = Работает только в программах, которые используют прокси этого аккаунта: SOCKS5 { $proxy }.
nodes-ssh-note = Подключается только через прокси этого аккаунта. TailSocks должен быть включён.
nodes-ssh-windows-note = Для OpenSSH, который входит в Windows. Подключается только через прокси этого аккаунта. TailSocks должен быть включён.
nodes-ssh-missing = Рядом с приложением нет программы tailsocks, или её путь не подходит, поэтому это другая команда.

# The suggested exit node
nodes-suggest = Подходящий exit node
nodes-suggest-ask = Подобрать
nodes-suggest-hint = Подбирает подходящий exit node, но не включает его.
nodes-suggest-asking = Подбираем…
nodes-suggest-long = Это занимает больше времени, чем обычно…
nodes-suggest-found = Предложен: { $name }
nodes-suggest-nearest = tailscaled не объясняет выбор. Обычно он выбирает exit node с ближайшим relay или ближайший по расстоянию. Из одинаковых берёт любой.
nodes-suggest-priority = tailscaled не объясняет выбор. В этой сети он выбирает по приоритетам от управляющего сервера.
nodes-suggest-no-reason = tailscaled не объясняет выбор.
nodes-suggest-use = Включить
nodes-suggest-selected = { $name } уже выбран
nodes-suggest-changed = { $name } больше нельзя использовать
nodes-suggest-none = Сервер ничего не предлагает
nodes-suggest-none-info = Управляющий сервер не рекомендует ни одного доступного сейчас exit node. Рекомендации даёт не каждый управляющий сервер. Выбрать exit node можно ниже.
nodes-suggest-not-ready = Пока нет замеров, повторите через несколько секунд
nodes-suggest-not-ready-info = tailscaled ещё не измерил соединение.
nodes-suggest-unavailable = Этот tailscaled не умеет предлагать exit node
nodes-suggest-unknown = Приложение не понимает ответ
nodes-suggest-unknown-info = Обновите TailSocks.
nodes-suggest-failed = Не удалось подобрать exit node: { $reason }
nodes-suggest-again = Запросить снова

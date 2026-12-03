# Messages start with "speed-".
speed-title = Скорость и история
speed-line = Трафик сейчас и каким было соединение
speed-tab = Скорость
speed-history = История

# The speed
speed-rx = Приём
speed-tx = Отправка
speed-about = Зашифрованный трафик с другими устройствами, в том числе с exit node, как его считает tailscaled. Служебные данные WireGuard входят. Не входят трафик мимо tailnet, то, что не пропустил kill switch, поиск пути к устройствам и заголовки UDP, IP и ретрансляторов.
    Отправленное сразу и напрямую, и через ретранслятор считается дважды. Отправленное считается, даже если система не смогла это отправить, а принятым может считаться всё, что пришло на UDP-порт tailscaled. Измеряется, только пока открыта эта страница или видна её плитка на главной.
speed-exact = Среднее за { $seconds } с. Из-за момента измерения оно может отличаться не больше чем на { $percent }%.
speed-first = Нужны два измерения
speed-tile = Вход { $rx }, выход { $tx }
speed-tile-time = В среднем за { $seconds } с
speed-unavailable = Этот tailscaled не считает свой трафик
speed-minute = Последняя минута
speed-graph = Последняя минута. Самый большой приём: { $rx }, самая большая отправка: { $tx }
speed-missing = Не измерено: { $seconds } с
speed-top = Верх: { $speed }
speed-legend = Закрашен приём, линия — отправка, штриховка — не измерено.
speed-last-gap = Последний пропуск: { $reason }

speed-gap-missed = Слишком долго не было измерений
speed-gap-failed = Не удалось измерить
speed-gap-connection = Не было подключения
speed-gap-layer = Не было связи с фоновой программой
speed-gap-restarted = tailscaled перезапустился или сменилось состояние
speed-gap-clock = Компьютер спал, или перевели часы
speed-gap-inexact = Ответ шёл слишком долго и неточен
speed-gap-reset = tailscaled начал считать заново

speed-ways = Пути за последнюю минуту
speed-ways-about = Приём и отправка вместе, только за измеренное время. Рукопожатия и другие короткие сообщения WireGuard тоже считаются. Полоса показывает, когда этот путь использовался.
speed-way-direct = Напрямую
speed-way-relay = Через ретранслятор
speed-way-peer = Через другое устройство
speed-way-other = Другой путь
speed-way-unused = Не использовался

# The history
speed-hours = { $count } ч
speed-sum = За это время
speed-connected = Подключено { $percent }% времени работы
speed-no-breaks = без обрывов
speed-breaks = { $count ->
    [one] { $count } обрыв
    [few] { $count } обрыва
   *[other] { $count } обрывов
}
speed-off = Было выключено
speed-nothing = Наблюдений пока нет
speed-since = Начало наблюдения
speed-watched = Впервые замечено { $ago }
speed-gaps = Неизвестно
speed-unwatched = Без наблюдения: { $count } { $unit ->
    [minutes] мин
    [hours] ч
   *[days] д
}
speed-history-about = История за последние 25 часов, не больше 500 изменений. Она хранится только в памяти и начинается заново вместе с фоновой программой или если часы перевели назад. Что было раньше, во время сна и когда от tailscaled не было вестей, неизвестно. Обрывами это не считается.
    «Или раньше» — так уже было, когда началось наблюдение. Чем выше полоса, тем лучше было соединение. Штриховка — никто не наблюдал. Каким путём шёл трафик, измеряется только на вкладке «Скорость».
speed-changes = Изменения
speed-more = Ещё
speed-seen = или раньше
speed-exit = Exit node: { $name }
speed-exit-none = Без exit node
speed-exit-gone = устройства уже нет

speed-kind-connected = Подключено
speed-kind-blocked = Трафик блокировал kill switch
speed-kind-trouble = Подключено, но есть проблема
speed-kind-network = Нет сети
speed-kind-connecting = Подключение
speed-kind-you = Нужен был вход или одобрение
speed-kind-disconnected = Отключено
speed-kind-stopped = Выключено
speed-kind-failed = Ошибка
speed-kind-unknown = Никто не наблюдал

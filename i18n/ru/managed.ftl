# Управление этим компьютером с телефона.

managed-title = Управление этим компьютером
managed-line = С сопряжённых устройств
managed-on = Разрешить управление этим компьютером
managed-on-hint = Устройства из tailnet этого аккаунта, которые вы сопрягли кодом, смогут управлять здесь этим аккаунтом. Для каждого аккаунта это выключено, пока вы не включите.
managed-older = Фоновая программа слишком старая
managed-from = { $count ->
    [one] Управление: { $count } сопряжённое устройство
    [few] Управление: { $count } сопряжённых устройства
   *[other] Управление: { $count } сопряжённых устройств
}

# Состояния
managed-state-unknown = Неизвестно
managed-state-off = Выключено
managed-state-off-unsaved = Выключено, но после перезапуска может включиться
managed-state-unsaved = Выключено, но сопряжения не сохранены
managed-state-no-incoming = Включено, но входящие соединения запрещены
managed-state-open = Открыто для tailnet: порт 28115
managed-state-waiting = Включено, ждёт запуска аккаунта
managed-state-starting = Включается
managed-state-failed = Включено, но не работает
managed-turning-on = Проверяем и включаем…
managed-needs-account = Сначала подключите аккаунт
managed-problem = Управление: в чём проблема
managed-unsaved = Сопряжения не сохранены
managed-unsaved-hint = Мы пробуем снова. До этого удалённое устройство может снова получить доступ после перезапуска TailSocks.
managed-unreachable = Ни одно устройство не может подключиться
managed-off = Выключить управление
managed-off-hint = Работает и во время включения. Если выключение раньше не записалось, запишем ещё раз.
managed-off-button = Выключить

# Вопрос перед включением
managed-on-question = Разрешить управление аккаунтом «{ $name }»?
managed-on-who = Каждое устройство, которому это разрешают правила tailnet этого аккаунта, сможет подключиться к порту 28115 этого компьютера. А пока показан код сопряжения — пробовать коды.
managed-on-again = { $count ->
    [one] С прошлого раза осталось { $count } сопряжённое устройство. Оно сразу сможет управлять снова.
    [few] С прошлого раза осталось { $count } сопряжённых устройства. Они сразу смогут управлять снова.
   *[other] С прошлого раза осталось { $count } сопряжённых устройств. Они сразу смогут управлять снова.
}
managed-on-port = Если защита порта включена, другие программы на порту 28115 этого компьютера из tailnet недоступны.
managed-on-tun = Только для режима прокси. В режиме TUN ничего не работает и не открывается.
managed-on-yes = Включить
managed-unknown-rights = Пока неизвестно, что сможет делать сопряжённое устройство. Подождите.
managed-rights-owner = Ваши собственные устройства становятся владельцами. Владелец может: { $all }.
managed-rights-guest = Чужие устройства и устройства с тегами становятся гостями. Гость может: { $all }.
managed-can-status = видеть состояние этого аккаунта, его exit node и предупреждения, а также имя, систему и версии на этом компьютере
managed-can-unpair = отменить своё сопряжение
managed-can-identify = показать здесь своё имя
managed-can-exit-nodes = видеть, какие exit node доступны этому аккаунту
managed-can-exit-node-set = выбирать exit node этого аккаунта, и его трафик пойдёт через выбранное устройство
managed-can-exit-node-clear = выключить exit node, если kill switch точно выключен. Тогда трафик аккаунта пойдёт напрямую
managed-can-settings = видеть настройки DNS, подсетей и локальной сети этого аккаунта и что этот компьютер предлагает в tailnet
managed-can-settings-accept-dns = включать и выключать DNS tailnet
managed-can-settings-accept-routes = включать и выключать подсети других устройств
managed-can-settings-exit-node-lan-access-off = выключать доступ в локальную сеть в обход exit node
managed-can-settings-advertise-exit-node-off = перестать предлагать этот компьютер как exit node
managed-can-settings-advertise-routes-off = перестать предлагать подсети
managed-can-settings-full-control-off = выключать полный доступ
managed-can-settings-advertise-exit-node = предлагать этот компьютер как exit node, чтобы другие выходили в интернет через него
managed-can-settings-advertise-routes = предлагать любые подсети, чтобы другие могли подключаться к устройствам в сетях этого компьютера
managed-can-action-reconnect-relays = заново подключать компьютер к relay
managed-can-confirm = подтверждать свои изменения
managed-changes-undone = Если изменение может оборвать связь с устройством или что-то открывает, оно откатится через 60 секунд, если то же устройство его не подтвердит. То, что вы меняете здесь сами, не откатывается. С kill switch устройство может выбрать другой exit node, но не может выключить его, менять DNS tailnet и включать подсети. Пока фоновая программа не работает, ничего не откатывается.
managed-rights-paired = Это относится и к уже сопряжённым устройствам.

# Что им можно
managed-access = Что могут сопряжённые устройства
managed-more = Эта версия умеет больше
managed-more-line = Сопряжённым устройствам это пока нельзя
managed-more-hint = Обновление само никогда не даёт сопряжённым устройствам новых прав. Посмотрите, что появилось, и разрешите.
managed-more-button = Посмотреть…
managed-agree-question = Разрешить больше сопряжённым устройствам «{ $name }»?
managed-agree-yes = Разрешить
managed-guests = Гости могут выбирать exit node
managed-guests-hint = Гости — это чужие устройства и устройства с тегами. Если выключить, ожидающее изменение гостя откатится.
managed-guests-question = Разрешить гостям выбирать exit node для «{ $name }»?
managed-guests-opens = Гость сможет отправить трафик этого аккаунта через любой доступный ему exit node, в том числе через своё устройство. Оно увидит, куда идёт трафик, и сможет прочитать и изменить то, что не зашифровано. Это работает и с включённым kill switch.
managed-guests-yes = Разрешить гостям
managed-full = Полный доступ для владельцев
managed-full-hint = Владельцы смогут ещё предлагать этот компьютер как exit node и открывать его сети. Включается только здесь, выключить может и сопряжённый владелец. Тогда ожидающее изменение, для которого он был нужен, откатится.
managed-full-question = Дать владельцам полный доступ к «{ $name }»?
managed-full-opens = Устройство владельца сможет дать другим выход в интернет через этот компьютер с его адресом и доступ к устройствам в его локальных сетях. Это заработает после одобрения в tailnet, а оно бывает и автоматическим. То же сможет сделать и тот, кто украдёт телефон. Гости не получат ничего нового.
managed-full-yes = Дать полный доступ

# Изменение, которое ждёт подтверждения
managed-change = Изменение с устройства
managed-change-open = Пока не подтверждено
managed-change-hint = Изменение откатится, если то же устройство вовремя его не подтвердит. Вы можете решить сейчас. Если вы сами измените ту же настройку, ваш выбор останется. Если прежнее значение теперь может быть менее безопасным, изменение само не откатится, и решаете вы.
managed-change-left = Откатится через { $seconds } с
managed-change-undoing = Откатывается
managed-change-waits = Ждёт, пока аккаунт запустится и подключится
managed-change-again = Пробуем снова
managed-change-failed = Откатить не удалось
managed-change-failed-hint = Поэтому изменение пока остаётся. Вы можете оставить его или сами изменить настройку.
managed-change-undo = Откатить
managed-change-keep = Оставить
managed-change-lost = С записью об изменении что-то не так
managed-change-lost-hint = Изменение с устройства может не откатиться или откатиться, хотя его уже подтвердили. Проверьте exit node и другие настройки. Пока вы этого не сделаете, устройства ничего не смогут менять.
managed-change-checked = Всё проверено
managed-key-exit-node = exit node
managed-key-accept-dns = DNS tailnet
managed-key-accept-routes = подсети других устройств
managed-key-exit-node-lan-access = локальная сеть в обход exit node
managed-key-advertise-exit-node = предлагать как exit node
managed-key-advertise-routes = предлагаемые подсети
managed-key-full-control = полный доступ
managed-action-reconnect-relays = подключить к relay заново
managed-value-none = нет
managed-none-exit = без exit node
managed-value-on = включено
managed-value-off = выключено
managed-value-auto = выбирается автоматически

# Сопряжение
managed-pair = Сопрячь устройство
managed-pair-hint = Покажет код для TailSocks на другом устройстве. Откройте там этот компьютер и введите код или отсканируйте его.
managed-pair-button = Показать код…
managed-pair-not-open = Сначала управление должно открыться
managed-code-question = Показать код сопряжения для «{ $name }»?
managed-code-who = 10 минут каждое устройство, которому это разрешают правила tailnet, сможет пробовать коды. После 5 ошибок на всех код пропадёт. Первое устройство с верным кодом будет сопряжено.
managed-code-class = Поэтому никому больше его не показывайте. Владелец остаётся сопряжённым, пока вы его не удалите, а гость — 24 часа. Когда вы уйдёте со страницы, код пропадёт.
managed-code-yes = Показать код
managed-code-enter = Введите или отсканируйте его в TailSocks на другом устройстве
managed-code-left = Осталось { $time }
managed-code-wrong = Неверный код от { $name }. Осталось попыток: { $count }
managed-code-hide = Отменить код
managed-code-no-qr = Имя компьютера слишком длинное для QR-кода. Введите цифры.
managed-last-code = Последний код
managed-ended-paired = Сопряжено: { $name } ({ $class })
managed-ended-locked = Слишком много ошибок, последняя от { $name }
managed-ended-expired = Время вышло
managed-ended-other = Больше не действует, причина неизвестна

# Устройства
managed-devices = Сопряжённые устройства
managed-paired = Сопряжения
managed-none = Сопряжённых устройств нет
managed-until-removed = пока вы не удалите
managed-left = ещё { $count } { $unit ->
    [minutes] мин
    [hours] ч
   *[days] д
}
managed-paired-at = Сопряжено: { $ago }
managed-used-at = Последний запрос: { $ago }
managed-remove = Удалить

# Что произошло
managed-seen = Понятно
managed-journal = Журнал
managed-journal-all = Показать всё
managed-event-paired = сопряжено
managed-event-pair-failed = неверный код
managed-event-pair-locked = слишком много ошибок, код больше не действует
managed-event-unpaired = отменило своё сопряжение
managed-event-revoked = удалено здесь
managed-event-revoked-all = все сопряжения удалены здесь
managed-event-expired = время вышло
managed-event-reset = сопряжения удалены
managed-event-identify = просит показать его здесь
managed-event-denied = отказ
managed-event-exit-node = выбор
managed-event-setting = изменение
managed-event-action = действие
managed-event-unsure = могло не сработать
managed-event-confirmed = изменение подтверждено с устройства
managed-event-kept = изменение оставлено здесь
managed-event-taken = изменение не откатится: эту настройку изменили здесь
managed-event-gone = изменение исчезло вместе со входом
managed-event-reverted = изменение откатилось
managed-event-not-reverted = изменение не удалось откатить
managed-why-not-confirmed = не подтверждено
managed-why-restarted = фоновая программа перезапустилась
managed-why-turned-off = управление выключили или вход изменился
managed-why-pairing-ended = сопряжение закончилось
managed-why-right-ended = ему это больше нельзя
managed-why-undone-here = откатили здесь
managed-why-other-value = установилось не то, что просило устройство
managed-why-op-not-agreed = вы это пока не разрешали
managed-why-op-guest-exit-off = гостям нельзя выбирать exit node
managed-why-op-old-version = его TailSocks не умеет подтверждать изменения
managed-why-op-needs-full = полный доступ выключен
managed-why-setting-unknown = устройствам нельзя менять такую настройку
managed-why-setting-only-at-device = так можно только здесь
managed-why-action-unknown = компьютер не делает этого для устройств
managed-why-kill-switch = kill switch включён, или это неизвестно
managed-why-wrong-token = неверный ключ
managed-why-user-changed = теперь у него другой пользователь
managed-why-class-lost = это больше не устройство владельца
managed-why-op-never = это никогда нельзя
managed-why-op-not-allowed = ему это нельзя
managed-why-unreadable = файл был повреждён
managed-why-not-writable = файл нельзя записать
managed-why-missing = файла нет, поэтому управление выключено
managed-why-another-node = этот компьютер вошёл как другое устройство
managed-why-logged-out = вы вышли из аккаунта

# Отключить всё
managed-end = Отключить всё удалённое управление
managed-end-hint = Для всех аккаунтов: выключает управление, обрывает соединения, стирает коды и сопряжения. Действует, даже если не удалось сохранить, но тогда будет ошибка.
managed-end-button = Отключить всё…
managed-end-question = Отключить всё удалённое управление?
managed-end-all = Управление сразу выключится для всех аккаунтов. Коды и сопряжения всех аккаунтов будут стёрты.
managed-end-again = Чтобы снова управлять этим компьютером, придётся включить управление и заново сопрячь каждое устройство.
managed-end-yes = Отключить всё

# В «Что доступно извне»
managed-fact = Управление этим компьютером
managed-fact-hint = Пока это включено, к порту 28115 могут подключаться устройства, которым это разрешают правила tailnet. Делать что-то могут только сопряжённые, и только то, что написано на странице управления.

managed-port = Закрывать порт 28115 при управлении
managed-port-hint = Если выключить, к порту применяются обычные правила tailnet. Другой пользователь компьютера может получить токен сопряжённого устройства, если управление остановится.

# Права владельца для гостя на время (F115)
managed-can-elevate-request = просить права владельца на время. Решаете вы, а система подтверждает, что это вы
managed-elevate = Запросы прав владельца
managed-elevate-for = просит права владельца на { $count } { $unit ->
    [minutes] мин
    [hours] ч
   *[days] д
}
managed-elevate-until-pairing = просит права владельца до конца своего сопряжения (не больше 24 часов)
managed-elevate-hint = Пока они действуют, это устройство может всё, что может владелец, но не больше того, что вы разрешили владельцам. Система попросит вас подтвердить: Touch ID, Windows Hello или пароль этого компьютера. Права заканчиваются сами, когда выходит время, когда вы их отзовёте, когда кончается сопряжение и при перезапуске TailSocks.
managed-elevate-allow = Разрешить…
managed-elevate-refuse = Отказать
managed-elevated = Права владельца на время
managed-elevated-left = осталось { $count } { $unit ->
    [minutes] мин
    [hours] ч
   *[days] д
}
managed-elevated-end = Закончить сейчас
managed-event-elevate-asked = просит права владельца
managed-event-elevated = получило права владельца
managed-event-elevate-refused = в правах владельца отказано
managed-event-elevate-ended = права владельца закончились
managed-why-time = время вышло
managed-why-user = решили вы
managed-why-pairing = сопряжение закончилось
managed-why-off = управление выключено
managed-why-cancelled = подтверждение отменено
managed-why-failed = система не подтвердила вас
managed-reason-protected = Kill switch включён или его состояние неизвестно: откат может открыть путь мимо exit node.
managed-reason-exit_changed = Exit node мог измениться: старое значение может обойти защиту. Сохраните изменение или выберите настройку сами.
managed-reason-around_changed = Локальная сеть, подсети или DNS могли измениться после прежнего exit node. Сохраните изменение или выберите exit node сами.
managed-reason-protection_changed = Настройки kill switch могли измениться; прежнее значение может быть защищено слабее. Сохраните изменение или выберите настройку сами.
managed-reason-incoming = Раньше входящие подключения к предложенному могли быть заблокированы, а теперь оно будет доступно. Сохраните изменение или выберите, что предлагать, сами.
managed-reason-connector = Неизвестно, остался ли компьютер тем же app connector. Проверьте предлагаемые адреса и сохраните изменение.
managed-reason-still_offered = Адреса, добавленные устройством, всё ещё предлагаются. Проверьте их и сохраните изменение.
managed-reason-not_asked = Значение отличается и от прежнего, и от запрошенного; кто его установил, неизвестно. Проверьте его и сохраните изменение.
managed-reason-other_id = Возможно, компьютер вошёл как другое устройство. Сохраните изменение или выберите настройку сами.
managed-reason-not_known = Устройство пока неизвестно. Изменение отменится после подключения аккаунта.
managed-reason-other_profile = Сейчас используется другой профиль. Изменение отменится, когда вернётся прежний профиль.
managed-reason-gone = Вход удалён, поэтому отменять нечего.
managed-reason-unchecked = Откат записывался, но неизвестно, что он изменил и для какого входа. Проверьте настройку.
managed-reason-whose = Старое значение установлено, но неизвестно кем. Ничего не изменено.
managed-reason-whose_ip = Старый exit node был выбран по IP; неизвестно, соответствует ли ему текущий ID. Проверьте его.
managed-reason-keep_unknown = После записи отката текущее значение нельзя проверить. Чтобы всё же закончить, снова нажмите «Сохранить».
managed-reason-keep_value = Текущее значение отличается от запрошенного устройством. Проверьте значение ниже и снова нажмите «Сохранить», чтобы оставить его.

# Messages start with "files-".
files-title = Файлы
files-window = Открыть отправку в отдельном окне
files-window-short = В отдельном окне
files-window-title = Отправка файлов
files-window-close = Отправка продолжится и без этого окна
files-window-close-info = Это окно можно закрыть: отправка продолжится. Следить за ней можно в TailSocks на странице «Файлы». Если других окон TailSocks нет, приложение останется в трее, а если значка там нет — закроется. Отправке это не мешает.
files-window-asking = Передаём файлы…
files-window-asking-info = Фоновая программа TailSocks принимает файлы. Окно закроется, когда она ответит. Если она откажет, причина появится здесь.
files-window-close-now = Закрыть, не дожидаясь ответа
files-window-main = Открыть TailSocks
files-window-no-account = Аккаунтов пока нет. Сначала добавьте аккаунт в TailSocks.
files-window-notices = Новых сообщений в TailSocks: { $count }
files-no-window = Система не смогла открыть отдельное окно для отправки, поэтому выберите устройство здесь.
files-last-known = Последнее известное состояние:
files-too-many = Слишком много файлов, чтобы передать их за один раз: { $count }. Выберите их в этом окне.
files-drop = Отпустите файлы, чтобы выбрать, куда их отправить
files-old = Фоновая программа устарела
files-no-taildrop = Она не умеет отправлять и получать файлы. Замените её вверху окна или в настройках.
files-tab-send = Отправить
files-tab-received = Полученные
files-tab-history = История

# Sending
files-send-title = Отправить файлы
files-choose = Выбрать файлы…
files-choose-hint = { $os ->
        [linux] Или перетащите файлы в это окно, если ваша система это умеет. Ничего не отправится, пока вы не нажмёте «Отправить».
       *[other] Или перетащите файлы в это окно. Ничего не отправится, пока вы не нажмёте «Отправить».
    }
files-no-dialog = Системное окно выбора файлов не открылось. В Linux для него нужен xdg-desktop-portal или zenity. Ещё можно перетащить файлы сюда или выполнить команду: tailsocks send
files-remove = Убрать
files-remove-all = Убрать все
files-chosen = Выбрано: { $count }, { $size }
files-more = И ещё { $count }
files-is-folder = Папки не отправляются. Сделайте архив и отправьте его.
files-missing = Такого файла нет.
files-not-regular = Это не обычный файл.
files-unreadable = Его не удаётся прочитать.
files-device = На какое устройство?
files-no-files = Выберите файлы.
files-no-device = Выберите устройство.
files-bad-files = Уберите файлы, которые нельзя отправить.
files-device-gone = Выбранного устройства больше нет в списке.
files-outdated = Нет связи с фоновой программой TailSocks.
files-offline = не в сети
files-other-user = устройство другого пользователя, правила сети это не разрешают
files-not-allowed = в этой сети Taildrop выключен
files-no-taildrop-there = на этом устройстве нет Taildrop
files-not-ready = этот аккаунт не подключён
files-send = Отправить
files-send-to = Отправить на { $name }

# What is or was sent
files-sends-title = Отправленные файлы
files-to = на { $name }
files-queued = в очереди
files-sending = отправляется
files-finishing = устройство сохраняет файл
files-busy = устройство занято
files-busy-info = Устройство ещё занято прежней передачей файла с этим именем. TailSocks пробует снова.
files-error-busy = Устройство отказало: прежняя передача не закончена
files-error-busy-info = Устройство ещё не закончило прежнюю передачу файла с этим именем, поэтому отклонило эту. Так может быть несколько часов. Отправьте файл под другим именем или перезапустите на том устройстве Tailscale или TailSocks и повторите.
files-error-maybe-there = Возможно, файл уже там. Сначала проверьте устройство.
files-error-maybe-there-info = Устройство ещё не закончило прежнюю передачу файла с этим именем, но, возможно, уже получило тот файл целиком. Поэтому сама отправка не повторяется. Сначала проверьте файл на устройстве.
files-done = отправлен
files-failed = не отправлен
files-canceled = отменён
files-unknown = состояние неизвестно
files-cancel = Отменить
files-retry = Повторить
files-progress = { $done } из { $size }
files-speed = { $speed }/с

# Receiving
files-problem-line = С полученными файлами проблема: { $reason }
files-folder = Папка
files-folder-other = Другая папка
files-folder-default = Обычная папка
files-folder-unknown = неизвестна
files-folder-change = Изменить…
files-folder-own = Вернуть обычную
files-folder-open = Открыть папку
files-waiting = { $count ->
        [one] Получен { $count } файл, но его ещё нет в папке. Он не пропадёт, TailSocks попробует снова.
        [few] Получено { $count } файла, но их ещё нет в папке. Они не пропадут, TailSocks попробует снова.
       *[other] Получено { $count } файлов, но их ещё нет в папке. Они не пропадут, TailSocks попробует снова.
    }
files-problem = С полученными файлами что-то не так. Те, что уже пришли, не пропадут.
files-from = от { $name }
files-stalled = данные не приходят
files-none = Файлов пока не приходило
files-not-received = не получен
files-saved-as = сохранён как { $name }
files-open = Открыть
files-show = Показать в папке
files-moved = Файла больше нет на месте: { $path }
files-no-folder-yet = Такой папки нет. Обычная папка появится с первым файлом.

# Sizes and times
files-size-b = { $n } Б
files-size-kb = { $n } КБ
files-size-mb = { $n } МБ
files-size-gb = { $n } ГБ
files-ago-now = только что
files-ago-minutes = { $n } мин назад
files-ago-hours = { $n } ч назад
files-ago-days = { $n ->
        [one] { $n } день назад
        [few] { $n } дня назад
       *[other] { $n } дней назад
    }
files-settings-taildrop = Настройки Taildrop
files-settings-drive = Настройки Taildrive

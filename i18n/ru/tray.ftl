# Messages start with "tray-".
tray-show = Открыть TailSocks
tray-tooltip = TailSocks: подключено { $connected } из { $total }{ $problems ->
        [0] { "" }
       *[other] , с ошибками: { $problems }
    }
tray-tooltip-link = TailSocks: { $state }
tray-link-version = Фоновая программа другой версии
tray-link-failed = Фоновая программа не работает
tray-account = { $name }: { $state }
tray-state-off = выключен
tray-state-starting = запускается
tray-state-waiting = не работает, пробует снова
tray-state-failed = не работает
tray-state-connected = подключён
tray-state-connecting = подключается
tray-state-disconnected = отключён
tray-state-login = нужно войти
tray-state-approval = ждёт одобрения администратора сети
tray-state-other = состояние: { $state }
tray-state-problem = { $state }, есть ошибка
tray-turn-on = Включить
tray-turn-off = Выключить
tray-connect = Подключить
tray-disconnect = Отключить
tray-login = Войти…
tray-exit = Exit node: { $name }
tray-exit-none = нет
tray-exit-unknown = недоступен
tray-exit-offline = { $name } (не в сети)
tray-exit-all = Все exit nodes…
tray-quit = Выйти, аккаунты продолжат работать
tray-stop-all = Остановить все аккаунты и выйти
tray-stopping = Аккаунты останавливаются…
tray-error-account = { $name }: не удалось выполнить действие из меню в трее.
tray-error-stop = Не удалось остановить все аккаунты, поэтому TailSocks не закрыт.
tray-error-update = Не удалось обновить значок в трее: он может показывать старое состояние.

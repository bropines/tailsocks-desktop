# Messages start with "accounts-".

accounts-several = Все аккаунты могут быть подключены одновременно.
accounts-buttons = «Отключить» отключает от tailnet, но прокси продолжает работать. «Остановить» выключает и прокси, а входить заново потом не придётся.
accounts-choose = Показывать на других страницах
accounts-chosen = Показан на других страницах
accounts-choose-exit = Выбрать exit node
accounts-settings = Настройки аккаунта
accounts-more = Другие действия: { $name }
accounts-failed = Не удалось выполнить действие с аккаунтом

accounts-state-stopped = Остановлен
accounts-state-starting = Запускается…
accounts-state-waiting = Произошёл сбой. Скоро аккаунт запустится снова.
accounts-state-failed = Не работает и сам больше не запустится
accounts-state-no-state = Ждёт ответа управляющего сервера. Если ожидание затянулось, войдите заново.
accounts-state-needs-login = Нужно войти
accounts-state-needs-approval = Ждёт, пока администратор tailnet одобрит это устройство
accounts-state-disconnected = Отключён
accounts-state-connecting = Подключается…
accounts-state-connected = Подключён
accounts-state-other-user = Занят другим пользователем этого компьютера
accounts-state-unknown = Неизвестное состояние: { $state }
accounts-last-known = Последнее известное состояние: { $state }

accounts-start = Запустить
accounts-start-hint = Запускает аккаунт и его прокси
accounts-stop = Остановить
accounts-stop-hint = Останавливает аккаунт и его прокси. Входить заново не придётся.
accounts-connect = Подключить
accounts-connect-hint = Подключает к tailnet
accounts-disconnect = Отключить
accounts-disconnect-hint = Отключает от tailnet. Прокси продолжит работать, но tailnet через него будет недоступен.

accounts-direct = До входа программы подключаются напрямую
accounts-login-direct = Вход не выполнен. Пока это так, программы с прокси этого аккаунта подключаются напрямую, без Tailscale. Чтобы этого не было, остановите аккаунт.
accounts-login = Войти
accounts-login-hint = Запрашивает ссылку для входа через браузер
accounts-login-sent = Ждём ответа управляющего сервера…
accounts-open-browser = Открыть в браузере
accounts-new-link = Получить новую ссылку
accounts-new-link-title = Получить новую ссылку для «{ $name }»?
accounts-new-link-text = Текущий вход прервётся, и нынешняя ссылка может перестать работать.
accounts-with-key = Войти по ключу (auth key)
accounts-key-hint = TailSocks использует ключ один раз и не сохраняет его.

accounts-socks = SOCKS5
accounts-http = HTTP
accounts-copy = Копировать
accounts-copied = Скопировано
accounts-close = Закрыть
accounts-cancel = Отмена

accounts-add = Добавить аккаунт
accounts-new = Новый аккаунт
accounts-name = Название
accounts-own-server = Свой, например Headscale
accounts-server-address = Адрес управляющего сервера (http:// или https://)
accounts-more-options = Дополнительно
accounts-with-proxy = Выбран прокси для управляющего сервера
accounts-add-start = Добавить и запустить
accounts-unclear-answer = Неизвестно, добавлен ли аккаунт. Не удалось прочитать ответ:

accounts-remove = Удалить…
accounts-remove-title = Удалить «{ $name }»?
accounts-remove-keys = Ключи аккаунта будут удалены с этого компьютера. Отменить это нельзя: чтобы снова пользоваться аккаунтом здесь, придётся добавить его и войти как с нового устройства.
accounts-remove-device = Это устройство останется в tailnet, пока вы не удалите его там, например в панели управления сервера.
accounts-remove-stop-first = Удалить можно только остановленный аккаунт. Сначала остановите его.
accounts-remove-now = Удалить

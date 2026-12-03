# Админ-консоль: что ждёт внимания, журналы и сервисы tailnet
apages-span = { $count } { $unit ->
    [minutes] мин
    [hours] ч
   *[days] д
}
apages-read = Прочитать

apages-attention = Внимание
apages-attention-read = Прочитать всё
apages-attention-line = Устройства, пользователи и ключи
apages-attention-info = Пока вы не обновите страницу, она использует только уже прочитанные списки. Если списку больше 15 минут, она по нему ничего не утверждает. Ключи и входы видны за 7 дней до окончания срока и ещё 7 дней после.
apages-not-all = Известно не всё, так что ждать может и что-то ещё.
apages-nothing = Вас ничего не ждёт
apages-parts = На чём это основано
apages-known = Известно

admin-part-devices = Устройства
admin-part-users = Пользователи
admin-part-keys = Ключи
admin-part-credential = Токен или ключ этого профиля
admin-part-server-keys = API-ключи сервера

admin-unsure-missing = Ещё не прочитано
admin-unsure-old = Данные устарели, и что ждёт сейчас, неизвестно
admin-unsure-partial = В этом списке не хватает записей
admin-unsure-failed = В последний раз прочитать не удалось
admin-unsure-approval = О некоторых записях неизвестно, одобрены ли они
admin-unsure-routes = Маршруты некоторых устройств неизвестны
admin-unsure-server = Этот сервер никогда не сообщает всего этого
admin-unsure-own-key = Неизвестно, какой ключ использует этот профиль
admin-unsure-expiry = Сервер не сообщает, когда истечёт ключ

admin-wait-device-approval = Устройство ждёт одобрения
admin-wait-user-approval = Пользователь ждёт одобрения
admin-wait-credential-refused = Сервер не принимает токен или ключ этого профиля. Введите новый
admin-wait-credential-expiry = Токен или ключ этого профиля
admin-wait-server-key-expiry = API-ключ сервера
admin-wait-device-expiry = Вход устройства
admin-wait-key-expiry = Ключ входа
admin-wait-lock-error = Это устройство заблокировал Tailnet Lock
admin-wait-copied = Ключ этого устройства используют несколько компьютеров
admin-wait-routes = Маршруты ждут одобрения
admin-wait-update = Есть версия новее

apages-logs = Журналы
apages-audit = Изменения
apages-flows = Соединения
apages-log-period = Период
apages-log-read = Прочитать журнал
apages-log-info = TailSocks читает журнал только по нажатию и не сохраняет его на диск. Показываются до 1000 записей за раз, сначала новые. Можно ли прочитать журнал, зависит от тарифа Tailscale и прав токена. Журнал соединений должен быть включён в настройках tailnet. У адресов виден только сервер, а ключи и пароли скрыты.
apages-log-range = Прочитано: от «{ $from }» до «{ $until }»
apages-log-rest = Прочитана только часть периода.
apages-log-older = Более старые записи
apages-log-other = Этот журнал прочитан с другими фильтрами.
apages-log-actor = Кто
apages-log-actor-info = Часть логина или имени либо ID.
apages-log-target = Что изменено
apages-log-target-info = Часть имени или ID.
apages-log-event = Событие
apages-log-event-info = Например, NODE.UPDATE или NODE.UPDATE.MACHINE_NAME.
apages-log-time = Время
apages-log-property = Свойство
apages-log-origin = Где сделано
apages-log-details = Подробности
apages-log-changes = Что изменилось
apages-audit-empty = За это время ничего не меняли
apages-flows-empty = За это время соединений не было
apages-flows-none = Записей нет, но это не значит, что трафика не было.
apages-flows-off = Журнал соединений в Tailscale сейчас выключен. Записи остались с тех пор, когда он был включён.
apages-flows-unknown = Неизвестно, включён ли журнал соединений в Tailscale.
apages-flow-from = Откуда
apages-flow-to = Куда
apages-flow-device = Устройство
apages-flow-kind = Путь
apages-flow-protocol = Протокол
apages-flow-traffic = Отправлено и получено

admin-flow-virtual = Внутри tailnet
admin-flow-subnet = Маршрутизатор подсети
admin-flow-exit = Exit-нода
admin-flow-physical = Зашифрованные пакеты

admin-action-login = Вход
admin-action-logout = Выход
admin-action-create = Создание
admin-action-update = Изменение
admin-action-delete = Удаление
admin-action-cancel = Отмена
admin-action-revoke = Отзыв
admin-action-approve = Одобрение
admin-action-suspend = Приостановка
admin-action-restore = Восстановление
admin-action-enable = Включение
admin-action-disable = Выключение
admin-action-accept = Принятие
admin-action-expired = Срок истёк
admin-action-verify = Проверка
admin-action-invite = Приглашение
admin-action-join = Присоединение
admin-action-leave = Уход
admin-action-resend = Повторная отправка

admin-target-tailnet = Tailnet
admin-target-user = Пользователь
admin-target-group = Группа
admin-target-node = Устройство
admin-target-api-key = Ключ
admin-target-invite = Приглашение
admin-target-share = Общее устройство
admin-target-billing = Оплата
admin-target-admin-console = Админ-консоль
admin-target-webhook-endpoint = Вебхук
admin-target-failed-request = Неудачный запрос

admin-actor-user = пользователь
admin-actor-node = устройство
admin-actor-oauth-client = OAuth-клиент
admin-actor-automated-worker = автоматически
admin-actor-logstream = отправка журналов
admin-actor-scim = SCIM

admin-origin-admin-console = Админ-консоль
admin-origin-config-api = API
admin-origin-control = Управляющий сервер
admin-origin-identity-provider = Сервис входа
admin-origin-node = Устройство
admin-origin-support-request = Обращение в поддержку

admin-property-acl = Политика доступа
admin-property-acl-tags = Теги
admin-property-address = Адрес
admin-property-allowed-ips = Маршруты
admin-property-auto-approved-routes = Автоматически одобряемые маршруты
admin-property-attributes = Атрибуты
admin-property-dns-config = DNS
admin-property-email = Почта
admin-property-exit-node = Exit-нода
admin-property-feature = Функция
admin-property-file-sharing = Taildrop
admin-property-https = HTTPS
admin-property-key-expiry = Срок ключа
admin-property-key-expiry-time = Срок ключа
admin-property-magic-dns = MagicDNS
admin-property-machine-approval-needed = Одобрение устройств
admin-property-machine-auth-needed = Одобрение устройств
admin-property-user-approval-required = Одобрение пользователей
admin-property-machine-name = Имя
admin-property-max-key-duration = Срок действия ключей
admin-property-network-flow-logging = Журнал соединений
admin-property-node-share = Общее устройство
admin-property-tailnet-invite = Приглашение
admin-property-posture-integration = Проверки устройств
admin-property-user-role = Роль
admin-property-subscribed-events = События вебхука
admin-property-secret = Секрет
admin-property-tka = Tailnet Lock

apages-users-all = Все
apages-ipv4 = Адрес IPv4
apages-ipv4-info = Свободный адрес из 100.64.0.0/10. Некоторые из них Tailscale оставляет себе.
apages-reset-name = Сбросить имя
apages-reset-name-info = Имя снова будет меняться вслед за именем самого устройства.
admin-do-device-ipv4 = Изменить адрес IPv4 устройства
admin-do-device-reset-name = Сбросить имя устройства
admin-effect-device-ipv4 = Соединения с этим устройством прервутся. Оно будет доступно только по новому адресу, и правила политики доступа со старым адресом перестанут к нему относиться. Некоторые программы ещё какое-то время могут использовать старый адрес.
admin-effect-device-reset-name = Устройство снова получит имя, составленное из его собственного. Если такое уже есть у другого устройства, Tailscale добавит номер. Ссылки и настройки со старым именем перестанут работать.

apages-services = Сервисы
apages-svc-width = tcp:60000-65535 +99
apages-svc-new = Новый сервис
apages-svc-new-info = У сервиса есть своё имя и адрес в tailnet, а обслуживать его могут одно или несколько устройств. Кому он доступен, решает политика доступа. Чтобы его обслуживал этот компьютер, откройте страницу общего доступа к сервисам.
apages-svc-name = Имя
apages-svc-name-info = Строчные латинские буквы, цифры и дефис. «web» превратится в «svc:web».
apages-svc-ports = Порты
apages-svc-ports-info = Перечислите через запятую, например 443 или tcp:8000-8010. С do-not-validate устройства могут обслуживать любой порт.
apages-svc-tags-info = Перечислите через запятую. Эти теги можно использовать в правилах политики доступа.
apages-svc-display = Отображаемое имя
apages-svc-display-info = До 64 символов. Можно не указывать.
apages-svc-comment = Комментарий
apages-svc-comment-info = До 200 символов. Можно не указывать.
apages-svc-ip = Адрес IPv4
apages-svc-ip-info = Оставьте поле пустым, и адрес выберет Tailscale. Потом изменить его здесь нельзя.
apages-svc-ips = Адреса
apages-svc-hosts = Устройства, которые предлагают сервис
apages-svc-no-hosts = Этот сервис не предлагает ни одно устройство.
apages-svc-approved = Одобрено
apages-svc-approve = Одобрить
apages-svc-unapprove = Отозвать
apages-svc-rename = Имя сервиса
apages-svc-rename-info = Старое имя сразу перестанет работать у всех.
apages-svc-delete = Удалить сервис
apages-svc-delete-info = Он станет недоступен для всех.

admin-do-service-create = Создать сервис
admin-do-service-edit = Изменить сервис
admin-do-service-rename = Переименовать сервис
admin-do-service-delete = Удалить сервис
admin-do-service-approve = Одобрить устройство для сервиса
admin-do-service-unapprove = Отозвать одобрение устройства для сервиса

admin-effect-service-create = У сервиса появятся своё имя и адрес в tailnet. Когда его начнёт обслуживать какое-нибудь устройство, политика доступа решит, кому он доступен.
admin-effect-service-edit = Это касается всех устройств, которые его обслуживают. Если порты изменятся, эти устройства должны обслуживать новые. Правила политики доступа с его тегами могут начать действовать иначе.
admin-effect-service-rename = Старое имя сразу перестанет работать у всех. Придётся изменить и устройства, которые обслуживают сервис, и правила политики доступа со старым именем.
admin-effect-service-delete = Его имя и адрес перестанут работать у всех. Отменить это нельзя, а у нового сервиса может быть другой адрес.
admin-effect-service-approve = Это устройство сможет получать трафик всех, кому доступен сервис.
admin-effect-service-unapprove = Это устройство больше не будет получать трафик сервиса.

admin-warn-any-port = Его устройства смогут обслуживать любые порты, а не только перечисленные.
admin-warn-hosts = Для него одобрено устройств (или могло быть одобрено): { $count }
admin-warn-hosts-unsure = Неизвестно, какие устройства его обслуживают.
admin-warn-last-host = Это его единственное одобренное устройство. Сервисом не сможет пользоваться никто.

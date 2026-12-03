# Messages start with "device-". They are about more details of a device, its
# QR codes, and whose an address is.

# Details
device-ago = { $count } { $unit ->
    [minutes] мин
    [hours] ч
   *[days] дн.
} назад
device-group-can = Возможности
device-relay = Основной relay
device-relay-hint = Регион, relay которого устройство использует по умолчанию. Что используется на самом деле, показано в строке «Соединение сейчас».
device-handshake = Последний handshake
device-write = Последняя отправка
device-routes = Подсети
device-peer-api = PeerAPI
device-peer-api-hint = Через него устройства общаются между собой, например для Taildrop.
device-services = Сервисы
device-services-hint = Порты TCP, на которых может быть веб-страница. О портах и названиях программ сообщает само устройство, и собирают их не во всех сетях. Порт может быть закрыт для вас.
device-user = Пользователь
device-created = Добавлено
device-node-key = Открытый ключ
device-taildrop = Taildrop
device-taildrop-yes = может принимать файлы
device-ssh = Tailscale SSH
device-ssh-yes = работает
device-ssh-hint = Так сообщает само устройство. Можно ли вам подключиться, зависит от правил сети.
device-capabilities = Права от сервера
device-capabilities-hint = Названия прав, которые управляющий сервер дал этому устройству.
device-grants = Доступ к этому компьютеру
device-grants-hint = Названия того, что правила сети разрешают другому устройству на этом компьютере, например в его программах. Какие порты ему открыты, здесь не указано.

# QR codes
device-qr = QR-код
device-qr-service = Сервис на порту { $port }
device-qr-where = Работает только там, где это устройство доступно через сеть Tailscale
device-qr-too-long = Текст слишком длинный для QR-кода. Скопируйте его.
device-qr-show = Показать
device-qr-hint = Для камеры другого устройства. Код создаётся здесь, в нём только этот адрес.
device-qr-internet = Этот адрес может открыть кто угодно в интернете
device-qr-tailnet = Адрес откроют устройства tailnet, если её правила это разрешают

# Whose an address is
device-who = Чей это адрес?
device-who-address = Адрес
device-who-address-hint = IP-адрес или, для соединения, адрес с портом, например 127.0.0.1:50123 или [fd7a::1]:443. Соединения из сети Tailscale программа на этом компьютере видит как 127.0.0.1 с портом. Пока такое соединение открыто, здесь можно найти его устройство.
device-who-result = Устройство
device-who-ask = Найти
device-who-found = Найдено
device-who-nobody = Устройство не найдено
device-who-open = Открыть устройство

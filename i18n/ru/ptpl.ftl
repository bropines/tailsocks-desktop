# Messages start with "ptpl-". They are about the templates of the policy. Their own texts come from the layer.
ptpl-title = Шаблоны
ptpl-intro = Шаблон только добавляет в ваш текст. Потом проверьте изменения и сохраните их как обычно.
ptpl-added = Добавлено в ваш текст. Он ещё не сохранён.
ptpl-back = Все шаблоны
ptpl-missing = В этой версии фоновой программы нет этого шаблона
ptpl-unusable = Шаблонов, которые не подходят для Headscale: { $count }
ptpl-partial = Headscale умеет только часть этого
ptpl-partial-line = Посмотрите, чего не хватает
ptpl-required = Обязательно
ptpl-optional = Необязательно
ptpl-add-value = Добавить
ptpl-remove = Убрать
ptpl-plan = Показать, что добавится
ptpl-planning = Считаем…
ptpl-noted = Уже есть в тексте
ptpl-broad = Под это подходит слишком много устройств: { $names }
ptpl-kept = Уже есть в тексте: { $count }
ptpl-existing = в тексте { $value }
ptpl-add-info = Это меняет только ваш текст. Ничего не отправляется и не сохраняется.
ptpl-add = Добавить в мой текст

ptpl-category-access = Доступ
ptpl-category-baseline = Основное
ptpl-category-dns = DNS
ptpl-category-exit-nodes = Выходные узлы
ptpl-category-funnel = Funnel
ptpl-category-guests = Гости
ptpl-category-k8s = Kubernetes
ptpl-category-relays = Peer relays
ptpl-category-remote-management = Удалённое управление
ptpl-category-ssh = SSH
ptpl-category-subnets = Подсети
ptpl-category-taildrive = Taildrive

ptpl-problem-missing = не хватает значения
ptpl-problem-bad-value = это значение не подходит
ptpl-problem-self-without-owner = для «своих устройств» нужны люди, а у устройств с тегами нет владельца
ptpl-problem-not-on-headscale = в Headscale этого нет
ptpl-problem-conflict = у этого имени уже другой адрес
ptpl-problem-unwritable = в этот текст добавить нельзя
ptpl-problem-unreadable = Сначала исправьте текст: сейчас это не политика
ptpl-problem-nothing-to-add = Добавлять нечего
ptpl-problem-empty = пустое значение
ptpl-problem-not-allowed-here = здесь нельзя
ptpl-problem-undefined = в тексте этого пока нет
ptpl-problem-bad-ports = неверные порты
ptpl-problem-needs-one-port = нужен ровно один порт
ptpl-problem-unknown-form = неизвестный вид значения
ptpl-problem-unknown-autogroup = неизвестная автогруппа, возможно новая

ptpl-relay-cannot-relay = телефоны и ТВ не могут быть ретрансляторами
ptpl-relay-too-old = нужен Tailscale 1.86 или новее
ptpl-relay-shared = из другого tailnet

ptpl-here = На этом компьютере
ptpl-here-tailsocks-remote = С ним можно управлять телефонами и ТВ, а также этим компьютером
ptpl-here-tailsocks-remote-info = Шаблон открывает TCP-порт 28115 управляемых устройств. На них должно быть включено удалённое управление, и с каждым нужно сопряжение. Этим компьютером можно управлять, только если это включено для аккаунта в настройках.

ptpl-download = Скачать новые шаблоны
ptpl-download-info = Только по вашему щелчку: шаблоны берутся с { $url } через собственное подключение этого профиля (его аккаунт или прокси). Это только данные: ничего в них не запускается, а любой текст, который они составят, вам покажут на проверку до сохранения. Если скачать не вышло, встроенные шаблоны работают как прежде.
ptpl-downloading = Скачиваю…
ptpl-download-failed = Не скачано: { $error }
ptpl-download-when = Скачано { $ago }, используется: { $count }
ptpl-download-done = Скачано. Новых: { $added }, новее встроенных: { $newer }
ptpl-download-not-kept = Работает, пока программа не закрыта, но сохранить не удалось: { $error }
ptpl-download-skipped = Не используется: { $file }. { $reason }
ptpl-downloaded = Скачан, версия { $version }

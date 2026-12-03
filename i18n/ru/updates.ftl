# Messages start with "updates-".
updates-title = Новые версии
updates-on-launch = Проверять новые версии при запуске
updates-on-launch-not-here-short = Не в этом TailSocks, только кнопкой
updates-on-launch-not-here = Этот TailSocks не проверяет версии при запуске: у него своя папка данных, он не смог при запуске прочитать свои настройки или уже работал другой. Проверить кнопкой можно всегда.
updates-kill-switch-short = Только кнопкой: включён kill switch
updates-kill-switch = Пока хотя бы у одного аккаунта включён kill switch, TailSocks не проверяет версии при запуске: запрос пошёл бы мимо exit node. Запрос уйдёт, только если нажать кнопку.
updates-betas = Бета-версии
updates-betas-hint = Альфы и беты — сборки следующей версии, которые выходят раньше релиза, чтобы их проверили. Что-то в них может не работать. Чтобы вернуться, выключите это и установите следующий стабильный релиз, когда он выйдет.
updates-privacy = TailSocks спрашивает GitHub (api.github.com). GitHub при этом видит IP-адрес этого компьютера или прокси, если он есть. Запрос не идёт через exit node аккаунта, если только это не прокси самого аккаунта. Ничего не скачивается и не устанавливается.
updates-route = Путь к GitHub
updates-route-hint = Автоматически: переменные прокси, с которыми запущен TailSocks, затем прокси системы (macOS, Windows, GNOME), если его удаётся прочитать. Скрипт прокси (PAC) не поддерживается. Путь, который не работает, никогда не заменяется прямым запросом.
updates-route-direct = Без прокси
updates-route-proxy = Через прокси { $proxy }
updates-route-bad = Путь к GitHub нельзя использовать, запроса не будет: { $reason }
updates-route-used = Сейчас используется
updates-route-proxy-env = Через прокси { $proxy } (из переменных)
updates-route-proxy-system = Через прокси { $proxy } (из системы)
updates-route-proxy-account = Через прокси { $proxy } (аккаунта)
updates-route-proxy-custom = Через прокси { $proxy } (ваш адрес)
updates-route-system-none = В системе нет прокси для GitHub: без прокси
updates-way-auto = Автоматически
updates-way-system = Прокси системы
updates-way-account = Через аккаунт
updates-way-direct = Без прокси
updates-way-custom = Свой адрес
updates-route-account = Аккаунт
updates-route-account-hint = Используется HTTP-порт этого аккаунта. Аккаунт должен быть включён, а у его прокси не должно быть пароля.
updates-route-no-accounts = Нет аккаунтов
updates-route-address = Адрес
updates-route-address-hint = http://, https://, socks5:// или socks5h:// с хостом и портом, например socks5h://127.0.0.1:1080.
updates-route-unknown = Неизвестно, используется ли прокси: { $reason }
updates-check = Проверить сейчас
updates-checking = Спрашиваем GitHub…
updates-new = Новая версия: { $version }
updates-new-beta = Новая бета-версия: { $version }
updates-current = Более нового релиза нет.
updates-current-betas = Более нового релиза или беты нет.
# GitHub отвечает так же, если вообще не показывает репозиторий.
updates-none = На GitHub не видно релизов TailSocks.
updates-none-stable = На GitHub не видно стабильных релизов TailSocks.
updates-limited = GitHub пока не отвечает на запросы с этого адреса: их было слишком много. Попробуйте позже.
updates-limited-until = { $minutes ->
        [one] GitHub пока не отвечает на запросы с этого адреса: их было слишком много. Попробуйте через { $minutes } минуту.
        [few] GitHub пока не отвечает на запросы с этого адреса: их было слишком много. Попробуйте через { $minutes } минуты.
       *[many] GitHub пока не отвечает на запросы с этого адреса: их было слишком много. Попробуйте через { $minutes } минут.
    }
updates-refused = GitHub ответил не так, как ожидалось, поэтому неизвестно, есть ли новая версия. Код ответа: { $status }.
updates-broken = Ответ GitHub не удалось понять, поэтому неизвестно, есть ли новая версия.
updates-failed = Не удалось связаться с GitHub, поэтому неизвестно, есть ли новая версия.
updates-unknown = Проверка не удалась, поэтому неизвестно, есть ли новая версия.
updates-unknown-short = Неизвестно, есть ли новая
updates-details = Что нового
updates-release = О новой версии
updates-later = Позже
updates-no-notes = У этого релиза нет описания.
updates-page-hint = Страница релиза откроется в браузере. Скачайте и установите новую версию оттуда сами.
updates-page = Открыть страницу
updates-skip = Пропустить эту версию
updates-close = Закрыть
updates-skipped = Эта версия не предлагается при запуске
updates-unskip = Снова предлагать
updates-stop-line = Сделайте это перед заменой файлов программы
updates-stop = Остановить и выйти
updates-stop-hint = Если просто выйти, аккаунты и фоновая программа продолжат работать, и старые файлы останутся заняты. Эта кнопка останавливает всё. Потом замените файлы и запустите новую версию: аккаунты, которые вы сами не выключали, включатся снова.
updates-stop-offline = Без связи с фоновой программой ничего остановить нельзя, а аккаунты могут ещё работать. Сначала восстановите связь.

# Messages start with "networks-", and the title is "networks".

networks = Сети в обход kill switch
networks-hint = Когда kill switch включён, другие VPN, например NetBird, и локальная сеть могут быть недоступны через прокси этого аккаунта. Подключения к сетям, которые вы разрешите здесь, идут напрямую, мимо exit node, даже когда он работает. Само ничего не разрешается.
networks-off-hint = Если VPN, которому принадлежит сеть, выключен, подключения к её адресам пойдут в обычную сеть. Там эти адреса могут быть у кого-то другого.
networks-first-hint = Адреса устройств tailnet и подсети, которыми пользуется этот аккаунт, всегда идут в tailnet. Пока аккаунт их не знает, ничего не разрешено.
networks-dns-hint = DNS-сервер из разрешённой сети тоже запрашивается напрямую, но не через HTTPS. Пока выбран exit node, он получает только публичные имена и те, которые сам tailnet направляет на него.
networks-allowed = Разрешённые сети
networks-none = Сетей нет
networks-count = В обход kill switch: { $count }
networks-remove = Убрать
networks-allow = Разрешить

networks-found = Сети других VPN
networks-search = Поиск сетей
networks-search-hint = VPN, которые выглядят как Ethernet, публичные сети и отдельные адреса не ищутся. Найденное само не разрешается.
networks-found-none = Других сетей не найдено
networks-found-error = Найдены не все: { $reason }
networks-not-connected = Неизвестно: нет связи
networks-unclear = Не удалось прочитать сети из ответа.
networks-again = Искать снова
networks-program = { $program }, интерфейс { $interface }. Программа определена предположительно: по интерфейсу и запущенным программам.
networks-interface = Интерфейс { $interface }.

# Each warning in a few words, and as a whole
networks-tailnet-short = есть адреса tailnet
networks-tailnet = В ней есть адреса tailnet. Они по-прежнему идут в tailnet, а не в другую сеть: { $what }
networks-tailnet-unknown-short = адреса tailnet: неизвестно
networks-tailnet-unknown = Неизвестно, есть ли в ней адреса tailnet.
networks-public-short = есть адреса в интернете
networks-public = В ней есть адреса в интернете. Их владельцы увидят адрес этого компьютера, а не exit node.
networks-dns-short = есть DNS-серверы аккаунта
networks-dns = В ней есть DNS-серверы этого аккаунта: { $servers }. Если аккаунт к ним обратится, они и сеть по пути смогут увидеть имена и адрес этого компьютера.
networks-cgnat-short = Уже разрешён весь диапазон 100.64.0.0/10
networks-cgnat = В разделе «Защита» уже разрешён весь диапазон 100.64.0.0/10, кроме tailnet. Чтобы разрешить только отдельные сети, выключите это.

networks-add = Другая сеть
networks-add-hint = Например, домашняя: 192.168.1.0/24

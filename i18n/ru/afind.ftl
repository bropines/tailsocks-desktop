# Messages start with "afind-". They are about the filters of the devices in the admin console.
afind-filter = { $name }: { $count }
afind-count = Показано: { $shown } из { $count }
afind-clear = Сбросить фильтры
afind-owner-all = Все владельцы
afind-tag-all = С тегами и без
afind-offline-title = Сколько не в сети
afind-offline-all = В сети и нет
afind-offline =
    { $count ->
        [one] Не в сети больше { $count } дня
        [few] Не в сети больше { $count } дней
        [many] Не в сети больше { $count } дней
       *[other] Не в сети больше { $count } дня
    }

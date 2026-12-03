# Messages start with "guard-". Kill switch рядом с недоступным exit node.

guard-title = Прямые подключения
guard-line = Разрешены: exit node недоступен
guard-info = Выбранный exit node недоступен, а kill switch выключен, поэтому программы с прокси этого аккаунта могут подключаться напрямую. Когда kill switch включён, им отказывают, пока exit node не заработает.
guard-turn-on = Включить kill switch
guard-question = Включить kill switch для «{ $name }»?
guard-confirm = Включить
guard-blocks = Подключения и запросы имён через прокси этого аккаунта будут отклоняться, пока нет пути через exit node: до его возвращения или до выбора другого.
guard-direct = Напрямую, пока не вернётся
guard-direct-line = Сейчас без exit node, а когда узел вернётся, снова он
guard-direct-info = Программы с прокси этого аккаунта будут подключаться напрямую, с адресом этого компьютера. Когда exit node вернётся, TailSocks сам выберет его снова. Ваш собственный выбор exit node или остановка аккаунта заканчивают ожидание. Только при выключенном kill switch.
guard-direct-go = Напрямую
guard-waiting = Напрямую, пока не вернётся { $name }
guard-waiting-line = Напрямую: ждём exit node
guard-waiting-auto = Напрямую сам: ждём exit node
guard-waiting-ending = Выбираем exit node снова
guard-waiting-info = Exit node не выбран, поэтому программы с прокси этого аккаунта подключаются напрямую. TailSocks сам выберет этот узел снова, как только он вернётся, или сразу, если вы включите kill switch или остановите аккаунт.
guard-return = Выбрать снова сейчас

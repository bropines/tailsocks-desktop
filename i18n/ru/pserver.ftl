# Messages start with "pserver-". They are about what the server says about this computer's access, before and after a policy is saved.
pserver-title = Что сервер говорит об этом компьютере
pserver-info = Для сравнения доступа отправится и вся текущая политика.
pserver-info-who = Если этот компьютер есть в tailnet, отправятся и логин его пользователя, и его адрес с портами 22 и 443.
pserver-info-headscale = Headscale не может сказать, кому доступен этот компьютер. Мы его об этом не спрашиваем, поэтому это останется неизвестным.
pserver-not-asked = Сервер не спрашивали, кому доступен этот компьютер, поэтому это неизвестно.
pserver-not = Это только ответ сервера об этом компьютере. Другие устройства, другие входящие порты и Tailscale SSH не проверяются.

pserver-before-lost = По ответу сервера, часть разрешённого сейчас доступа пропадёт
pserver-before-unknown = Неизвестно, пропадёт ли какой-то доступ
pserver-before-wider = По ответу сервера, будет разрешено больше, чем сейчас
pserver-before-same = Ответы сервера на эти вопросы не изменятся
pserver-before-absent = Этого компьютера нет в этом tailnet, поэтому спрашивать было не о чем

pserver-ask-user = Что доступно { $name }
pserver-ask-port = Кому доступен { $name }
pserver-nobody = этот компьютер
pserver-is-lost = часть доступа пропадает
pserver-is-unknown = неизвестно
pserver-is-wider = доступа больше
pserver-is-same = разницы нет
pserver-rewritten = Правила записаны иначе, но означают то же самое.

pserver-lost = Пропадёт: { $what }
pserver-gained = Появится: { $what }
pserver-less = Ожидалось, но этого нет: { $what }
pserver-extra = Не ожидалось, но есть: { $what }
pserver-device = { $name }, порты { $ports }
pserver-device-both = { $name }, порты { $ports } (для портов { $both } разницы нет)
pserver-wildcard = «*» для портов { $ports }. Сюда входят и сети за маршрутизаторами, и интернет.
pserver-word = { $word } (TailSocks не знает, какие это устройства)
pserver-more = ещё записей, которых нет в списке: { $count }

pserver-why-devices = Прочитаны не все устройства, поэтому неизвестно, какое из них — этот компьютер
pserver-why-account = Неизвестно, какое устройство у этого аккаунта
pserver-why-unsupported = Headscale не может на это ответить. Для этого ничего не отправлено.
pserver-why-way = Неизвестно, каким путём вопросы попали бы на сервер. Для них ничего не отправлено.
pserver-why-limit = Вопросов слишком много. Столько не задано
pserver-why-version = На сервере уже другая политика, поэтому мы его не спрашивали
pserver-why-changed = Этот компьютер или путь к серверу изменились или неизвестны, поэтому мы не спрашивали сервер
pserver-why-no-save = Сравнить не с чем: об этом сохранении больше ничего не известно, или его уже проверили
pserver-why-before = До сохранения были известны не все ответы, поэтому для части из них сравнить не с чем

pserver-after-title = Проверка после сохранения
pserver-after-info = Политика сохранена. Эта проверка ничего не сохраняет ещё раз и не отменяет.
pserver-asking = Спрашиваем сервер об этом компьютере…
pserver-after-lost = По ответу сервера, часть ожидаемого доступа не разрешена
pserver-after-unknown = Неизвестно, такой ли доступ, как ожидалось
pserver-after-wider = По ответу сервера, разрешено больше, чем ожидалось
pserver-after-same = Ответы сервера на эти вопросы совпали с ожидаемыми
pserver-after-absent = Этого компьютера нет в этом tailnet, поэтому спрашивать было не о чем
pserver-outdated = После этой проверки что-то изменилось, поэтому её результат уже не подходит. Неизвестно, такой ли доступ, как ожидалось.

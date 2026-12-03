# Общий план тестов

Сначала пишем код, потом один раз проверяем всё вместе ([CLAUDE.md](../CLAUDE.md), «Write first, test later»).
Одна тяжёлая задача за раз: `nice -n 10`, `GOFLAGS=-p=2`, `cargo -j 2`. Нагрузку смотреть в `sysctl -n vm.loadavg`. Всё, что ниже,
**NOT CHECKED**, пока не записан результат.

## 1. Сборка и схема
1. Убедиться, что все ветки агентов объединены и `scripts/prepare-tree.sh` проходит.
2. `TAILSOCKS_ANDROID=/path/to/tailsocks scripts/build-daemon.sh`, затем `scripts/build-layer.sh`.
3. `(cd go && go vet ./...)` для darwin, windows и linux, `cargo clippy` для трёх систем.
4. `(cd go && go test -count=1 ./internal/protocol -update)`. Схему объединяли по структуре, а поля
   агента T в неё ещё не внесены. Посмотреть разницу: порядок и форматирование могут измениться, поля и запросы — только
   добавиться, убрать ничего нельзя. Затем тот же тест без `-update` и `same_as_go` в Rust.

## 2. Сначала то, в чём сомневаемся
| Что | Как проверить | Что считаем успехом |
|---|---|---|
| Вход после неудачного выхода. Исправление найдено только по коду (`6da7bd0`) | `TestLogoutAndAuthKey` 10 раз с исправлением и 10 без него | с исправлением ни одного сбоя. Если без него сбоев тоже нет, причина **не доказана** |
| Лишний запрос к запасному DNS на Windows (возможная ошибка приватности) | новый `TestDNSRescue` по нескольку раз на macOS и в ВМ Windows: без DNS-сервера и с сервером, который не отвечает | ни одного имени, кроме `site.invalid.` |
| Настройки и петля прокси объединены по смыслу (`reach.go`, `supervisor.go`) | тесты `supervisor`; `TestProxiesClosedToTailnet`, `TestOpenToTailnet`, `TestOwnProxyLoop`, `TestOwnProxyOfRunning`, `TestReachPolicyProblems` | проходят все |
| Taildrop | `TestTaildrop` 20 раз, `TestTaildropBreaks` 10 раз | нет `came from ""`, тесты не падают. Известная ошибка `put Rename error` тоже считается падением |
| SOCKS5 UDP: общий патч 34, перенесённый 52, настройка и отключённый патч 22 (не собирали) | тесты ядра `net/socks5`, `proxymap`, `cmd/tailscaled`, `wgengine/netstack`; тесты прослойки `TestUDPRelaysClosedToTailnet`, `TestUDPOpenToTailnet`, `TestOpenToTailnet`, `TestUDPRelayOldFlow` (3 раза; SKIP — это NOT CHECKED). Затем намеренные поломки по одной: проверка отправителя, закрытие портов других аккаунтов, строка `proxy-udp open`, проверка системы в `forwardRemoteManagement` | атаки не проходят, клиент tailnet работает, каждая поломка роняет свой тест |
| `http://`-серверы с именем или адресом из `100.64.0.0/10` (патч 35) | тесты ядра `TestDialPlainHTTP`, `TestPlainHTTP`, `TestPlainHTTPIsDialed`. Затем настоящий `tailscaled` с локальным сервером без HTTPS: подключиться, оборвать соединение и **сразу** подключиться снова, с настройкой порта 443 и без неё | оба раза работает HTTP. Без патча второе подключение не должно работать; если работает, ошибка **не доказана** |
| Лог `tailscaled` без прослойки (патч 66, не собирали) | тесты ядра `./logpolicy`; прослойки `lock`, `logfile` (`TestReadWhileOwnerRotates` и `TestTrimUnderAnotherProcess` 20 раз), `supervisor`, `TestLogs`. Затем настоящий демон: закрыть прослойку и писать больше 5 МБ; то же с демоном без патча 66; KILL во время ротации. Намеренно сломать: сначала очистка, потом копия; не скрывать пароли; не проверять, что это свой файл; не брать блокировку | файлы не больше предела, паролей нет, новые строки не теряются, каждая поломка роняет свой тест |
| «Поделиться» на macOS | тесты приложения `share`, `files`, `device`. Потом вручную, **спросив автора**: адрес и безобидный файл в демо, масштаб 100% и 150%, отмена и повторное открытие. Никому ничего не отправлять | меню у кнопки, приложение отвечает, метка `com.apple.quarantine` на файле не изменилась |
| «Поделиться» на Windows (только написано) | сначала `cargo tree --locked --offline … -i windows@0.62.2`: **если нужна загрузка, остановиться**. Затем clippy для Windows: вероятнее всего, ошибка будет в `add_file` (тип `IIterable`). Если она есть, подключить напрямую `windows-collections` 0.3.2: он уже есть в `Cargo.lock` и на диске. Тесты `offers` и `share` с намеренными поломками. Вручную **только в одноразовой ВМ Windows**: адрес, файл, отмена, два нажатия подряд, удалённый файл, закрытие окна. Программу для отправки **не выбирать** | открывается окно системы, старое никогда не предлагается, ошибки видны, `Zone.Identifier` и хеш файла не изменились |
| Обновление приложения при работающей старой прослойке (найдено при проверке кода, исправление пишется) | запустить прослойку прежней сборки с аккаунтом, потом новое приложение: появляется предложение заменить. После нажатия прослойка новая и одна, аккаунты работают, изменившиеся демоны перезапустились один раз. Отдельно: отказ, неудачный запуск, два приложения, идущая передача Taildrop. Только во временных папках | без нажатия ничего не меняется, двух прослоек не бывает, результат всегда виден |
| Новое ядро у работающих аккаунтов (исправление пишется) | новая прослойка с другим файлом `tailscaled`, затем с тем же в другой папке, с заменённым файлом по тому же пути и со старым `process.json` | ровно один перезапуск, только если ядро другое или записи нет; остановленные аккаунты не запускаются; петли перезапусков нет |
| Набор для Windows | в списке обязательных тестов: неверное имя, фильтр, который пропускает тест, пустой список | каждый раз `FAIL`. Без поломок все обязательные тесты есть в отчёте по имени |
| DNS через сам `tailscaled` в TUN (**по коду подтверждена** на Linux с доступом к LAN: имя уходило на DNS роутера; исправлено в `d2059bd`, не запускали. На macOS порядок правил такой же, Windows не проверена) | exit node выбран, но недоступен. Спрашивать `100.100.100.100` из другой программы по UDP и TCP, ловушка смотрит весь трафик снаружи. DoH, запасной DNS и split DNS — отдельно. Начать с Linux, потом Windows и macOS (Б6а) | чужое имя напрямую не уходит. В контроле без kill switch ловушка его видит |
| Закрытие прокси для tailnet (общие патчи 36 и 37, Android `3a0f3c52`; перенесены, не собирали) | команды и все намеренные поломки — в тестах ядра и `scripts/break-tests.py`. Кроме тестов патча 36 там новые: `TestForwardedFlows`, `TestEndClosed*`, `TestDesktopReach*`, `TestProxyAuthAfterPeers`, `TestClosingEndsPeers`, `TestKeptConnectionIsNotForPeers`, `TestFlowsOfAnotherAccountEnd`. С настоящими демонами **до и после закрытия**: открытое HTTP-соединение, незавершённый SOCKS5, CONNECT, UDP. Два аккаунта: соединение устройства другого аккаунта, открытое до закрытия порта. UDP клиента tailnet по IPv4 и IPv6. Намеренно сломать каждую из шести защит | после закрытия соединения из tailnet завершаются примерно за секунду, `localhost` через них недоступен, соединения местных программ остаются. Каждая поломка роняет свой тест |
| Порты удалённых аккаунтов, демон без записи, строгий режим, ожидание после старта прослойки, остановка при незакрытом доступе (`stop_if_open`) | [LAYER-TESTS.md](LAYER-TESTS.md), пункты 4 и 5, по одной поломке. Отдельно посмотреть, понятен ли ответ, когда порт занят другой программой: аккаунт удалён, но команда возвращает ошибку. Нет теста для сброса остановки в `Instance.Start` | каждая поломка роняет свой тест; порты остаются закрытыми и после сбоя посреди удаления |
| TUN: порядок правил DNS, проверка настоящей блокировки, лимит подключений к службе, список якорей pf | [LAYER-TESTS.md](LAYER-TESTS.md), пункты 3 и 8. Формат ответа `pfctl -a com.apple -s Anchors` взят по памяти | если он другой, TUN с блокировкой не запустится: проверить первым (Б1) |
| Позиции патчей | `scripts/prepare-tree.sh` со сдвинутым заголовком куска | скрипт останавливается, называет файл и строку и не меняет старое дерево. Без поломки все 55 патчей на месте |
| TUN на macOS и Windows: соединения `tailscaled` внутри туннеля (патч 88, правила pf, фильтр `stray`; не собирали) | [TUN-TESTS.md](TUN-TESTS.md): vet, тесты и поломки — «macOS», А5 и А6. Потом только в одноразовых ВМ: macOS — сначала Б2 (принимает ли pf `from (utun842)`, пока интерфейса нет), потом Б6б; Windows — «Windows, патч 88» | в контроле утечка видна, с защитой её нет: TCP и UDP, IPv4 и IPv6, и после смены маршрута. Служебные соединения, LAN и свой компьютер работают. Без контроля — NOT CHECKED. Код `tailscaled_without_route` остаётся, пока не закрыта пересылка для subnet router |
| TUN: общий код Linux и Windows ни разу не собирали после объединения | [TUN-TESTS.md](TUN-TESTS.md) по порядку: сначала сборка и то, что дешевле всего опровергнет идею. для macOS первым в ВМ идёт Б3: если группа или якорь не работают, остановиться | каждая проверка трафика сначала видит утечку в контроле |
| Первый запуск, пресеты прокси, QR, имена устройств (не собирали) | `go test` для `account`, `supervisor` (`TestDefaultPrefs`), `server` (`TestProxyPresets`, `TestPrefs`, `TestOldAccountKeepsItsName`) и тесты приложения. Намеренно сломать код: имя не передаётся, копия пресета без пароля, старт до прокси, показ содержимого повреждённого файла, ссылка для QR берётся из ключа входа | каждая поломка роняет свой тест |
| QR в настоящем приложении | открыть в демо и отсканировать телефоном | виден ровно тот же адрес из демо, открывать его не нужно |
| Проверка обновлений | тесты `update` и три намеренные поломки из отчёта агента | каждая поломка роняет свой тест |

## Результаты, часть 1 (2026-12-01, только Mac, `9376d6b`)
- Сборка ядра (48 патчей) и прослойки прошла. `go vet` прослойки прошёл на трёх системах, для Windows — после исправления
  имени в тестах `wfpblock`. `go vet` изменённых пакетов ядра: для Windows только 9 замечаний о стиле в
  `install_windows.go`, эти строки из upstream. `vet` ничего не запускает.
- Схема сделана заново: 3 новых поля и запрос 57, ничего не убрано и не изменено.
- Ядро с `-race`: `proxymap`, `net/socks5`, `net/tsdial`, `net/dns/resolver` и выбранные тесты `netstack` прошли. В
  `cmd/tailscaled` упали только два теста.
- **Известное отличие:** `TestMinTailscaledNoCLI` и `TestMinTailscaledWithCLI` падают из-за `regexp` в патче 66 (он скрывает
  пароли в логе). Они следят за размером минимальной сборки Linux, которую мы не выпускаем. Пропускать только их:
  `-skip '^TestMinTailscaled(NoCLI|WithCLI)$'`.
- Строка `using proxy … controlplane.tailscale.com` в логе — не запрос: `netmon` только узнаёт, какой прокси подошёл бы.

- Вторая группа: весь `netstack`, `controlhttp`, `ts2021`, `cmd/tailscaled` (без двух тестов размера), выбранные тесты
  `ipnlocal`, `ipnauth`, `ipnserver` и `taildrop` прошли. В `TestOwnLogFailure` ошибка была в самом тесте: пауза
  сбрасывалась после последней строки. Исправлено в патче 66, `./logpolicy` с `-race` прошёл.
- **`./logpolicy` из upstream пишет в настоящую папку пользователя** (`~/.local/share/tailsocks`). Один запуск оставил там
  три файла `logpolicy.test.*`, удалять их можно только с согласия автора. Лог никуда не отправлялся: в тестах
  отправка заглушена. **Тесты ядра запускать только с `TS_LOGS_DIR`, указывающей на существующую временную папку.** С ней
  папка пользователя не изменилась (проверены время и размер файлов).

**Прослойка с настоящими `tailscaled`: 57 из 59.**
- `TestUDPOpenToTailnet`: ошибка в тесте (10 с не читал события, прослойка правильно отключила клиента). Исправлено
  (`55a6859`), два запуска прошли полностью. Все три теста UDP между аккаунтами прошли.
- **`TestLogoutAndAuthKey`: настоящая ошибка upstream, причина доказана.** `Start` загружает кэш карты сети и сам сообщает
  `LoggedIn: true`, поэтому `LoggedOut` сбрасывается. После неудачного выхода войти снова нельзя. `6da7bd0`
  исправить это не может: отметка сбрасывается внутри `Start`, уже после `UpdatePrefs`. Его объяснение не подтвердилось.
  Когда исправление ядра возьмём, проверить, нужен ли он вообще.
  Доказательство — `TestLoggedOutWithCachedNetMap` в набор для ВМ (не публикуется): без исправления
  падает только случай «вышел, кэш есть», с ним проходят все три. Запускали через `go test -overlay`, дерево не менялось.
  5 запусков теста прослойки с кэшем и 5 без него (1 падение и 0) сами по себе ничего не доказывают.
  **Это предложение отменено, его заменило решение ниже.**

**Повторы с настоящими `tailscaled` на Mac:** `TestUDPRelayOldFlow` 3 из 3 (без SKIP), `TestDNSRescue` 5 из 5 (только Mac,
лишний запрос был на Windows), `TestTaildropBreaks` 10 из 10. **`TestTaildrop` 18 из 20:** оба раза `500` при одинаковых
имени и размере, причина доказана, исправление проверено тестом ядра (отчёт).
Это не доля всех передач. Пока исправление не взяли, тест может падать с этой ошибкой, другие падения на неё не списывать. Приложение: 307 из 307 (`bbe6d64`), один замер пропускается
специально. Clippy: macOS с тестами, Windows и Linux без тестов. **Всё это до объединения смены портов.**

**Выход по варианту «б» и Taildrop, Mac, ядро `c0673079`:**
- `TestLogout`, `TestLogoutAndAuthKey` и `TestLogoutCutShort` (4 случая) прошли по 3 раза. Тест сначала проверяет, что
  ключ, карта сети и `LoggedOut` есть, иначе падает с NOT CHECKED. Прежний `TestConnectAfterFailedLogout` удалён: его 12
  запусков ничего не доказали, карты сети на диске не было.
- **Контроль 1** (прослойка не завершает выход): упали все 4 случая, после «Подключить» демон работал со старым
  ключом. **Контроль 2** (ядро `1dc73c73`, без исправления кэша): упали только 2 случая с перезапуском.
- `TestTaildrop` 20 из 20, `put Rename error` нет. `TestTaildropIntegration` и `TestTaildropIntegration_Fresh` прошли (в
  Android на macOS не собираются). `TestDeleteProfileAfterFailedLogout`, `TestLoggedOutWithCachedNetMap`,
  `TestLoadCachedNetMap` и `TestUpdateNetMapCache` прошли 3 из 3 с `-race`.
- Приложение: 322 теста, Clippy для macOS. Схема: только добавлен ответ на выход. **NOT CHECKED:** Windows, Linux,
  настоящий сервер, и может ли другая программа включить подключение через LocalAPI посреди выхода.

**Память (пожелание автора: на Windows и macOS размер не важен, важна память).** Измерить память приложения, прослойки
и каждого `tailscaled`: с 1 и 3 аккаунтами, в покое и при передаче, после часа работы. Сравнить с `tailscaled` без
наших патчей. На Mac — на локальных тестовых серверах, на Windows — в ВМ. Пока **NOT CHECKED**.

## 3. Полная проверка
`CARGO_BUILD_JOBS=2 GOFLAGS=-p=2 nice -n 10 scripts/check.sh` один раз. Если что-то упало, исправить всё сразу, повторить
затронутое и только потом всю проверку. Не перезапускать её, пока она случайно не пройдёт.

## 4. ВМ
**Утечки в `lin`, набор `k10` (2026-12-01, ядро Android `c0673079` и 20 наших патчей, с новым ID).** `keep-on`, `switch-on` и
`allow-on`: по 125 ok, FAIL и NOT CHECKED нет. `guard`: 7 ok и 1 NOT CHECKED (бывает только в Windows). Контроли `keep-off` и
`switch-off`: по 120 ok и 5 NOT CHECKED («with the kill switch off nothing went directly either», HTTP на `route`): там контроль
не показал утечку, значит, эти 5 случаев **ничего не доказывают**. Всё совпало с `k7`. Наборы `k8` и `k9` не запустились:
при сборке не были указаны `VM_MANUFACTURER=linux` и `VM_MODEL=apple` (ответ `systemd-detect-virt --vm` в `lin`).
`keep-on` с доступом к LAN и тест поисковых доменов с ловушкой — **NOT CHECKED**.

**65 патчей (2026-12-02, `2aa4d9a`, ядро `483386be…`; старое — 64 патча, `c5953625…`, отличается от него только патчем 99h).** С включённой
защитой утечек не нашли, потерянных пакетов в записях нет. Числа — ok / FAIL / NOT CHECKED.

| Тест | Старое ядро | С 99h |
|---|---|---|
| `keep-on` | 125/0/0 | 125/0/0 |
| `switch-on`, `allow-on` | по 125/0/0 | не повторяли |
| `guard` | 7/0/1 (только Windows) | 7/0/1. DNS через exit node идёт через peerAPI (`100.64.0.1:1`) |
| `keep-off`, `switch-off` | по 120/0/5, как в `k12` | не повторяли |
| `leak` (контроль) | 10/0/1, протекает через все 3 вида прокси | 10/0/1 |
| `keep-lan` | 134/0/0 | 134/0/0 |
| `keep-lan-off` (новый контроль) | 129/0/5, протекают 9 проверок LAN из 9 | не повторяли |
| прямой DNS разрешён | 15/0/0 | 15/0/0: 91 верный UDP-вопрос (один — контроль системного DNS), 30 по TCP, чужой сайт не открылся ни разу |
| LAN-прокси (99d) | 154/3/0 | **157/0/0** |

- **Прямой DNS.** Без разрешения: 15/0/0, 45 запросов, 0 прямых вопросов. Контроль без исправления патча 31: 6/9/0, во всех 180 вопросах
  спереди лишняя длина, ответов нет.
- **Поисковые домены:** по 8/0/0 в четырёх прогонах. С прямым DNS контроль теперь тоже показывает утечку: 30 длинных имён,
  с защитой 0. С разрешённым DNS-сервером так же.
- **Три FAIL LAN-прокси на старом ядре.** Два — порт peerAPI на `0.0.0.0%lo`. Третий был ошибкой фильтра: он посчитал 9 ARP-запросов
  трафиком. Теперь считаются только IP-пакеты без disco: с защитой 0, в контроле `revoked` 43.
- **Тесты в ВМ** (без `-race`). 8 тестов слоя для 99d–99f прошли на обоих ядрах. С 99h прошли `TestTaildrop`, выбранные тесты
  supervisor и пакеты `managed`, `sharedfs`, `netstack` и `driveimpl`. В `cmd/tailscaled` 22 теста упали только потому, что в ВМ нет
  `go`, на Mac они проходят. С 99h в `/proc` и `ss` только loopback-порты, Taildrop работает в обе стороны.
- **macOS, настоящий Headscale, только с 99h:** 3, 36, 9 и 41 PASS, FAIL нет. Более ранние результаты без 99h не считаем.
- **NOT CHECKED. Нет контроля с утечкой:** у «stopped» и `tailscale down` в `guard`, у «stopped» LAN-прокси и у уже открытых
  соединений LAN через SOCKS5, CONNECT и UDP (утечка показана только для открытого HTTP).
- **NOT CHECKED, остальное:** подделка адреса для peerAPI (macOS, Windows), настоящий сон, смена Wi-Fi и Ethernet, LAN по IPv6,
  порты, открытые меньше секунды, 99g, `-race` в ВМ, тест 99e для root. Публичные адреса смотрели только у процессов на Mac,
  у тестов в ВМ не было шлюза.

**Ядро, 60 патчей (2026-12-01, `41b9f30`):** набор `k12` дал то же, что `k11`. `k13` и `k14` отличаются только `s2check`.
Впервые прошёл `keep-on` с доступом к LAN: 134 ok, но без контроля с выключенным kill switch. Поисковые домены с
разрешённым DNS-сервером: 8 ok в контроле и с защитой. С прямым DNS 3 проверки NOT CHECKED и в контроле, и с защитой:
мешает ошибка UDP, см. очередь в PARITY. Вывод по `k13` для поисковых доменов не считаем: лаборатория была собрана неверно.

**После патча 96 (2026-12-01):** набор `k11` дал то же, что `k10`: с защитой по 125 ok в трёх частях, `guard` — 7 ok
и 1 NOT CHECKED (только Windows), контроли — по 120 ok и те же 5 NOT CHECKED. Те 5 по-прежнему ничего не
доказывают, а `keep-on` с LAN и поисковые домены с ловушкой всё ещё NOT CHECKED. Поломки: 81 из 81. Изменённые пакеты
ядра, в том числе весь `ipn/ipnlocal`, проходят с `-race`. `check.sh` проходит целиком.

1. Если изменились ядро или настройки защиты: тесты на утечки в `lin` (`keep-on`, `switch-on`, `guard`, `allow-on`, контроли
   `keep-off` и `switch-off`). `keep-on` ещё раз с доступом к LAN при exit node.
2. TUN для Linux — в одноразовых Linux-ВМ на ПК (KDE, GNOME; `lin-tun` на Mac удалена 02.12.2026) по плану из [TUN.md](TUN.md). Каждому опыту нужен контроль, в котором ловушка видит утечку.
3. Новый набор для Windows. TUN для Windows — по отдельному списку, только в ВМ.

## 5. Предложения для общего ядра
Команды — в набор для ВМ (не публикуется)/`. Только в отдельном дереве, после остального. Ошибки SOCKS5 UDP и `put Rename error` там
**должны** воспроизвестись без исправлений. Исправление `put Rename error` проверено отдельно.

## 6. После успеха
Записать результаты в `PARITY.md` и отчёты спайков, перенести в `main`, собрать версию для Mac и показать автору.

## 7. Патчи 90–95 и их настройки (не собирали, всё NOT CHECKED)
По порядку, по одной тяжёлой задаче. При первой ошибке остановиться. Тесты ядра запускать только со своей
существующей `TS_LOGS_DIR` (см. «Результаты»). В командах ниже `LOGS` — эта папка.

**Результаты (2026-12-01, только Mac).** Сборка с 55 патчами и `go vet` (прослойка целиком и изменённые пакеты ядра, три
системы) прошли, кроме известных замечаний о стиле. В схеме только добавления: запросы 65–66 и поля `kill_switch_search`, `taildrop_watch`, `before_routes`.
- Прошли все шаги 4–6, кроме трёх мест. Приложение: 386 тестов и Clippy. `TestWatchSender*` 20 из 20.
- `TestTunnelOnly`: контроль «off, the route is not there yet» перестал показывать утечку, её закрыл патч 93. Теперь контролю
  нужна и `BeforeRoutes`, а с включённой защитой та же настройка ничего не меняет. `net/tsdial` с `-race` 3 из 3.
- `TestTaildropWatch`: тест 20 с не читал события, прослойка отключила клиента. Исправлено, 3 из 3, повтор прошёл за ~20 с.
- **NOT CHECKED на этом Mac:** `TestSetSelfProxy` и `TestProxyFromEnvironment_setNoProxyUntil` (upstream) читают прокси из
  окружения, а отключать его нельзя. Запустить в ВМ без прокси. `TestLogProxyURL` прошёл.
- Намеренные поломки — в `scripts/break-tests.py`, результат там же, где запуск. Из таблицы ниже туда вошли 9 поломок,
  остальные NOT CHECKED. Пункты 8 и 9 (утечки, ВМ) NOT CHECKED.

1. После объединения с пином `c0673079` и сдвинутыми 65 и 82:
   ```bash
   TAILSOCKS_ANDROID=/path/to/tailsocks GOFLAGS=-p=2 nice -n 10 scripts/build-daemon.sh
   ```
   Должны лечь 35 общих и 20 наших патчей.
2. vet, сначала прослойка, потом ядро (`darwin`, `linux` и `windows`):
   ```bash
   cd go && for os in darwin linux windows; do GOOS=$os CGO_ENABLED=0 GOFLAGS=-p=2 nice -n 10 go vet ./internal/tunservice ./internal/server ./internal/supervisor ./internal/protocol ./internal/account ./cmd/tailsocks ./cmd/tailsocks-service || break; done
   ```
   ```bash
   cd build/ts-src && for os in darwin linux windows; do GOOS=$os CGO_ENABLED=0 GOFLAGS=-p=2 nice -n 10 go vet ./net/proxyurl ./net/senderwatch ./net/controladdr ./net/dnscache ./net/tsdial ./net/tshttpproxy ./control/ts2021 ./control/controlclient ./feature/taildrop ./ipn/ipnlocal ./wgengine/netstack ./cmd/tailscaled || break; done
   ```
3. Схема: `cd go && GOFLAGS=-p=2 nice -n 10 go test -count=1 ./internal/protocol -update`. Посмотреть `git diff schema`:
   добавиться могут только поля `kill_switch_search`, `taildrop_watch` и `before_routes` и запросы 65 и 66. Затем
   тот же тест без `-update`.
4. Ядро, сначала самое дешёвое (`cd build/ts-src`):
   ```bash
   TS_LOGS_DIR=LOGS GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./net/proxyurl ./net/senderwatch ./net/controladdr ./net/dnscache ./net/tshttpproxy ./net/netmon ./net/tsdial
   ```
   ```bash
   TS_LOGS_DIR=LOGS GOFLAGS=-p=2 nice -n 10 go test -count=1 -tags tailsocks_fake_resolv -ldflags=-checklinkname=0 -run '^TestExitSearch$' ./net/tsdial
   ```
   ```bash
   TS_LOGS_DIR=LOGS GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./derp/derphttp ./control/ts2021 ./control/controlclient ./feature/taildrop
   ```
   ```bash
   TS_LOGS_DIR=LOGS GOFLAGS=-p=2 nice -n 10 go test -race -count=1 -run 'TestControlAddressOfProfile|TestLoggedOutWithCachedNetMap|TestDeleteProfileAfterFailedLogout|TestExitNodeDNSWithoutHostinfo|Test.*Profile' ./ipn/ipnlocal
   ```
   ```bash
   TS_LOGS_DIR=LOGS GOFLAGS=-p=2 nice -n 10 go test -race -count=1 -run 'TestWatchable|TestExitGuard|TestServiceBlocks|TestTellExitGate|TestSetTunnelOnly|TestNetstack$|TestOmit' ./wgengine/netstack ./cmd/tailscaled
   ```
   `TestWatchSender*` повторить 20 раз: там настоящее время (2 с вместо 75 с).
5. Прослойка и CLI, в Linux ещё и тесты `tunservice` от пользователя и от root (`TestLinuxSystem` и другие):
   ```bash
   cd go && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./internal/tunservice ./internal/account ./internal/supervisor ./cmd/tailsocks
   ```
   ```bash
   cd go && GOFLAGS=-p=2 nice -n 10 go test -count=1 -run 'TestSystemControlProxy|TestTUN|TestTaildropWatch|TestTaildropBreaks|TestOptions' ./internal/server
   ```
6. Приложение: `nice -n 10 cargo test -j 2 -p tailsocks-backend -p tailsocks-app`.
7. Намеренные поломки из таблицы, каждую отдельно. После каждой вернуть исходный код и запустить тест снова.
8. Один раз `scripts/check.sh`. Потом тесты на утечки `keep-on`, `switch-on`, `guard`, `allow-on` и контроли без
   kill switch. Для патча 92 к ним нужен контроль с поисковым доменом, в котором ловушка **видит** длинное имя.
9. **Только в одноразовой ВМ:** TUN с настоящей блокировкой. Нужен свой `http://` Headscale с именем и частным адресом.
   - Контроль без патча 95: туннель оборван, блокировка стоит, `tailscaled` перезапущен — имя не находится.
   - То же с патчем 95: control находится, в ловушке **нет** пакетов на порты 53 и 853 мимо туннеля.
   - По этому адресу отвечает другой сервер со своим ключом: ловушка видит только `/key`, вход отклонён, причина в логе.
   - Блокировка снята (`off`, «пускать напрямую») — адрес не используется. То же после подтверждённого и
     неподтверждённого выхода и после удаления профиля. Файла тогда нет.
   - Патч 93 в Linux: маршрут есть в карте, но ещё не у системы. В контроле с `before_routes` ловушка видит
     прямой DoH, без неё нет.
   - Windows и macOS: настройки `before_routes` нет, патч 88 работает, как раньше.
   Пока контроль не показал утечку или сбой, результат — NOT CHECKED, таймаут ничего не доказывает.

| Что сломать | Какой тест должен упасть |
|---|---|
| 90: `tshttpproxy` пишет `ss` вместо `proxyurl.ForLog(ret)` | `TestLogProxyURL`, `TestSystemControlProxy` |
| 91: убрать проверку `Hostinfo().Valid()` | `TestExitNodeDNSWithoutHostinfo` |
| 92: `exact = host` | `TestExitSearch` (строки без настройки) |
| 92: считать `TS_EXIT_GUARD_SEARCH` включённой при любом непустом значении | `TestExitGuardSearchDomains` |
| 92: не передавать переменную из `optionsEnv` | `TestOptionsEnv` |
| 93: `routesIntoTUN` всегда `true` | `TestExitGuardBeforeTheSystemsRoutes` |
| 93: убрать `Unmap` | там же, «an IPv4 address inside an IPv6 one» |
| 93: не выполнять `dialRouted` патча 88, если включена `BeforeRoutes` | `TestBeforeRoutesKeepsTunnelOnly` |
| служба не сравнивает `before_routes` с `run.json` | `TestBeforeRoutes` |
| служба принимает `before_routes` там, где этого выбора нет | `TestBeforeRoutesIsNotThere` |
| 94: не менять `KeepaliveCountOption` | `TestWatchSenderOnlyWhileReceiving`, `TestWatchSenderNoticesGoneSender` |
| 94: не возвращать прежние значения после приёма | `TestWatchSenderOnlyWhileReceiving`, `TestWatchSenderKeepsSlowSender` |
| 94: вместо keepalive завершать по времени без данных (`SetReadDeadline`) | `TestWatchSenderKeepsSlowSender` |
| 94: не вызывать `watchSender` в `peerapi.go` | `TestWatchSenderNoticesGoneSender`, `TestTaildropWatch` |
| 94: не передавать `conn` в `ServeConn` | `TestTaildropWatch` (только с настоящими демонами, около 3 минут) |
| 94: следить за всеми соединениями, а не только за peerAPI | `TestWatchable` |
| 95: `Candidate` не спрашивает `Blocked` | `TestRemember`, `TestControlAddress` («the block is off») |
| 95: `serviceBlocks` считает `unknown` включённой блокировкой | `TestServiceBlocks` |
| 95: кандидат раньше обычного поиска или попадает в кэш | `TestLastAddressComesLast` |
| 95: нет `CheckKey` в `doLogin` | `TestControlAddress` («another server at its address») |
| 95: `normalize` не учитывает порт | `TestNormalize`, `TestRemember` |
| 95: запоминать адрес, которого нет среди найденных | `TestRemember` («such as a proxy's») |
| 95: записывать до карты сети | `TestControlAddressOfProfile` |
| 95: при выходе не удалять файл или не вызывать `Forget` | `TestControlAddressOfProfile` («failed logout») |
| 95: не удалять файл при запуске с `LoggedOut` | `TestControlAddressOfProfile` («logged out at the start») |
| 99o: без патча (имена через прокси ищет DNS системы) | `TestProxyNamesUseTailscaledDNS` (split DNS и другое имя через SOCKS5 и HTTP) |
| 99o: искать имя до проверки kill switch | `TestOwnResolverKillSwitch` |
| 99o: имена tailnet тоже отправлять своему DoH | `TestProxyDoH` |
| 99o: у quad-100 нет маршрута «.» в режиме прокси | `TestCatchAllInNetstack` |
| 99o: спрашивать резолвер `tailscaled` как TCP-клиент (гонка UDP и TCP к серверам) | `TestOwnResolver` |
| 99o: с kill switch не спрашивать разрешённый сервер DNS напрямую | `TestOwnResolverAllowedServer` |
| приложение включает `before_routes` без вопроса или показывает её, когда поля нет | `the_choice_before_the_routes` |
| CLI включает `before-routes direct` без `--yes` | `TestTUN` |

## 8. Тесты утечек на итоговом ядре M1 (2026-12-02, 71 патч, дерево 1057f6ea)
Комплект из этого дерева (tailscaled f4b10154…) и контрольный без исправлений; слой для linux-arm64 пересобран из `core-next/go`.
Все числа совпали со вчерашними: keep-on, switch-on, allow-on 125/0/0; guard 7/0/1 (1 только для Windows); leak (контроль)
10/0/1 и утечка через все три прокси; keep-lan 134/0/0; контроли keep-off и switch-off 120/0/5, keep-lan-off 129/0/5;
прямой DNS разрешён 15/0/0, запрещён 15/0/0, без исправления 6/9/0; домены поиска 8/0/0 во всех четырёх прогонах;
Mac e2e–e2e4: 3, 36, 9, 41 PASS.

LAN-прокси (99d): прогоны b и d 157/0/0, прогон a 155/2/0. Два FAIL («отозван» и «остановлен», выключатель включён) —
это пакеты WireGuard от сокета tailscaled к адресу exit node (keepalive и данные 96–128 байт), ни один запрос через прокси
до ловушки не дошёл. Фильтр теста исключает только disco, а не WireGuard к exit node: считаем это ошибкой счёта, не утечкой.
В очереди: исключить в фильтре WireGuard к exit node. Почему туннель ещё слал данные после остановки — NOT CHECKED.
Не запускали: `-race`, `peerapi.py`, `tdrop6`, настоящий сон и смену Wi-Fi (NOT CHECKED).

## 9. Тесты утечек с патчем 99o (2026-12-03, ветка `socks-dns`, 72 патча)
Набор `sd3` (tailscaled `297262…`, ядро коммита `4738e78`), тот же `s2check` `440f0971`, ВМ `lin`, `leaks30.sh` из `f-LK`. ok/FAIL/NOT CHECKED,
в скобках §8: keep-on, switch-on, allow-on 125/0/0 [125/0/0]; guard 7/0/1 (только Windows) [7/0/1]; leak (контроль) 10/0/1,
утечка через все три прокси [10/0/1]; keep-lan 134/0/0 [134]; keep-off, switch-off 120/0/5 [120/0/5]; keep-lan-off 129/0/5 [129/0/5];
прямой DNS разрешён 15/0/0 [15/0/0], запрещён 15/0/0 [15/0/0]; домены поиска: plain 8/0/0, allow-plain 8/0/0, allow-control 8/0/0,
**control 5/0/3** [8/0/0]. Отличие ожидаемое: без разрешённого сервера имена через прокси ищет резолвер `tailscaled`, домены
поиска системы не добавляются и с настройкой, поэтому контроль утечки не видит (NOT CHECKED, это не утечка; см. SETTINGS, патч 92).
Промежуточные наборы: `sd1` (вопрос как TCP-клиент) дал прямой DNS разрешён 12/3/0 — каждый вопрос уходил и по UDP, и по TCP;
`sd2` (без разрешённого сервера у kill switch) — allow-plain 5/0/3. Оба исправлены в `4738e78`. Контроль «прямой DNS без исправления
патча 31» (`l2`) не повторяли: тот код не менялся. NOT CHECKED: LAN-прокси (`lan.py`), Mac e2e, `peerapi.py`, `-race` в ВМ, Windows.

## 10. Тесты утечек с патчем 99p (2026-12-03, ветка `hev-linux-bind`, 73 патча)
Набор `p99p` (tailscaled `3c09722e…`) = `sd3` + 99p, тот же `s2check` `440f0971`, ВМ `lin`, `leaks30.sh` из `f-LK`. ok/FAIL/NOT CHECKED,
в скобках §9: keep-on 125/0/0 [125/0/0]; switch-on 125/0/0 [125/0/0]; guard 7/0/1 (только Windows) [7/0/1]; leak (контроль) 10/0/1,
утечка через все три прокси [10/0/1]; keep-off, switch-off 120/0/5 [120/0/5]. Без туннеля hev 99p ничего не меняет, числа те же.
Не повторяли: allow-on, keep-lan, прямой DNS, домены поиска, LAN-прокси (NOT CHECKED с 99p). Случаи hev в той же ВМ — в TUN-TESTS.

## 11. Ядро Android `d6986a9c` (2026-12-03, ветка `repin-d6986`, 72 патча: 39 общих и 33 своих)
Наши 60, 90, 91, 99m и 99o теперь общие (см. `patches/README.md`). Набор `r1` (tailscaled `ad161e1a…`, linux-arm64), тот же
`s2check` `440f0971`, ВМ `lin`, `leaks30.sh` из `f-LK`. ok/FAIL/NOT CHECKED, в скобках §9 и §10: keep-on, switch-on, allow-on
125/0/0 [125/0/0]; guard 7/0/1 (только Windows) [7/0/1]; leak (контроль) 10/0/1, прямые запросы всех трёх прокси [10/0/1];
keep-off, switch-off 120/0/5 [120/0/5]; keep-lan 134/0/0 [134]; keep-lan-off 129/0/5 [129/0/5]; прямой DNS разрешён 15/0/0,
запрещён 15/0/0 [15/0/0]; контроль без исправления (старый набор `l2`) 6/9/0 [6/9/0]; домены поиска: allow-plain, plain,
allow-control 8/0/0, control 5/0/3 [как в §9]. **Все числа совпали.**
LAN-прокси (99d, `lan2.py` = `lan.py` с `options --http on`: с F002 у нового аккаунта HTTP-прокси выключен, и старый скрипт
падал ещё до проверок): прогоны c и d 157/0/0 [157/0/0]. Слой собран из этой ветки для linux-arm64.
`check.sh` целиком на macOS: прошёл (Go 39 пакетов, Rust 1966 тестов, 2 пропущены). Пакеты ядра на macOS (плюс `magicsock`, `proxyurl`, `tshttpproxy`, `derphttp`, `controlhttp`, `controlclient`): проходят все, кроме
известных `TestMinTailscaled*` и `tshttpproxy` (переменные прокси этого Mac) и трёх `TestLAN…Sleep` (`TestLANNetworkAndSleep`,
`TestLANNoticesSleep`, `TestLANSleepLongRun`): они так же падают на дереве `core-next` `f857c2b0` до переноса, причину не
искали (NOT CHECKED, в очередь). NOT CHECKED: Mac e2e, `peerapi.py`, `-race` в ВМ, Windows, телефон, hev-случаи 99p с этим ядром.

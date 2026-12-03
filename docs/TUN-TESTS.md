# TUN: один план проверки для Linux и Windows

macOS написана позже и проверяется отдельно: раздел [«macOS»](#macos) в конце.

Порядок как в общем `docs/TEST-PHASE.md`: сборка, потом то, в чём сомневаемся (сначала самое дешёвое из того,
что может опровергнуть устройство), потом полная проверка, потом ВМ. **Всё здесь NOT CHECKED**, пока рядом не
записан результат, кроме Linux (ниже). Одна тяжёлая задача за раз: `nice -n 10`, `GOFLAGS=-p=2`. Таймаут — NOT CHECKED, не довод.
Устройство — [TUN.md](TUN.md). Начинать только по слову координатора.

## Результаты в Linux, 2026-12-01 (`lin-tun`, Debian 13, arm64)

Первый настоящий запуск TUN. «Вышло» — пакеты в ловушке снаружи. В скобках контроль без защиты.

| Случай | Вышло | Ядро |
|---|---|---|
| `working`: весь трафик идёт через exit node | 0 (1070) | 56 патчей |
| `crash`, `down`: `tailscaled` упал или не может запуститься | 0 (577 и 1602) | 55 |
| `kill_all`, `stop` | 0 (707 и 1603) | 56 |
| `disk_full`, `damaged` (три файла) | 0 (1619 и 2148) | 56 |
| `removed`: другая программа удалила правила. Служба заметила и вернула их | **3 за это время** (1605). Это известный предел `gap_after_removal` | 56 |
| `other_client`, `imitate`, `uid_reuse` | 0 (для `imitate` контроль — root с меткой: 1 пакет) | 56 |
| `lookup`, четыре проверки | только два вопроса программы для каждого из двух имён | 56 |
| `login`, 3 раза из 3 | браузер вышел только через exit node, после его снятия напрямую | 56 |
| `owner`: права, SSH только после root, Serve с путём закрыт | — | 55 |
| `gate`: выбор и сразу `KILL` | блокировка включена раньше в 14 использованных выборах из 14 (без строк о ней «поздними» считаются 14) | 55 |
| `ways_out`: `off`, `take`, `reset`, удаление, удаление таблицы | обычный интернет вернулся все пять раз. Команды `nft` в ВМ нет, тот же запрос послал тест | 55 |
| Перезагрузка с защитой, 3 раза из 3 | 0 с первого мгновения сети | 56 |
| Контроли перезагрузки: без раннего юнита и без kill switch | **42** и **96** | 56 |

**Второй прогон, 2026-12-01: служба с исправлением потерянного exit node** (`92f5d1d`, ядро прежнее, 56 патчей). Итог
`prove.sh`: **21 PASS, 0 FAIL, 1 NOT CHECKED** (в ВМ нет `nft`).

| Случай | Вышло (контроль) |
|---|---|
| **`lost`**: `tailscaled` потерял свой файл после входа | **0**, `block: on` и причина. **Со старой службой 1715**, `block: off`. `off` и `on` продолжают без exit node |
| `working`, `crash`, `kill_all`, `stop`, `down` | 0 (1078, 566, 728, 1071, 1599) |
| `damaged` (три файла), `disk_full` | 0 (1615 и 1067); `off` на полном диске снимает блокировку и говорит, что не сохранено |
| `gate` | 11 использованных выборов из 12, везде блокировка раньше |
| `ways_out`, пять способов | обычный интернет вернулся (1068–1101) |

`tunservice.test`: от пользователя 77 PASS, 4 SKIP, от root 79 PASS, 2 SKIP. В обоих упал только `TestDaemonCheckIsTheSame`: в
ВМ нет исходников. `removed`, `other_client`, `imitate`, `lookup`, `uid_reuse`, `login`, `owner` и перезагрузку **не
повторяли**. **Исправление записи выбора на диск (`badbb18`) и новое ядро в этот прогон не вошли.**

**Третий прогон, 2026-12-01: оба исправления и новое ядро** (`faa9ceb`, Android `c2224f4b`, 35 и 21 патч): **20 PASS, 0
FAIL, 1 NOT CHECKED** (нет `nft`).

| Случай | Вышло (контроль) |
|---|---|
| `lost` | 0, `block: on` и причина. Со старой службой снова 1715: число то же, но запись новая (проверено время пакетов), почему совпало, неизвестно |
| `working`, `crash`, `kill_all`, `down` | 0 (1066, 584, 710, 1591) |
| `disk_full` | 0 (1087); `off` на полном диске снимает блокировку и говорит, что не сохранено. `reset` там закончился с кодом 1, как и раньше |
| `gate` | 14 использованных выборов из 15, везде блокировка раньше |
| `removed` | **6, пока служба не вернула правила** (1590). Известный предел |
| `login`, `owner` | браузер вошёл только через exit node; другой пользователь может только читать |
| `ways_out`, пять способов | до снятия 0, потом обычный интернет вернулся (1585–1610) |

`tunservice.test`: от пользователя 77 PASS, 4 SKIP, от root 80 PASS, 1 SKIP. `TestExitNodeLost` и
`TestExitNodeNotRecorded` прошли у обоих, упал только `TestDaemonCheckIsTheSame` (нет исходников). **Запись выбора на
диск проверена только этим тестом, без настоящего сбоя диска.** `stop`, `damaged`, `other_client`, `imitate`, `lookup`,
`uid_reuse` и перезагрузку с новым ядром не повторяли.

**Четвёртый прогон, 2026-12-01: все пропущенные случаи и перезагрузки** (`4ec148c`, Android `c2224f4b`): **41 PASS, 0
FAIL, 1 NOT CHECKED** (нет `nft`), без повторов. **Более новые изменения сюда не вошли:** патчи 99b и 99c, сборка без
веб-клиента и ID загрузки в записи процесса.

| Случай | Вышло (контроль) |
|---|---|
| `stop`, `damaged` (три файла), `working` | 0 (1075, 1610, 1103) |
| `crash`, `kill_all`, `down`, `disk_full` | 0 (575, 722, 1607, 1087); `reset` на полном диске снова закончился с кодом 1 |
| `lost` | 0. Со старой службой 1719 |
| `uid_reuse`, `imitate` | 0 (6 и 1). Попытка `imitate` из своего пространства имён не имела маршрута и ничего не доказывает |
| `lookup`, четыре проверки | только 4 ожидаемых пакета; чужая метка, программа и пространство имён закрыты |
| `other_client` | 0 (1098) **только по известным видам трафика**, см. ниже |
| `removed` | 0, пока служба не вернула правила (1603). Раньше было 3 и 6, поэтому предел остаётся |
| `gate` | 14 использованных выборов из 15, везде блокировка раньше |
| `login`, `owner`, `ways_out` (пять способов) | как ожидалось; у первых двух контроля утечки нет |
| Перезагрузка с защитой, 3 раза из 3 | 0. Только поток UDP (IPv4, IPv6, LAN), без TCP, DNS, ping, контейнера и второго пользователя |
| Контроли перезагрузки: без раннего юнита и без kill switch | **42** (новая запись, число то же, что раньше) и **102** |

`tunservice.test`: от пользователя 78 PASS, 4 SKIP, от root 81 PASS, 1 SKIP. Как и раньше, упал только
`TestDaemonCheckIsTheSame`. После каждой перезагрузки до лаборатории 1,2–2,2 с работала настоящая сетевая карта ВМ. Её
трафик не записывали, `tailscaled` запускался позже.

**Ошибка `other_client`:** замену официального клиента запускали без `TS_NO_LOGS_NO_SUPPORT`, и она искала серверы
Tailscale. Она отправила 64 пакета SYN при включённой блокировке. Из ВМ ничего не вышло: настоящая карта была
выключена, маршрута наружу не было. Эти пакеты попали в `rest`, а тест его не проверял. Скорее всего, их пропустило
исключение для root с меткой `tailscaled`, но метку не смотрели. Теперь переменная задана, пакеты в `rest` дают NOT
CHECKED, а отчёт без записи пакетов больше не выглядит как 0. **Исправленный случай не запускали.**

Между 55 и 56 патчами добавился только патч 96 (по умолчанию выключен) и служба для него. `tunservice.test` от
пользователя прошёл, кроме `TestDaemonCheckIsTheSame` (исходников в ВМ нет, на Mac сверено); от root
`TestNFT`, `TestNFTLookup`, `TestLinuxSystem` и `TestLeftovers` прошли 5 раз из 5. В строке `rest` видны только
запросы NAT-PMP к роутеру (UDP 5351): по коду это собственный трафик `tailscaled`.

**Как ошибались сами проверки (исправлено):** утечкой считались WireGuard к exit node в той же локальной сети, ARP и
Neighbor Solicitation; `gate` убивал `tailscaled` дольше, чем служба пытается его запустить; `login` читал ссылку
прошлого входа и не передавал exit node; сервер лаборатории не давал права на SSH; примечание службы с запятой
считалось пустым. Контроль без раннего юнита **прошёл ложно**: юнит всё равно включала сама служба, а единственным
пакетом, похоже, был ARP. Ещё в первом прогоне координатор пропустил часть `FAIL`, все эти случаи повторены.

**NOT CHECKED:** полный путь `lookup` на двух ВМ, с NetworkManager и строгим `rp_filter`; другие дистрибутивы и ядра,
Docker, системы с другим межсетевым экраном, x86-64; смена сети и сон; настоящая сетевая карта; случай `ErrLeftover` с
настоящим процессом; `reset` на полном диске, если до него не было `off`.

## Что запускалось раньше и что с тех пор изменилось

| Что | Когда | С тех пор |
|---|---|---|
| `tunservice`: тесты на macOS с `-race`, в ВМ Linux от пользователя и root (`TestNFT`: ядро 6.12 приняло таблицу) | до `83ca6c9` | изменены `service.go`, `block.go`, `server.go`, `system_linux.go` и тесты: **не собрано** |
| патчи 82 (часть Linux), 83, 84: свои тесты в дереве, и падение при нарочной поломке | до объединения | 82 дополнен частью Windows, 84 переведён на `safesocket` и pipe: **не собрано**; из файлов патчи не накладывались ни разу |
| `wfpblock`, `tunwin`, патч 85 (агент L): vet и тесты на macOS | до объединения | `tunwin` и `wfpblock/engine_windows.go` переделаны под новые правила чтением: **не собрано** |
| `lab.sh`, `prove.sh`, `canary.py`, `labcontrol`, оба юнита systemd, TUN с настоящим `tailscaled` | никогда | — |
| всё в Windows | никогда | — |

## 1. Сборка

1. `gofmt -l go` — пусто.
2. Дерево из архива и **всех** патчей с `-F0` (первая проверка, что 82–84 ложатся из файлов):
   ```bash
   TAILSOCKS_ANDROID=/path/to/tailsocks GOFLAGS=-p=2 nice -n 10 scripts/build-daemon.sh
   ```
   Если патч не лёг: исходные файлы для правки — в `build/k-orig` (вне git), изменённые — в прежнем `build/ts-src`
   до пересборки; сохранить его копию перед этим шагом.
3. vet для трёх систем, только пакеты TUN:
   ```bash
   cd go && for os in darwin linux windows; do GOOS=$os GOFLAGS=-p=2 nice -n 10 go vet ./internal/tunservice ./internal/tunwin ./internal/wfpblock ./internal/vmonly ./cmd/tailsocks-service || break; done
   ```
   ```bash
   cd build/ts-src && for os in darwin linux windows; do GOOS=$os GOFLAGS=-p=2 nice -n 10 go vet ./cmd/tailscaled ./net/tsdial ./ipn/ipnlocal ./ipn/ipnserver || break; done
   ```
   Ожидаемые места ошибок сборки (писалось без компилятора): `tunwin/system.go` и его тесты, `tunservice`
   (`SSH`, `forgetExit`, `ErrLeftover`), `exit_gate.go` (`safesocket`), `engine_windows.go` (`tunnelSession`),
   `pipe_windows.go` (`GetNamedPipeClientProcessId`).

## 2. Сначала то, в чём сомневаемся

По возрастанию цены. Каждая строка может опровергнуть часть устройства; если опровергла, дальше не идти.

| № | Сомнение | Как проверить | Успех | Цена |
|---|---|---|---|---|
| 1 | Логика службы после всех правок: блокировка только при выбранном или неизвестном exit node, `off` без записи, остаток, SSH, потерянный владелец | `cd go && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./internal/tunservice` | проходит | секунды |
| 2 | То же на подделке Windows; правила WFP | `cd go && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./internal/tunwin ./internal/wfpblock ./internal/vmonly` | проходит | секунды |
| 3 | Патчи: вызов службы до смены состояния, отказ рядом с чужим клиентом, владелец на обеих системах | `cd build/ts-src && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 -run 'ExitGate\|ExitGuard\|RefuseOtherClients\|Daemons' ./cmd/tailscaled ./net/tsdial` и `… -run 'LocalAPIOwner\|ExitGuard' ./ipn/ipnlocal`, `… -run 'TailSocksOwner\|CheckOwnerBySystem\|OnWindows\|NonWindows\|BlockWhile' ./ipn/ipnserver` | проходят | минуты (сборка) |
| 4 | Тесты ловят поломку. По одной, вернуть: в `block.go` `level` убрать ветку `s.exit.None`; в `once` убрать `forgetExit`; в `Off` вернуть `return err` при несохранённом; в `checkOwner` убрать `goos != "windows"`; в `tsdial.SetPrefs` вызвать `Gate` после `setState` | те же команды | падают `TestExitNode`, `TestExitNodeForgottenWithoutKillSwitch`, `TestOffNotSavedUnblocks`, `TestCheckOwnerBySystem`, `TestExitGuardGate` | минуты |
| 5 | Ядро Linux принимает правила и видит удаление | сборка набора и `tunservice.test` в `lin-tun` от пользователя и root (набор для ВМ (не публикуется), раздел 3 до `prove.sh setup`) | `TestNFT` проходит от root | ВМ, минуты |
| 6 | **TUN вообще работает под блокировкой** (метка и сокет root у `tailscaled`, DHCP, ND; запрос `exit-node` по сокету; вход владельца в LocalAPI) | `prove.sh setup`, затем `prove.sh working` | `PASS working` и `PASS working-control`. Если нет — устройство блокировки или патчи 82/84 неверны, остальные случаи бессмысленны | ВМ, минуты |
| 7 | Блокировка после сбоя и порядок при выборе exit node | `prove.sh crash down gate` | `PASS crash`, `PASS tailscaled-cannot-start`; для `gate` сравнить вручную время `block: on` в журнале со строками `tailscaled` | ВМ |
| 8 | Вызовы WFP и pipe вообще работают | набор для ВМ (не публикуется), шаги 1 и 2 в ВМ Windows | оба проходят | ВМ Windows |
| 9 | В Windows `tailscaled` дозванивается до pipe службы, а служба узнаёт его по токену и PID; фильтры туннеля исчезают с процессом службы | шаг 7 там же, с поправками ниже | exit node выбирается; после `taskkill /F` службы `tailsocks-service block` не показывает фильтров туннеля, блокирующие на месте | ВМ Windows |

## 3. Полная проверка

`CARGO_BUILD_JOBS=2 GOFLAGS=-p=2 nice -n 10 scripts/check.sh` — один раз, запускает координатор на объединённом
дереве. `TestDaemonCheckIsTheSame` упадёт, если дерево собрано без патча 83.

## 4. ВМ

**Linux, `lin-tun`:** все случаи `prove.sh` и три перезагрузки, команды и таблица — в
набор для ВМ (не публикуется) Новое после решений автора: `disk_full` ждёт, что
`off` на полном диске снимает блокировку и говорит «не сохранено»; `owner` проверяет, что SSH включает только
root. Не написан случай «остаток после падения» (`ErrLeftover`) с настоящим процессом: проверен только тестом.

**Windows:** шаги 1–9 из набор для ВМ (не публикуется) Поправки к ним после
объединения, сами шаги не переписаны:

- патч владельца теперь `82`, тест ядра тот же (`TailSocksOwner`);
- шаг 7: блокировка появляется не «в течение секунды после выбора exit node», а **до** того, как выбор
  подействует; без exit node её нет, и после падения `tailscaled` без exit node её тоже нет. Контроль: выключить kill
  switch;
- LAN при блокировке закрыта всегда, «allow LAN access» ничего не меняет;
- удалённый чужой программой фильтр возвращает общая служба за 5 с и пишет это в `block_note` статуса, а не
  только в журнал;
- после `taskkill /F` службы: `tailscaled.exe` завершается сам, фильтров туннеля нет, блокировка стоит, служба
  после перезапуска Windows не уходит в `conflict`;
- служба падает не молча и не насовсем (набор 8: упала на «kill switch выкл/вкл подряд», блокировка осталась
  наполовину): шаг 3 — `sc.exe qfailure`, шаг 5.3 — Windows сама запускает службу через 2 с, шаг 7 — проверка
  «kill switch выкл/вкл подряд». На Mac это ловят `TestKillSwitchOffOn`, `TestPanicIsLogged`, `TestPanicInRequest`,
  `TestBlockFirstAfterUnexpectedEnd`, `TestBlockComesBackAfterGivingUp` (`tunservice`), `TestRecovery` и
  `TestKillSwitchOffOnWithTheService` (`tunwin`). Причина падения в наборе 8 не найдена: NOT CHECKED, см. шаг 7.

**Windows, патч 88** (после шага 2, в той же одноразовой ВМ; другая ВМ — только локальная сеть, без интернета):

1. **Сокеты, без службы.** Тест ядра, собранный на Mac (архитектура — как у ВМ):
   `cd build/ts-src && GOOS=windows GOARCH=arm64 GOFLAGS=-p=2 nice -n 10 go test -c -o ../tsdial.test.exe ./net/tsdial`.
   В ВМ нужен второй адаптер с адресом и **без маршрута** к другой ВМ. Там — слушатель TCP и эхо UDP на одном порту
   и запись всего трафика. Задать `TAILSOCKS_VM_PEER=IP:ПОРТ` и `TAILSOCKS_VM_TUNNEL=имя адаптера`, запустить
   `tsdial.test.exe -test.v -test.run "TunnelBindRealSocket|VMTunnelSockets"`. Обычные TCP и UDP проходят до и после
   (контроль), сокеты туннеля — нет, и в записи их нет **ни с каким адресом отправителя**. IPv4 и IPv6 отдельно.
   Пропуск теста — NOT CHECKED.
2. **Опция и адрес по отдельности.** Повторить п. 1, убрав в `tunnelDialer` `LocalAddr`; вернуть его и убрать вызов
   `sys.bind`. Записать оба результата: это ответы на «NOT CONFIRMED» из TUN.md, а не проверка патча.
3. **Вся защита.** Локальный control; exit node и адрес публичного DoH — на другой ВМ. Kill switch включён, exit
   node выбран. Убрать из системы маршруты туннеля в интернет (IPv4 и IPv6) или занять их другим адаптером, потом
   спросить имя через `100.100.100.100`. **Контроль: ядро без патча 88** — в записи есть прямое соединение на 443.
   Если его нет, NOT CHECKED. С патчем его нет, ошибка видна. Вернуть маршруты: DoH снова работает. То же для
   peerAPI (Taildrop).
4. **После соединения.** Убрать маршрут посреди передачи Taildrop: мимо туннеля пакетов нет (контроль — ядро без
   патча 88). Потом включить у туннеля `weakhostsend` для IPv4 и IPv6: новые соединения отклоняются с этой причиной.
   Старое соединение не закрыто: записать, куда оно идёт. Вернуть `weakhostsend=disabled`.
5. **Фильтр `stray` отдельно.** Ядро без проверки `WeakHostSend` и без `sys.bind`, но с `LocalAddr`; `weakhostsend`
   включён, маршрут занят. **Контроль: служба без `stray`** — в записи есть пакет с адресом туннеля. С фильтром его
   нет. Если пакета нет и в контроле, фильтр NOT CHECKED. Добавить и убрать чужой фильтр WFP во время обычной
   передачи: не обрывается ли она (`FWP_EMPTY`).
6. **Что должно работать:** control, DERP, прямые соединения, portmapping, loopback, свои адреса, Serve со своего
   компьютера, `100.100.100.100`. Сон, новый адаптер с тем же GUID, туннель только с IPv4 и только с IPv6. После
   `reset` в `netsh wfp show filters` нет фильтров TailSocks, `stray` тоже.

**Чего ни одна ВМ не покажет:** см. «Открыто» в TUN.md.

## Поиск через DNS сети (патч 96)

**Проверено 2026-12-01 (`core-next`):** все 56 патчей ложатся точно, всё собирается, `vet` чист на трёх системах, тесты
на моделях и ядра проходят с `-race`, фаззинг разбора ответа — минута без сбоев. Пойманы **44 поломки из 44**; одну
сначала пропускал тест: ему хватало любой ошибки, теперь нужна причина. В `lin-tun` от root `TestNFTLookup` (исключение
закрывает само ядро) прошёл 5 раз из 5, а `prove.sh lookup` с настоящими пакетами — все четыре проверки.
**NOT CHECKED:** весь путь на двух ВМ и всё в Windows. Ниже — исходный план. Устройство —
[TUN.md](TUN.md#последний-резерв-спросить-dns-текущей-сети-патч-96). По порядку; если шаг не прошёл, дальше не идти.

1. Дерево с патчем 96 (`scripts/build-daemon.sh`), потом `schema/v1.json` через тест Go: добавятся только поля
   `control_lookup`, `lookup_note`, `lookup_after` и запрос 67.
2. vet, по одной системе:
   ```bash
   cd go && for os in darwin linux windows; do GOOS=$os GOFLAGS=-p=2 nice -n 10 go vet ./internal/netask ./internal/tunservice ./internal/tunwin ./internal/wfpblock ./cmd/tailsocks-lookup ./cmd/tailsocks-service || break; done
   ```
   ```bash
   cd build/ts-src && for os in darwin linux windows; do GOOS=$os GOFLAGS=-p=2 nice -n 10 go vet ./cmd/tailscaled ./control/controlclient ./control/ts2021 ./ipn/ipnlocal ./net/controladdr ./net/dnscache || break; done
   ```
   Где вероятнее всего не соберётся: `tunwin/lookup_windows.go`, `wfpblock/lookup_windows.go`, `native.go` и
   `real_windows_test.go`, `tailsocks-lookup/main_linux.go`, `lookup_linux.go` (`parseRoute`), `block_lookup_linux.go`.
3. Тесты на моделях:
   ```bash
   cd go && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./internal/netask ./internal/tunservice ./internal/tunwin ./internal/wfpblock ./cmd/tailsocks-lookup && GOFLAGS=-p=2 nice -n 10 go test -count=1 -run '^$' -fuzz FuzzParse -fuzztime 60s ./internal/netask
   ```
   ```bash
   cd build/ts-src && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 -run 'Lookup|OnlyAttempts|Candidates|ControlAddress|LastAddress|Remember|ServiceBlocks' ./net/dnscache ./control/controlclient ./ipn/ipnlocal ./cmd/tailscaled
   ```
   ```bash
   cd build/ts-src && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./net/controladdr
   ```
   Что они проверяют: `TestLookupsAtOnce` (сразу несколько поисков, служба отказывает), `TestLookupIsOff` (всё как с 95),
   `TestLookupOrder` (сроки и порядок: после новой неудачи первым идёт запомненный адрес), `TestOnlyAttempts` и
   `TestControlLookup` (оба вида ping без Noise не получают ничего, а `/key` и Noise получают),
   `TestControlLookupLinkChange` (смена сети), `TestEndedAttempt` (попытка закончилась, пока ждала службу),
   `TestLookupStops` и `TestLookupWithoutClient` (смена сети и закрытое соединение прекращают поиск: блокировка на
   месте, ограничение действует; медленный поиск при открытом соединении не прерывается), `TestNativeLayout` и `TestNativeFilter` (структуры WFP).
4. Прослойка, CLI и страница TUN: `go test ./internal/protocol ./internal/server ./cmd/tailsocks`, потом тесты
   `screens::tun` (`the_lookup_in_the_networks_dns`).
5. Поломки: `nice -n 10 python3 scripts/break-tests.py lookup` (44 строки) и таблица ниже.
6. **ВМ Linux:** `tunservice.test` от root (`TestNFTLookup`, около 15 с: ядро само закрывает исключение), тесты
   `TestLookupRules`, `TestParseRoute`, `TestIsCard`, `TestOnlyRoot` от пользователя, затем `prove.sh lookup`. Без
   блокировки контроль должен увидеть **каждого** отправителя отдельно: программу, root, пользователя, системный DNS,
   порт 853 и другой сервер. Иначе `lookup` — NOT CHECKED, а всё, что вышло при блокировке, — FAIL в любом случае.
   Отказы в правах проверяются отдельно, по тексту ошибки: `lookup-user-mark` и `lookup-user-program` (эти двое ничего
   не отправляют и без блокировки). У `lookup-user-namespace` есть дорога наружу и свой контроль. Если создать
   такое пространство имён нельзя (например, в Ubuntu мешает AppArmor), это NOT CHECKED.
7. **Весь путь, две ВМ Linux с обычной сетевой картой (virtio), без интернета.** На второй ВМ — DHCP, DNS с журналом,
   Headscale или `labcontrol` под именем и запись трафика. Проверить с systemd-resolved, затем с NetworkManager без него.
   Войти, выбрать exit node, чтобы появилась запись патча 95. Остановить exit node и дать control-серверу другой
   адрес. Проверить:
   - с выключенной настройкой (**контроль**) DNS не видит вопросов, и имя не находится;
   - с включённой: сначала попытка по старому адресу, затем только A и AAAA этого имени, связь вернулась, а в
     следующие 10 минут вопросов нет, даже после `kill` `tailscaled` и службы;
   - DNS молчит, и во время поиска меняется сеть (другой адрес адаптера): программа сразу завершилась, исключения нет,
     `block` = `on`, до конца 10 минут вопросов нет. Записать, сколько прошло до остановки и какие пакеты успели уйти.
     Повторить в Windows (п. 8): там соединение — pipe, и это NOT CHECKED;
   - сервер с другим ключом по новому адресу получает только `/key` (а если ключ уже был известен — ничего внутри Noise);
   - DNS в subnet route, два адаптера с одинаковой метрикой, VPN с маршрутом по умолчанию, мост вместо
     карты: вопроса нет, причина в `lookup_note`;
   - программа работает от `nobody` без прав (`/proc/PID/status`: `Uid`, `CapEff`), и после `kill -KILL` службы
     завершается. Строгий `rp_filter` (`=1`): записать, приходит ли ответ.
8. **ВМ Windows** (после шага 2 из набор для ВМ (не публикуется)). Нужна вторая ВМ с DNS и
   записью, как в п. 7:
   - `TestRealNative` в `read-only.cmd`: ID полей и слоёв и ID программы те же, что у `wf`. Windows считает дескриптор
     верным, и длина совпадает. Этот тест ничего не меняет;
   - `TestVMLookup` в `vm-changes.cmd` **действительно добавляет** оба фильтра. Без флага, метки ВМ или прав администратора
     он пропускается и пишет NOT CHECKED. Проверяет, что фильтры исчезают после `CloseLookup`, после закрытия одной только
     сессии и после наших `Install` и `Remove` во время поиска. **Открытый вопрос:** могут ли `Install` и `Remove` из
     **другой** сессии WFP удалить фильтры открытой динамической сессии. Если нет, тест не пройдёт (`CANNOT delete`). Тогда
     надо исправить и `SetTunnel`: он всегда удаляет фильтры туннеля из другой сессии. Что фильтры пропускают только
     `LocalService`, этот тест не проверяет, для этого следующие пункты;
   - во время поиска в `netsh wfp show filters` два фильтра `lookup`, после него ни одного, и после
     `taskkill /F` службы во время поиска — тоже. Чтобы успеть, DNS не отвечает, программа ждёт до 8 с;
   - в это время `tailsocks-lookup.exe` от обычного пользователя и от LocalSystem и другая программа от
     `LocalService` (`nslookup` в задании планировщика) не могут обратиться к порту 53 этого сервера. **Контроль:** с
     выключенной блокировкой их видит запись;
   - программа запускается от `LocalService` (Диспетчер задач). **Это главное сомнение:** вход `LogonUser`, запуск
     без консоли и права `LocalService` на папку. Если не запускается, причина видна в `lookup_note`, и поиска нет;
   - весь путь из п. 7, через Wi-Fi или Ethernet. `vEthernet` с маршрутом по умолчанию должен дать отказ с причиной.

**Поломки, которые нельзя сделать через `break-tests.py`** (по одной, вернуть):

| Поломка | Должен упасть |
|---|---|
| `lookupRules`: без `MetaKeySKUID`, без метки или с портом 853 | `TestLookupRules` (ВМ Linux) |
| `lookupRules`: правила после запрета DNS (`slices.Insert(…, 6, …)`) | `TestLookupRules` (ВМ Linux) |
| `addLookupSets`: без `Timeout` | `TestNFTLookup` (ВМ Linux, root) |
| `Blocking`: таблица поиска подходит всегда | `TestNFTLookup` (ВМ Linux, root) |
| `onlyRoot`: не проверять права файла | `TestOnlyRoot` (ВМ Linux) |
| `ts2021/client.go`: убрать проверку ошибки от `try.Connected` | `TestControlLookup/another_key_was_known` |
| `ts2021/client.go`: убрать `try.Failed` | `TestControlLookup/Noise_fails` |
| `ts2021/client.go`: `chd.Dial(ctx)` вместо `chd.Dial(try.Context(ctx))` | `TestControlLookup` |
| `lookup_windows.go`: `sd.Length()+20` вместо `sd.Length()` | `TestRealNative` (Windows) |
| `openSession`: без `fwpSessionDynamic` | `TestVMLookup` (ВМ Windows) |
| `tailsocks-lookup`: убрать `drop()` | п. 7, проверка прав по `/proc` |
| `tun.rs`: включать без вопроса | `the_lookup_in_the_networks_dns` |
| CLI: `control-lookup on` без `--yes` | `TestTUN` |

## macOS

**Шаги Б1–Б9 запускались 2026-12-01 в `mac-tun`** (macOS 27.2, arm64, 56 патчей), кроме перечисленного ниже. Ниже
остался исходный план. Устройство — [TUN.md, «macOS: служба и блокировка»](TUN.md#macos-служба-и-блокировка).

### Результаты, 2026-12-01

В этой таблице «вышло» — запрос к слушателю на Mac от пользователя и от root, без входа: exit node `100.64.0.99`
выбран, но недоступен. Настоящий вход — в следующей таблице.

| Шаг | Результат |
|---|---|
| 1 | прошёл. Имена anchor печатаются как `com.apple/ИМЯ`; для отсутствующего anchor — `DIOCGETRULES: Invalid argument` и код 0 |
| 2 | прошёл. pf принял 21 правило (с LAN — 27), `from (utun842)` тоже, хотя интерфейса ещё не было. Чужое не изменилось |
| 3 | прошёл: наружу вышел только root с нашей группой. Не установились соединения root с группой 0, пользователя и пользователя с нашей группой. Без блокировки прошли все три проверенных варианта. Слушатель видел то же |
| 4, 5 | прошли. Вместо нового пользователя — `_www`, временно в `admin` |
| 6, 6а | на карте ВМ 0 пакетов (без kill switch: 11 TCP, 3 DNS, 2 ICMPv6). Занятая группа: блокировка и правила остались, новый `tailscaled` не запустился, причина в статусе. Владелец в группе: не запустился, причина в статусе, но команда `on` ответила 0. Exit node не был выбран, поэтому блокировки не было |
| 7 | `KILL` службы: тот же `tailscaled`, не вышло. `bootout`: 21 правило на месте, не вышло |
| 7, перезагрузка | за 60 с 0 из 46 попыток, без kill switch 269 из 269. `block: on` через 5 с после старта системы |
| 8 | `pfctl -d` и сброс наших правил: служба вернула их; до этого вышло 10 и 12 попыток из 40 |
| 8, `pfctl -f /etc/pf.conf` | наши правила на месте, не вышло |
| 8, `pfctl -F all` | **трафик выходит.** Наши 21 правило остались, но основной набор пуст. План ждал `on`, на деле `unknown` и причина: чужой основной набор служба не заменяет. После `pfctl -f /etc/pf.conf` снова `on` |
| 8, чужой основной набор; 8а, чужое правило или anchor раньше нашего | **трафик выходит**, статус `unknown` и причина. Контроль: anchor после нашего не мешает |
| 8б, `set skip on en0` | **трафик выходит**; `pfctl -v -s Interfaces` показывает `en0 (skip)`. Теперь служба это видит и пишет `unknown` за ~2 с. Контроль `lo0` — `on` |
| 8, чужой `pfctl -E`; 9 | прошли: чужой номер остался. `off`, `take`, `reset` и аварийная команда открывают выход |

**Настоящий вход и exit node** (сервер входа с DERP и exit node — обычные программы на Mac; серверы Tailscale не
участвуют). Через exit node — порт, к которому подключился его процесс. «Мимо» — пакеты на карте ВМ.

| Случай | Через exit node | Мимо |
|---|---|---|
| без kill switch и exit node (контроль) | — | 6 |
| с kill switch | да | 0 |
| `KILL` `tailscaled`, попытки сразу | да, после автоперезапуска. Exit node остался выбран | 0 |
| потерян `tailscaled.state` после входа | нет, нужен вход; блокировка и причина в `warning` | 0 |
| файл вернули | да, без нового входа | 0 |
| `KILL` без kill switch (контроль) | да, после перезапуска | 4 |
| сайт по имени и DNS: работа, `KILL`, `off` и `on` | открывается (200), DNS отвечает | DNS 0, 1.1.1.1 0, HTTP 0 |
| то же с выключенным TUN (контроль) | — | DNS 3, 1.1.1.1 1, HTTP 12 |
| выход из аккаунта при выбранном exit node | `tailscaled` сообщает, что exit node не выбран: `block: off` | не измеряли |
| перезагрузка | блокировка и exit node вернулись сами, сайт открылся | 0, **но и без kill switch 0: ничего не доказывает.** Проба началась через 10–12 с после старта |

Под блокировкой выходил и сам `tailscaled`: 14 TCP- и 99 UDP-пакетов по его правилам.

**TUN через прослойку и CLI, второй прогон** (01.12, `mac-tun`, патчи 98 и 99, та же тестовая сеть). Приложение отправляет
те же запросы. Само окно в ВМ не открывали. «Мимо» — DNS / HTTP / `198.51.100.80` на карте ВМ.

| Случай | Сайт | Мимо |
|---|---|---|
| вход есть, exit node нет (контроль) | открылся | 11 / 6 / 3 |
| exit node выбран через `tun.exit_node` | открылся | 0 / 0 / 0 |
| `KILL` `tailscaled`, сразу и после перезапуска | открылся | 0 / 0 / 0 |
| `tun disconnect` (блокировка стоит), потом `connect` | не открылся, потом открылся | 0 / 0 / 0, пока отключено |
| потерян `tailscaled.state` | не открылся, `warning_code: exit_node_lost` | 0 / 0 / 0 |
| **вход под блокировкой** и новый выбор | открылся, код исчез | 0 / 0 / 0 |

- Вход по ссылке тестового сервера. Без сервера войти нельзя, и ни один сервер до входа не задан. На другой сервер без
  выхода не пустило, но потому, что аккаунт уже подключён. Совет сначала выйти в этом случае не показан.
- `--yes` обязателен для опасных действий. Другому пользователю отказано. Прослойка без `TAILSOCKS_TUN_PREVIEW` к службе не
  обращается. LAN открылась и закрылась (`block_lan`). Чужой основной набор pf — `block_code: other_program`,
  после возврата правил снова `on`. «Без exit node» и выход снимают блокировку, новый выбор её возвращает.
- **Первый прогон не считается:** тестовый сервер не сообщал, что exit node в сети (`AllOnline`). Прослойка его правильно не выбрала,
  поэтому блокировки не было. **В нём же нашли неверное предупреждение «все порты закрыты»** (исправлено в патче 99). Во
  втором прогоне его не было.
- Сразу после `tun on` сокета `tailscaled` ещё нет. Тогда команда отказывала, и её надо было повторить. **Исправлено после
  прогона:** изменения ждут до 5 с (только чтением). Совет выйти перед входом на другой сервер теперь показывается и
  подключённому аккаунту. В ВМ эти правки не проверяли.
- **NOT CHECKED:** окно приложения с настоящим TUN, вход по ключу, вход через браузер **при выбранном exit node**
  (новый вход под блокировкой был без браузера), неподтверждённый выход; пакеты во время снятия защиты, в LAN и при
  выходе не считали.

**Найдено, не исправлено: exit node в режиме прокси на Mac, где работает ещё и официальный Tailscale.** Если в
`/etc/resolv.conf` стоит `100.100.100.100`, `HandlePeerDNSQuery` считает, что это он сам, и не спрашивает никого:
`no upstream resolvers set, returning SERVFAIL`. У устройств за этим exit node нет DNS. На Android другая ветка кода. В
этих проверках exit node получил DNS от сервера входа. Без kill switch было так же, блокировка ни при чём.

**Найдено и исправлено:**
1. **Утечка во всех трёх системах (общий код службы).** Выбор exit node до входа не сохраняется на диск. После
   падения новый `tailscaled` говорил «exit node не выбран», и блокировка снималась. То же, судя по коду, даст потеря
   его файла состояния. Теперь снять exit node может только процесс, у которого он был; иначе блокировка
   остаётся, причина в `warning`. Контроль со старой службой: трафик выходит. Запускалось только на macOS.
2. Процесс macOS помнит удалённую группу (больше 7 минут), и служба зря не запускалась. Новую группу процесс
   увидел сразу. `TestVMGroup` без исправления падает.
3. `set skip on` не замечался.

**Известные ограничения:**
- Пустой чужой anchor остаётся в списке `pfctl`. Если он раньше нашего, до перезагрузки статус `unknown`, а новый
  `tailscaled` с kill switch не запускается. Правила в чужих anchor мы не читаем.
- При загрузке служба может начать раньше, чем macOS загрузит набор pf. В одном запуске она поэтому ждала 8 с.
- В том же запуске система ещё несколько секунд отвечала, что владелец входит в нашу группу, хотя группы уже не
  было. `tailscaled` запустился позже.

**NOT CHECKED:** первые секунды загрузки (проба началась позже блокировки; часы при загрузке могли сдвинуться);
вход через браузер при выбранном exit node; отдельные соединения `tailscaled` без маршрута (патч 88); шаги 3а, 6б, 10, 11 и 12; запросы DNS через `100.100.100.100` с доступом к LAN; сон, смена сети, Internet
Sharing, чужой VPN; исправление 1 в Linux и Windows на настоящей системе; Intel и
старые macOS.
Шаги А выполняются на компьютере сборки и систему не меняют. Шаги Б — **только в новой одноразовой ВМ с macOS**:
не на Mac автора и не в ВМ `s3` (она вошла в настоящий tailnet). Тесты, которые вызывают `pfctl`, сами
отказываются работать без флага, без root, без файла-метки и в ВМ `s3` (`vmonly.MacRefusal`).

### А. На компьютере сборки (по одной тяжёлой задаче, `nice -n 10`, `GOFLAGS=-p=2`)

1. `gofmt -l go` — пусто.
2. Дерево со всеми патчами (первая проверка, что `86`, `87` и новые части `82` и `83` ложатся из файлов):
   ```bash
   TAILSOCKS_ANDROID=/path/to/tailsocks GOFLAGS=-p=2 nice -n 10 scripts/build-daemon.sh
   ```
3. vet:
   ```bash
   cd go && for os in darwin linux windows; do GOOS=$os GOFLAGS=-p=2 nice -n 10 go vet ./internal/tunmac ./internal/tunservice ./internal/tunwin ./internal/vmonly ./cmd/tailsocks-service || break; done
   ```
   ```bash
   cd build/ts-src && GOOS=darwin GOFLAGS=-p=2 nice -n 10 go vet ./cmd/tailscaled ./ipn/ipnauth ./wgengine/router/osrouter && GOOS=freebsd GOFLAGS=-p=2 nice -n 10 go vet ./wgengine/router/osrouter
   ```
   Ожидаемые места ошибок (писалось без компилятора): `tunmac/host_darwin.go` (`Xucred`, `Credential`),
   `tunmac/clients_darwin.go` (поля `KinfoProc`), `tunmac/pf.go`, тесты `tunmac`, `tunservice/leftover.go`,
   `tunwin/system.go` (`Leftovers`).
4. Тесты на подделке Mac (ни `pfctl`, ни других программ они не запускают):
   ```bash
   cd go && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./internal/tunmac ./internal/tunservice ./internal/tunwin ./internal/vmonly
   ```
   `TestVM*` должны быть пропущены с «NOT CHECKED». `TestClientCheckIsTheSame` упадёт, если дерево собрано без
   новой части патча 83.
5. Тесты патчей:
   ```bash
   cd build/ts-src && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 -run 'OwnerNotAdminGroup' ./ipn/ipnauth && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 -run 'MacClients|ParseProcArgs|SkipStartCleanUp|StartCleanUpAsksTheRule|RefuseOtherClients' ./cmd/tailscaled
   ```
   ```bash
   cd build/ts-src && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 -run 'ExitRoutes|BSDRouterD3|DarwinTable|MonitorCloses' ./wgengine/router/osrouter
   ```
   **Внимание:** `TestDarwinTable` читает таблицу маршрутов компьютера, на котором запущен, а `TestMonitorCloses`
   открывает сокет маршрутов на чтение. Они ничего не меняют, но если на Mac автора нельзя и читать, запускать
   их только в ВМ (`-run 'ExitRoutes|BSDRouterD3'`).

   Патч 88 и правила к нему. Настоящий сокет в этих тестах есть только на loopback. Сначала vet, потом тесты:
   ```bash
   cd build/ts-src && for os in darwin windows linux; do GOOS=$os GOFLAGS=-p=2 nice -n 10 go vet ./net/tsdial ./cmd/tailscaled || break; done
   ```
   ```bash
   cd go && for os in darwin windows; do GOOS=$os GOFLAGS=-p=2 nice -n 10 go vet ./internal/wfpblock ./internal/tunwin ./internal/tunmac || break; done
   ```
   ```bash
   cd build/ts-src && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./net/tsdial ./net/dns/resolver && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 -run 'SetTunnelOnly|LatestError|ExitGate' ./cmd/tailscaled
   ```
   ```bash
   cd go && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./internal/wfpblock ./internal/tunmac ./internal/tunwin
   ```
6. Тесты ловят поломку. По одной, вернуть:

   | Что сломать | Что должно упасть |
   |---|---|
   | `tunmac/pf.go`, `ruleLines`: убрать ` group %d` из правила TCP | `TestRules` |
   | `pf.go`, `loadToken`: убрать сравнение `t.Boot != boot` | `TestToken` («from before a restart») |
   | `pf.go`, `Install`: убрать случай `!st.Referenced` | `TestOtherPrograms`, `TestWithTheService` |
   | `pf.go`, `enable`: не возвращать ссылку, если её не удалось записать | `TestToken` («it cannot be written down») |
   | `tunmac/system.go`, `certain`: убрать `p.Path == want` | `TestOthers`, `TestLeftovers` |
   | `tunmac/acl.go`: убрать случай `o.Mode.Perm()&0o022` | `TestCheckChain`, `TestProgramOnlyRootCanReplace` |
   | `tunmac/clients.go`, `macClients`: убрать `!p.Root` | `TestMacClients` |
   | `pf.go`, `ruleLines`: в правиле DHCP вернуть `to any port 67` | `TestRules` |
   | `pf.go`, `Install`: в конце вернуть `nil` вместо `st.Shadowed()` | `TestOtherPrograms` («rules before ours»), `TestBlocking`, `TestStatusSaysWhatIsNotKnown` |
   | `system.go`, `Blocking`: убрать проверку `st.Shadowed()` | `TestBlocking` |
   | `system.go`, `Start`: убрать вызов `groupFree` | `TestGroupMustBeOursAlone`, `TestStatusSaysWhatIsNotKnown` |
   | `system.go`, `groupFree`: убрать проверку владельца | `TestGroupMustBeOursAlone`, `TestGroupTakenLater` |
   | `system.go`, `Blocking`: при занятой группе вернуть `false` | `TestGroupTakenLater` |
   | `tunservice/service.go`, `newService`: убрать `Limited` | `TestLimits`, `TestStatusSaysWhatIsNotKnown` |
   | `tunservice/block.go`, `Reset`: заменить `s.endLeftovers()` на `error(nil)` | `TestResetEndsLeftover` |
   | `pf.go`, `ruleLines`: поставить правила для группы перед портами 53 и 853 | `TestRules` |
   | `pf.go`, `State`: не добавлять `first` в `Before` | `TestOtherPrograms` («an anchor before ours») |
   | `wfpblock/rules.go`: `weightDaemon = 15` | `TestWhatGetsOut` (одинаковый вес) и `TestShape` |
   | `wfpblock/rules.go`: убрать порт 853 | `TestWhatGetsOut` |
   | `tunwin/system.go`, `usesTUN`: убрать проверку `/firewall` | `TestOthers` (tunwin) |
   | `tunservice/block.go`, `exitNode`: убрать `s.look()` | `TestExitNodeLooksAtTheBlock` |
   | `block.go`, `look`: не смотреть второй раз после `Block` | `TestExitNodeLooksAtTheBlock` («Block says that it worked») |
   | `server.go`, `enter`: убрать `maxPerUser`; потом `maxUsers`; потом считать владельца вместе со всеми | `TestOpenConnections`, каждый раз |
   | `server.go`, `answer`: убрать `s.turn` | `TestAdministratorsDoNotQueue` |
   | `pf.go`, `ruleLines`: поставить `from (utun842)` после правил для группы, потом убрать | `TestRules`, оба раза |
   | `wfpblock/rules.go`, фильтр `stray`: `weightStray = 15`; убрать `NotLoopback`; убрать `NotNextHop` | `TestWhatGetsOut` и `TestShape`; потом `TestWhatGetsOut` оба раза |
   | `wfpblock/rules.go`, `Tunnel`: добавлять `stray` последним | `TestTunnel`, `TestIDs` |
   | `ts-src/net/tsdial/tsdial.go`: убрать вызов `dialRouted` | `TestTunnelOnly`, `TestTunnelOnlyOwnUnknown` |
   | там же, `dialPeerAPI`: вернуть `d.getPeerDialer().DialContext(ctx, network, addr)` | `TestTunnelOnly` (случаи peerAPI) |
   | `tunnel_only.go`, `tunnelDialer`: убрать `LocalAddr`, потом второй поиск интерфейса | `TestTunnelDialer`, оба раза |
   | `tunnel_only.go`, `dialRouted`: без маршрута сразу `SystemDial` | `TestTunnelOnly` («not this route yet») |
   | `tunnel_only.go`, `dialRouted`: не спрашивать `whose` | `TestTunnelOnly` («a subnet that looks like the LAN…») |
   | `tunnel_only.go`, `dialForTunnel`: убрать ветку `isOwn`, потом `!g.Enforcing()` | `TestTunnelOnly` («this node», «no exit node») |
   | `exit_guard.go`, `closeRefused`: вернуть прежнее условие | `TestTunnelOnlyEndsEarlierConnections` |
   | `tunnel_only.go`, `trackUnbound`: убрать проверку `Enforcing` | тот же тест, конец |
   | `cmd/tailscaled/tunnel_only.go`, `needsTunnelOnly`: всегда `true` | `TestSetTunnelOnly` |
   | `ts-src/ipn/ipnauth/tailsocks_owner.go`: всегда `return lookupAdmin(uid)` | `TestOwnerNotAdminGroup` |
   | `ts-src/cmd/tailscaled/tailscaled.go`: убрать `if !skipStartCleanUp(…)` вокруг очистки | `TestStartCleanUpAsksTheRule` |
   | `ts-src/…/exitroutes_darwin.go`, `removeHalvesLocked`: удалять без `ownsRoute` | `TestExitRoutesOtherVPN` (**[догадка]**, тесты прототипа) |

### Б. В одноразовой ВМ

Образ — тот же, что у S3 (если он уже в кэше `tart`; качать заново только с согласия автора), **новая** ВМ:
`tart clone ghcr.io/cirruslabs/macos-golden-gate-vanilla:latest mac-tun`. Сборка на компьютере сборки, в общую
папку ВМ: `build/bin/darwin-arm64/tailscaled` и
```bash
cd go && GOFLAGS=-p=2 nice -n 10 go build -trimpath -o ../build/mac-tun/tailsocks-service ./cmd/tailsocks-service && GOFLAGS=-p=2 nice -n 10 go test -c -o ../build/mac-tun/tunmac.test ./internal/tunmac
```
Команды вводятся в окне ВМ, не по SSH: связь может пропасть вместе с блокировкой. Для шагов с соединениями на
компьютере сборки нужен слушатель на адресе сети ВМ, например `python3 -m http.server 8099 --bind АДРЕС`; ниже это
`ХОСТ:8099`.

Каждый шаг: что делаем → что должно быть → **контроль** (то же без нашей защиты должно дать другой результат).

0. **Метка и снимок.** `ls /var/tmp/tailsocks-s3` — нет такой папки (иначе это `s3`, остановиться).
   `sudo sh -c 'echo tailsocks-s2-disposable-vm > /etc/tailsocks-disposable-vm'`. Снимок в файл: `sudo pfctl -s info`,
   `sudo pfctl -s rules`, `sudo pfctl -s References`, `sudo pfctl -a '*' -s rules`, `netstat -rn`, `scutil --dns`,
   `ls -la /etc/resolver`, `ifconfig -l`. Тесты скопировать в `/tmp/t` (0755), чтобы их мог запустить и другой
   пользователь.
1. **Сначала сомнения: что печатает `pfctl`.** `sudo /tmp/t/tunmac.test -test.v -test.run TestVMOutputs -tailsocks-vm-changes`.
   Отдельно проверить список `pfctl -a com.apple -s Anchors`: одно имя в строке, с `com.apple/` или без него. После шага
   2 в списке есть наш anchor. Если он выглядит иначе, исправить `anchorsBefore`, иначе TUN с kill switch не запустится.
   Проходит; в выводе — настоящие тексты `pfctl` (сохранить: по ним правятся разборщики и подделка в
   `fake_test.go`, особенно текст для отсутствующего anchor и строка `Token`). Контроль: без флага тест пропущен.
   **Если не проходит, дальше не идти.**
2. **pf принимает наши правила и ничего чужого не меняется.** `… -test.run TestVMBlock -tailsocks-vm-changes`.
   Проходит; в выводе правила так, как их печатает pf. Здесь же видно, принимает ли pf `from (utun842)`, **пока
   `utun842` нет** (до запуска проверить `ifconfig utun842`). Если нет, дальше не идти: блокировка не встанет.
3. **Правила действуют, и пропускают только root с нашей группой.** `… -test.run TestVMWhoGetsOut -tailsocks-vm-changes -tailsocks-vm-peer=ХОСТ:8099`.
   Проходит. Это проверяет сразу три догадки: ядро выполняет anchor под `com.apple/*`; pf сопоставляет группу
   сокета; `block` действует на обычные соединения. Контроли внутри теста: без блокировки проходят все; с ней
   не проходят root с группой 0, пользователь 501 и пользователь 501 с нашей группой. **Не проходит — устройство
   блокировки неверно, остальное бессмысленно.**
   **3а. Порт 68 и DHCP.** От обычного пользователя, без блокировки: `nc -u -p 68 ХОСТ 67` (на хосте `nc -ul 67`
   от root) — записать, удалось ли занять порт 68 (догадка: да, если его не держит система). С блокировкой
   (`TestVMBlock` оставить нельзя, поэтому после шага 6): тот же `nc` на `ХОСТ` **не проходит**. Оставить ВМ с
   блокировкой дольше половины срока аренды DHCP (`ipconfig getpacket en0`, `lease_time`) и проверить, что адрес
   остался: продление напрямую серверу закрыто, должно сработать широковещательное.
   **3б. Группа.** `dscl . -list /Users PrimaryGroupID` — записать вывод (его читает `usersWithGroup`; у каждой
   строки должно быть число). `dscl . -read /Groups/x` не нужен.
4. **Служба и права.** Установить:
   ```bash
   sudo install -d -o root -g wheel -m 755 /Library/PrivilegedHelperTools/TailSocks && sudo install -o root -g wheel -m 755 tailscaled tailsocks-service /Library/PrivilegedHelperTools/TailSocks/ && sudo install -d -o root -g wheel -m 700 "/Library/Application Support/TailSocks/tun" && sudo install -o root -g wheel -m 644 io.github.bropines.tailsocks-desktop.tun.plist /Library/LaunchDaemons/ && sudo launchctl bootstrap system /Library/LaunchDaemons/io.github.bropines.tailsocks-desktop.tun.plist
   ```
   Дальше `S=/Library/PrivilegedHelperTools/TailSocks/tailsocks-service`. `$S status` работает. `$S on` — отказ
   (нет владельца). **`$S take $(id -u)` без `sudo` — отказ, хотя пользователь `admin` в группе `admin`.** С `sudo`
   — работает. Создать второго пользователя (`sudo sysadminctl -addUser other -password …`, тоже в `admin`):
   `sudo -u other $S off` — отказ, `sudo -u other $S status` — работает. `sudo $S off` — отказ (root не владелец).
   **Канал администратора.** `ls -l /var/run/tailsocks` — `admin.sock` с режимом 0600. От `other`:
   `nc -U /var/run/tailsocks/admin.sock` — отказ, а к `service.sock` подключиться можно (контроль). От `other` открыть 8 молчащих
   подключений (`for i in 1 2 3 4 5 6 7 8; do (sleep 30 | nc -U /var/run/tailsocks/service.sock) & done`). `$S status`
   от `other` — ошибка `busy`, а у владельца и у root работает. Через минуту работает и у `other`. С этими
   подключениями выбрать exit node: `tailscaled` продолжает работать.
   Контроль прав на файлы: `sudo chmod 775 /Library/PrivilegedHelperTools/TailSocks`, `$S on` → состояние
   `waiting`, через полминуты `failed`, причина «only root can replace», процесса `tailscaled` нет; вернуть `755`.
5. **Запуск без входа в tailnet.** `$S on` → `running`; `ifconfig utun842` есть; PID из
   `sudo cat "/Library/Application Support/TailSocks/tun/run.json"`; `ps -o pid,uid,gid,command -p PID` — uid 0,
   gid 842842. LocalAPI (`T="…/tailscale --socket=/var/run/tailsocks/tailscaled.sock"`, нужен собранный `tailscale`):
   владелец — `$T status` и `$T set --hostname=x` работают; `sudo -u other $T status` работает, **`sudo -u other $T set --hostname=y` — отказ**
   (без патча 82 прошло бы: `other` в группе `admin`); `sudo $T set --hostname=z` работает.
6. **Блокировка без входа.** `$S off`, `$S kill-switch on`, `$S on`. Статус: `block: on` (exit node неизвестен).
   `curl -m 5 http://ХОСТ:8099/` — не проходит и от пользователя, и с `sudo`. `ping6`/IPv6 при наличии — тоже.
   `dig @1.1.1.1 example.com +time=3` — не проходит. `$T status` показывает ссылку для входа или «NeedsLogin»
   без ошибки связи: сам `tailscaled` наружу выходит (если нет — см. «Открыто» о control). Контроль:
   `$S kill-switch off` → `curl` проходит.
   **6а. Статус, группа и DNS через `tailscaled`.** `$S status` до `take` уже показывает `limits` с десятью кодами.
   Занять группу: `sudo dseditgroup -o create -i 842842 tsgrouptest` → за ~70 с в `block_note` — имя группы,
   `block` остаётся `on`, `sudo pfctl -a com.apple/000.TailSocks -s rules` не изменился; `sudo kill -KILL PID` →
   новый `tailscaled` не запускается, причина в статусе, `curl` не проходит. `sudo dseditgroup -o delete tsgrouptest`,
   `$S on` → работает. Контроль владельца: `sudo dseditgroup -o create -i 842842 g2`, добавить владельца, `$S off`,
   `$S on` → отказ с причиной; удалить группу. **DNS:** при `block: on` (exit node неизвестен или выбран и
   недоступен) на хосте `sudo tcpdump -ni ИНТЕРФЕЙС_ВМ 'port 53 or port 853'`, в ВМ `dig @100.100.100.100 example.com +time=3`
   — на хосте **не должно быть** запросов от ВМ. Повторить с «allow LAN access» и DNS-сервером на хосте: из-за него
   это правило и появилось. Контроль: `$S kill-switch off`, тогда запросы видны, иначе NOT CHECKED. То же повторить на
   Linux и Windows. Прочитать `sudo pfctl -a com.apple/000.TailSocks -s rules`: четыре правила `block` для портов 53 и 853 и два для
   адресов `utun842` стоят до правил с группой.
   **6б. Соединения `tailscaled` без маршрута в туннель (патч 88). Утечки быть не должно**, но контроль обязан её
   показать. Для Windows — список в разделе 4. Нужен exit node из локального стенда, не из настоящего tailnet. Без
   стенда вся защита NOT CHECKED, одной проверки сокетов мало.
   - **Сокеты, без службы.** Тест ядра:
     `cd build/ts-src && GOFLAGS=-p=2 nice -n 10 go test -c -o ../mac-tun/tsdial.test ./net/tsdial`. В ВМ — интерфейс с
     адресом и без маршрута к хосту, на хосте — слушатель TCP, эхо UDP на том же порту и `tcpdump`. Запустить
     `TAILSOCKS_VM_PEER=ХОСТ:ПОРТ TAILSOCKS_VM_TUNNEL=интерфейс ./tsdial.test -test.v -test.run 'TunnelBindRealSocket|VMTunnelSockets'`.
     Обычные TCP и UDP проходят до и после (контроль), привязанные — нет, и в `tcpdump` их нет **ни с каким
     адресом**. IPv4 и IPv6 отдельно. Для ответа о самой `IP_BOUND_IF` повторить без `LocalAddr`, потом без `sys.bind`.
   - **Вся защита.** Занять `0.0.0.0/1` другим туннелем (`utun100` в ВМ), чтобы D3 показал «belongs to utun100».
     Глобальный DNS tailnet — публичный сервер DoH, в стенде его адрес обслуживает хост. Спросить имя через
     `100.100.100.100`. **Контроль: ядро без патча 88** — хост видит прямое соединение на порт 443. Если нет, NOT
     CHECKED. С патчем его нет, ошибка видна. Вернуть маршрут: DoH снова работает. То же для peerAPI (Taildrop),
     `128.0.0.0/1` и обоих маршрутов IPv6.
   - **Правила pf отдельно.** Ядро без `sys.bind`, но с `LocalAddr`, маршрут занят. **Контроль: служба без двух правил
     `from (utun842)`** — в `tcpdump` есть пакет с адресом туннеля. С правилами его нет, а их счётчики растут
     (`sudo pfctl -a com.apple/000.TailSocks -v -s rules`). Если пакета нет и в контроле, правила NOT CHECKED.
   - **После соединения.** Занять маршрут посреди передачи Taildrop и посреди ответа Serve своему серверу в системе:
     мимо туннеля пакетов нет (контроль — без патча и без правил). Выбрать exit node во время передачи, начатой без
     него: она прерывается.
   - **Что должно работать:** control, DERP, прямые соединения, portmapping, loopback, свои адреса, Serve со своего
     компьютера, `100.100.100.100`, LAN с «allow LAN access». Туннель только с IPv4 и только с IPv6, сон, `utun842`
     исчез и вернулся с другим номером.
7. **Сбои при блокировке** (`kill-switch on`, `on`). `sudo kill -KILL PID` (из `run.json`) → `curl` не проходит,
   через секунды новый PID. Убить службу (`sudo launchctl print system/io.github.bropines.tailsocks-desktop.tun | grep 'pid ='`,
   `sudo kill -KILL`) → launchd запускает её снова, PID `tailscaled` **тот же**, `curl` не проходит (проверяет
   догадку о своей сессии). `sudo launchctl bootout system/io.github.bropines.tailsocks-desktop.tun` → `tailscaled`
   остановлен, **`curl` не проходит**, `sudo pfctl -a com.apple/000.TailSocks -s rules` показывает правила. Запустить
   снова (`bootstrap`). Перезагрузить ВМ: после входа `sudo pfctl -s info` — Enabled, `block: on`. **Окно в начале
   загрузки этим не измерено: NOT CHECKED.**
8. **Чужие изменения pf.** При `block: on`:
   - `sudo pfctl -d` → за ~5 с `sudo pfctl -s info` снова Enabled, в `block_note` — «put back». Записать, сколько секунд `curl` проходил.
   - `sudo pfctl -a com.apple/000.TailSocks -F rules` → правила возвращаются, `block_note`.
   - `sudo pfctl -f /etc/pf.conf` → **записать, остался ли наш anchor** (догадка: остался); в любом случае через 5 с `block: on`.
   - `sudo pfctl -F all` → записать, что пропало; через 5 с `block: on`.
   - `echo 'pass all' | sudo pfctl -f -` (чужой основной набор) → `block: unknown`, причина «main rules of pf»,
     **`curl` проходит** (это честный отказ, а не защита); `sudo pfctl -s rules` — по-прежнему `pass all`, мы его
     не заменили. Потом `sudo pfctl -f /etc/pf.conf` → за секунды `block: on`, `curl` не проходит.
   - **8а. Чужое правило перед нашими.** `printf 'pass out quick proto tcp to ХОСТ port 8099\nanchor "com.apple/*"\n' | sudo pfctl -f -`
     → за ~5 с `block: unknown`, в статусе — текст этого правила; `curl` на `ХОСТ:8099` проходит (мы это не
     чиним и говорим об этом). `sudo pfctl -f /etc/pf.conf` → `block: on`. **Чужой anchor раньше нашего:**
     `echo 'pass out quick all' | sudo pfctl -a com.apple/000.A -f -` → `curl` проходит, за ~5 с `block: unknown`, в статусе —
     `com.apple/000.A`. Убрать: `sudo pfctl -a com.apple/000.A -F all` → `block: on`. Контроль: то же с `com.apple/zz` —
     статус остаётся `on`, `curl` не проходит. Если `curl` проходит, порядок anchor не такой, как мы думаем.
   - **8б. `set skip on` (этого мы не видим).** Сохранить `sudo pfctl -v -s Interfaces`, загрузить набор Apple с
     `set skip on` для интерфейса ВМ, сравнить вывод. `curl` проходит, статус остаётся `on`: записать, отличает ли вывод такой
     интерфейс. Потом `sudo pfctl -f /etc/pf.conf`.
   - Другая программа с `pfctl -E`: `sudo pfctl -E` (записать её номер), затем `$S off` → `sudo pfctl -s References`
     ещё показывает тот номер, `sudo pfctl -s info` — Enabled. Вернуть: `sudo pfctl -X НОМЕР`.
9. **Выходы.** `$S off` → `curl` проходит, `sudo pfctl -a com.apple/000.TailSocks -s rules` пусто или ошибка
   «нет anchor», `sudo pfctl -s References` без нашего номера. `on`, затем `sudo $S take $(id -u other)` → TUN
   выключен, блокировки нет. `on` от `other`, `bootout`, `sudo $S reset` → блокировки нет, после `bootstrap` TUN
   выключен. Ещё раз включить блокировку, `bootout`, удалить программы и выполнить команду из справки:
   `sudo pfctl -a 'com.apple/000.TailSocks' -F all` → `curl` проходит.
10. **Остаток.** `on` без kill switch. Остановить службу, не дав ей остановить `tailscaled`:
    `sudo kill -STOP PID_службы`, `sudo launchctl bootout system/io.github.bropines.tailsocks-desktop.tun` (ждёт до 90 с),
    `sudo rm "/Library/Application Support/TailSocks/tun/run.json"`. `pgrep -x tailscaled` — работает.
    `sudo $S reset` → в выводе «ending our own tailscaled (PID …)», процесса нет. Контроль: скопировать
    `tailscaled` в `/tmp/x/` и запустить от root с `--tun=utun843 --statedir=/tmp/x/s --socket=/tmp/x/s.sock`;
    `sudo $S reset` его **не завершает**. Завершить его по PID.
11. **Патч 87 и права на DNS.** Без TUN. Положить «наши» следы:
    `printf '# Added by TailSocks\nnameserver 100.100.100.100\n' | sudo tee /etc/resolver/test.ts.net` и
    `printf 'd.init\nd.add ServerAddresses * 100.100.100.100\nset State:/Network/Service/4CF943EB-FC9A-4624-8AFF-DCEDD6585673/DNS\nquit\n' | sudo scutil`.
    От обычного пользователя: `printf 'remove State:/Network/Service/4CF943EB-FC9A-4624-8AFF-DCEDD6585673/DNS\nquit\n' | scutil`
    — записать ответ (догадка: отказ). Запустить прокси от root на 5 с:
    `sudo …/tailscaled --tun=userspace-networking --statedir=/tmp/p --socket=/tmp/p.sock` → файл и ключ
    (`printf 'show State:/Network/Service/4CF943EB-FC9A-4624-8AFF-DCEDD6585673/DNS\nquit\n' | scutil`) **на месте**.
    Контроль: `sudo …/tailscaled --cleanup --tun=utun842 --socket=/tmp/p.sock` убирает оба.
12. **Удаление и снимок.** `bootout`, `sudo $S reset`, удалить plist, обе папки и `/etc/tailsocks-disposable-vm`.
    Снимок из шага 0 ещё раз и сравнить: основной набор pf, ссылки, маршруты, DNS, `/etc/resolver` — как были.
    ВМ удалить.

**Не написано и не проверяется этим планом:** exit node с настоящим трафиком под блокировкой и D3 вместе с pf
(нужен вход в tailnet: либо локальный control и вторая ВМ как exit node, как в набор для ВМ (не публикуется), либо tailnet
автора вручную — решает автор); окно при загрузке; Internet Sharing; настоящий другой VPN; сон и смена сети.

## 5. После успеха

Результаты — в набор для ВМ (не публикуется), набор для ВМ (не публикуется) и в строку F005 `PARITY.md`.
`lin-tun` остановить и не удалять.

## TUN через hev: macOS, 2026-12-02 (`mac-tun`)

Первый запуск режима «TUN через hev» ([TUN.md](TUN.md#tun-через-hev)). ВМ `mac-tun` (macOS 27.2, arm64) перед
проверкой скопирована в `mac-tun-prehev`, после проверки возвращена из этой копии: остановлена, в состоянии до
проверки. Стенд — обычные программы на Mac автора, без прав и без TUN: `labcontrol` (тестовый сервер входа с DERP
и STUN, `192.168.64.1:9080`) и два exit node (`tailscaled` в userspace). Аккаунт в ВМ — `tailscaled` владельца
(`admin`, 501) в режиме прокси с `TS_EXIT_GUARD=1`, как его запускает прослойка; `hev-on` — запрос на
`service.sock`. «Мимо» — пакеты из ВМ на `en0` (tcpdump), кроме пакетов `tailscaled` к стенду: DNS (53/853),
публичные адреса, LAN, IPv6. **Все конечные точки `tailscaled` в этом стенде — в LAN (`192.168.64.1`).**

Сборка: `scripts/build-hev.sh --fetch` — SHA-256 архива совпал с `pin.env`; сборка `darwin-arm64` прошла,
программа 316 128 байт, `hev-socks5-tunnel.build` записан.

| Случай | Результат |
|---|---|
| сомнение 1: сокет, привязанный к `en0` (`IP_BOUND_IF`), проходит мимо `/1 -reject` | **FAIL → исправлено.** И с отказами, и с четвертями туннеля такие сокеты к публичным адресам получают `network is unreachable`: для основного интерфейса macOS ищет маршрут в общей таблице. Значит, `tailscaled` не достал бы ни сервер входа, ни DERP, ни пиров в интернете. Как у native (D3), теперь служба добавляет маршрут по умолчанию с `-ifscope` основного интерфейса (динамический шаг, IPv4 и IPv6). С ним привязанные сокеты проходят во всех трёх состояниях (отказы; отказы и туннель; hev убит), непривязанные — нет |
| сомнение 2: hev принимает имя `utun843` | ok: интерфейс появился с `198.18.0.1` и `fdfe:dcba:9876::1`, исчез вместе с hev |
| защита при оставшемся anchor native | **FAIL → исправлено.** pf продолжает показывать пустой `com.apple/000.TailSocks`, и защита hev считалась перекрытой: hev не запускался (6 попыток, `failed`). Утечки не было. Теперь свой anchor мешает, только пока в нём есть правила |
| keep-on с «LAN» | ok: сайт, `dig` системы, `dig @8.8.8.8` и имя MagicDNS — через туннель; мимо 0 / 0 / 0 / 0. `ping 1.1.1.1` не проходит (ICMP в hev выключен), мимо 0. Контроль без hev: DNS 4, публичные 18+ |
| keep-on без «LAN» | ok по утечкам (0), **FAIL по связи (не исправлено):** pf закрывает частные сети и для сокетов `tailscaled`, поэтому сервер входа, DERP и exit node в LAN недоступны аккаунту (`ping exit` — нет ответа). Сервер в интернете (обычный случай) это не задевает |
| «LAN» и чужие серверы | **FAIL → исправлено.** С «LAN» в LAN выходили только сокеты владельца: SSH в ВМ (ответы от сокета root) обрывался. Теперь с «LAN» частные сети открыты всем, как у native; DNS по-прежнему закрыт. После исправления SSH работал при включённом hev, хост в LAN отвечает и владельцу, и root |
| switch-on: новые соединения, смена exit node `exit` → `exit2`, «без exit node» с kill switch | ok: новые соединения через туннель; после смены — через `exit2`. «Без exit node» здесь защиту не проверял: соединения не проходили из-за петли (до 99p). По замыслу снятие exit node пользователем открывает прямой путь, как в режиме прокси (`exit_guard.go`, `Enforcing`); защищённый случай — пропавший выбранный exit node |
| switch-on: соединения, открытые до `hev-on` | **FAIL (не исправлено).** Скачивание владельца продолжалось напрямую через `en0` всё время (pf пропускает TCP владельца). У root и `_www` пакеты мимо прекратились за 1–2 с |
| exit node пропал (выключен) при kill switch | NOT CHECKED: команда выключения не успела, проверка не получилась |
| 3a: `kill -9` hev | ok: четверти ушли с туннелем, `route get 1.1.1.1` — `REJECT` на `lo0`; новый hev через ~2 с, трафик вернулся; мимо 0 |
| 3b: контроль без защиты (anchor сброшен, `/1` удалены, служба остановлена `SIGSTOP`) | ok: утечка видна — DNS 22, публичные 136. С защитой и остановленной службой: DNS 0, публичный 1 (см. ниже) |
| 3c: другая программа удалила маршрут `/1` | **FAIL → исправлено:** проверка смотрела только pf. Теперь маршрут возвращается за ≤7 с |
| 3c: другая программа сбросила anchor | ok: правила вернулись, в статусе предупреждение |
| 4: `tailscaled` аккаунта убит | ok: hev тот же и `running`, соединения не проходят, мимо 0; после запуска аккаунта трафик вернулся без перезапуска hev |
| 4: пароль прокси неверный / верный | ok: с неверным соединения не проходят, мимо 0; с верным работают. Пароль только в `hev.yml` (0600, root) и `hev.json`, не в журнале и не в `hevrun.json` |
| 5: DNS | ok: `scutil --dns` — первым `100.100.100.100`; `dig @8.8.8.8` (UDP и TCP), `+notcp`, `@100.100.100.100` — через туннель; `@1.1.1.1 -p 853` и DNS роутера в LAN не отвечают; на `en0` 0 пакетов 53/853 |
| 5: без exit node и без DNS tailnet | догадка подтверждена: публичные имена не разрешаются (отказ, не утечка), MagicDNS работает |
| 6: UDP | ok: `dig +notcp @1.1.1.1` через hev → SOCKS5 UDP → exit node. QUIC (`curl` без HTTP/3) и `iperf3` — NOT CHECKED |
| 7a: `kill -9` службы, hev нужен | ok: launchd запустил службу, hev тот же PID, ничего не изменилось, мимо 0 |
| 7b: сбой службы, потом `hev-off` | ok: маршруты, `-ifscope`, pf, DNS и `hevrun.json` убраны, DNS системы прежний |
| 7c: `"enabled": false` при остановленной службе | ok дважды (через `bootout` и после перезагрузки): всё записанное отменено, hev завершён |
| 7d: перезагрузка с нужным hev | ok: защита и hev через ~6 с после старта ядра. Что уходило до этого — NOT CHECKED |
| 7e: `reset` | ok после `bootout`: всё убрано, `enabled: false`. При работающей службе отказ «stop it first» (так задумано) |
| 8: режимы | ok: native `on` при hev — отказ; `hev-on` при native — отказ; `off` выключает hev; `take` другого пользователя выключает hev (`take` того же владельца ничего не делает, как у native) |
| статус native после `hev-off` | **FAIL → исправлено:** если служба запускалась при нужном hev, `block` оставался `unknown` и после `hev-off` |
| память hev | простой 2,9 МБ RSS; 200 открытых TCP через туннель — 9,5 МБ; после закрытия — 3,1 МБ |

**Итого: ok 18; FAIL 5 исправлено (после исправления ok); FAIL 3 не исправлены (без «LAN», соединения до `hev-on`, привязанные сокеты владельца — ниже); NOT CHECKED 1 строка, части строк 6 и 7d и список ниже.** **Три открытых решены автором, второй прогон — ниже.**

- **Привязанные сокеты владельца выходят мимо туннеля.** Так задумано («доверенные»), но на деле это не только
  `tailscaled`: дважды по одному пакету QUIC на адреса Apple (`17.253.x`, `151.101.x`) ушли через `en0` — от
  программы владельца с сокетом, привязанным к интерфейсу (Network.framework). Без маршрута `-ifscope` такие сокеты
  получали бы отказ, но тогда не работает и `tailscaled`. Решать автору.
- Исправления 1, «LAN» и 3c проверены в ВМ после исправления; исправление статуса native — отдельным прогоном.
  keep-on (k1) шёл до исправлений «LAN» и 3c.
- **NOT CHECKED:** `darwin-amd64`; `scripts/package.sh` и установка командами приложения (программы ставились
  вручную); карточка в окне приложения; конечные точки `tailscaled` в интернете (в стенде всё в LAN, проверено
  только отдельной программой с `IP_BOUND_IF`); IPv6-трафик (в ВМ нет глобального IPv6); смена сети и сон; Intel.
- Тесты `go/internal/server` идут дольше 600 с по умолчанию (800 с) и при `go test` без `-timeout` падают по таймауту;
  с `-timeout 30m` проходят.

### Второй прогон: решения автора по трём открытым, 2026-12-02 (`mac-tun`)

Та же ВМ, перед прогоном скопирована в `mac-tun-prehev`, после — возвращена из копии (остановлена). Стенд тот же
(`labcontrol` и два exit node на Mac автора, всё в LAN `192.168.64.1`), служба собрана из `tun-hev` с исправлениями.
Изменения ([TUN.md](TUN.md#tun-через-hev)): (1) без «LAN» сокеты владельца пускаются и в частные сети; (2) TCP
владельца хранит состояние с первого пакета, пакеты TCP владельца без состояния (соединения, открытые до защиты)
отбрасываются; входящие соединения к сокетам владельца (кроме `lo0`) получают состояние, чтобы ответы его серверов
проходили; (3) привязанные сокеты владельца — известная утечка в документах и справке карточки.

| Случай | Результат |
|---|---|
| 1: без «LAN», аккаунт до сервера входа, DERP и exit node в LAN | ok: `ping exit` — ответ за 1 мс; аккаунт перезапущен при включённом hev — `Running`, exit node в сети, `derp-1 connected`; сайт и DNS через туннель, мимо DNS 0 / публичные 0 / IPv6 0 |
| 1: без «LAN», чужие программы в LAN (`curl`-подобная проба на `192.168.64.1:8099`, TCP без привязки и с `IP_BOUND_IF`) | ok: `root` и `_www` — таймаут в обоих случаях. Программа владельца без привязки — **проходит напрямую** (pf не отличает её от привязанного сокета; так и решено, указано как часть известной утечки) |
| 1: с «LAN» | ok: LAN достают все; публичное — через туннель, мимо DNS 0 / публичные 0 / IPv6 0 |
| 2: длинное TCP-скачивание владельца и root, открытое до `hev-on`, без «LAN» и с «LAN» | ok: последний пакет на `en0` — в момент включения (до `running`), после — 0. Программа сброса не получает: `curl` висит до своего таймаута (`return-rst` для исходящих macOS не отправляет — проверено отдельно: на всех интерфейсах ни одного RST, правило насчитало 8 пакетов; потому правило убрано) |
| 2: `tailscaled`, чьи соединения открыты до `hev-on`, без «LAN» (сервер в LAN) | ok: DERP переподключился через ~18 с (`read: operation timed out`), сервер входа — через ~22 с (`lite map update error after 18.09s`, новое соединение); `ping exit` всё время отвечал (UDP) |
| 2: SSH из LAN в ВМ во время `hev-on` с «LAN» | ok: открытый сеанс шёл без перерыва (45 строк по 1 с), новый сеанс открывается. Без «LAN» SSH из LAN закрыт (так задумано) |
| 2: поток UDP владельца, открытый до `hev-on` | **ожидаемо мимо:** 56 пакетов на `en0` после включения (с «LAN» и без). UDP владельца без состояния: его не отличить от UDP `tailscaled`. В списке известной утечки |
| 3a: `kill -9` hev | ok: `REJECT` на `lo0`, новый hev через ~2 с, мимо 0 |
| `hev-off` | ok: правил pf 0, маршрутов hev нет |

**Итого: ok 9 строк; ожидаемая утечка 2 (программа владельца в LAN без «LAN», UDP до `hev-on`) — указаны как известная
утечка.** Unit-тесты: `TestHevRules` проверяет порядок правил (без «LAN» сокеты владельца раньше закрытия частных
сетей, с «LAN» частные сети раньше TCP владельца), что состояние хранит только TCP владельца, и падает, если порядок
вернуть прежним.

- **NOT CHECKED:** сервер входа и DERP в интернете (в стенде всё в LAN; время восстановления `tailscaled` — только для
  сервера в LAN); серверы владельца, принимающие соединения из интернета напрямую; таймауты состояний pf при простое
  дольше 24 ч (соединение без пакетов дольше `tcp.established` оборвётся); QUIC и Network.framework после изменений
  отдельно не ловились (по устройству — та же утечка); `darwin-amd64`, окно приложения, справка карточки на экране.


## TUN через hev: Windows, 2026-12-03 (ВМ PC)

Первый прогон раздела Windows из набор для ВМ (не публикуется) в одноразовых ВМ
на PC (сессия PC; здесь — её итог). Подробные строки ok и NOT CHECKED — в отчёте сессии PC, ниже — то, что потребовало
исправлений. Все исправления сделаны на Mac без Windows: unit-тесты, `GOOS=windows go vet`; **на Windows после
исправлений ничего не запускалось — NOT CHECKED до второго прогона.**

| Случай | Результат |
|---|---|
| **блокер:** hev включён | **FAIL → исправлено.** `the guard could not be opened for hev's tunnel: Invalid class string`: GUID адаптера hev хранится без фигурных скобок (так он идёт в `hev.yml`), а `windows.GUIDFromString` в `TunnelLUID` требует скобки. Каждый запуск hev завершался, служба перезапускала его (1, 2, 4… с); трафик через hev не шёл, защита держала, утечки не было. Теперь `wfpblock.AdapterGUID` приводит ID к виду `{…}` в одном месте, `TunnelLUID` вызывает его для любого адаптера (`OwnWintunGUID` уже со скобками); тест разбирает оба ID, на Windows — и через `GUIDFromString` |
| **утечка, 11:** `tailscaled.exe` аккаунта в профиле пользователя | **FAIL → исправлено.** Путь отвергался, но `hev-on` отвечал без ошибки, состояние `waiting` с причиной, защиты не было — трафик шёл напрямую. Теперь `hev-on` проверяет путь до любых изменений и отказывает с причиной; для уже записанного желания Windows ставит полную блокировку (без программы аккаунта) и hev не запускает |
| 3c: другая программа удалила фильтр `tunnel/forward-v4/to-tunnel` при работающем hev | **FAIL → исправлено.** За 15 с не восстановлен, предупреждения нет, защита «on». Проверка видела только фильтры туннеля для программ компьютера. Теперь каждые 5 с сравнивается весь набор (блокировка, туннель, фильтры для ВМ — если их удалось добавить), недостающие ставятся снова, после этого набор проверяется ещё раз; предупреждение держится 30 с; не восстановилось — защита `unknown` |
| 8b: `take` администратора для того же владельца | **FAIL → исправлено.** hev оставался. Теперь `take` выключает hev для любого владельца; native для того же владельца — как был |
| 4: SOCKS5 аккаунта остановлен | **расхождение, объяснено:** PID hev менялся. Служба на SOCKS5 не реагирует; смена PID — перезапуски из-за блокера. Описание не меняется; после исправления — NOT CHECKED |
| 11: метрика адаптера `TailSocksHev` | **расхождение → исправлено:** IPv4 — 1, IPv6 — автоматическая (5). Теперь шаг `metric v6` ставит 1 и для IPv6 |
| установка: команды приложения | **FAIL → исправлено:** `copy wintun.dll` не находил файл — в пакете он в `tun\bin`. Теперь `copy bin\wintun.dll`; тест сверяет команды с раскладкой `scripts/package.sh` |

**Итого (сессия PC): ok 13; FAIL 2 → исправлены (3c, 8b); NOT CHECKED 4; плюс блокер, утечка в случае 11 и три
расхождения (случай 4, метрика IPv6, путь `wintun.dll`) — исправлены или объяснены. Ни одно исправление на Windows не
проверено.** Для второго прогона: всё из раздела Windows заново, особенно 1–3 (трафик через hev теперь должен идти),
3c с каждым из фильтров туннеля, 4 (hev тот же PID), 8b и 11 (отказ `hev-on` с причиной; перенос `tailscaled.exe` после
`hev-on` — полная блокировка, мимо 0).

## TUN через hev: Linux, 2026-12-03 (ВМ PC)

Первый прогон раздела Linux из набор для ВМ (не публикуется) в одноразовой ВМ на PC
(Ubuntu 26.04, ядро 7.0; сессия PC, здесь — её итог). **Утечек нет ни в одном случае.** Исправления сделаны на Mac без
Linux: unit-тесты, `GOOS=linux go vet`; **на Linux после исправлений ничего не запускалось — NOT CHECKED до второго
прогона.**

| Случай | Результат |
|---|---|
| **блокер:** трафик через hev | **FAIL → исправлено.** Журнал службы повторял `the guard of TUN via hev could not be set up: ip -4 route add blackhole 0.0.0.0/0 table 8420 metric 4096: RTNETLINK answers: File exists; ip -4 rule add pref 5195 …: File exists`, затем `running`, затем снова `waiting`; статус иногда `running` без процесса hev и без `tailsocks-hev`. Причина: `linuxHev.Guard` выполнял шаги защиты плана (пропуская «File exists»), а `guardHev` сразу выполнял те же шаги ещё раз через `doStep`, который «File exists» не пропускал, — первая попытка всегда срывалась. Дальше первая ошибка оставалась в каждом следующем тексте (`withFirst`), поэтому журнал выглядел как вечный сбой защиты; почему hev потом завершался, по журналу не видно — второй прогон должен показать `hev.out`. Теперь: шаги защиты делает только служба, каждый один раз за установку, и после перезагрузки тоже; `Guard` Linux ничего не делает (на macOS — только pf); «File exists» у `ip`/`route` значит «уже сделано» (`Step.Exists`) для всех шагов. «running» — только после проверки процесса hev прямо перед этим, hev без туннеля две проверки подряд перезапускается. Ошибки «hev ended» и «tunnel did not appear» приводят конец `hev.out` (stdout/stderr hev). Тесты: `TestHevGuardOnce`, `TestHevGuardAfterRestart`, `TestHevRunningOnlyWithTunnel` (падают на старом коде), `TestLinuxHevGuardRunsNoStep` (только Linux) |
| 7a: служба убита | **FAIL → исправлено.** hev завершался вместе со службой (`KillMode=control-group`), на macOS и Windows он её переживает. Теперь hev запускается через `systemd-run --scope --collect` в своём scope, вне cgroup службы; `systemd-run` заменяет себя hev через exec — PID и время запуска те же, новая служба находит hev как раньше. Юнит оставляет `control-group`: `tailscaled` native не должен переживать службу. Защита — правила ядра, при остановленной службе остаётся. Без systemd hev запускается как раньше. Тесты: `TestHevStartWrapped`, `TestHevStartWrapFails`, `TestHevScope`, `TestTUNCommands` (юнит) |
| ok (9) | контроли без защиты показывают утечку; правило и blackhole восстанавливаются ≤ 7 с; правило `oif` для нового интерфейса; `off`/`reset` чистые; `take` выключает hev; RSS hev 2,6–3,6 МБ; и остальные строки отчёта PC |

**Итого (сессия PC): ok 9; FAIL 2 → исправлены (блокер, 7a); NOT CHECKED 4; утечек нет. Ни одно исправление на Linux
не проверено.** Для второго прогона: 1–3 (трафик через hev, `ip route get 1.1.1.1` с hev и после `kill -9`), 7a
(`systemctl kill -s KILL tailsocks-tun` — hev тот же PID, `systemd-cgls` показывает его в своём `run-*.scope`, после
старта службы ничего не перезапущено), 7d (перезагрузка: защита ставится снова до hev), 4 (hev тот же PID); если hev
завершается — `hev.out` и `hev.log` в `/var/lib/tailsocks`.

### Второй прогон (ВМ PC), 2026-12-03

Сессия PC, Ubuntu 26.04, ядро 7.0, с исправлениями первого прогона. **ok 10, FAIL 1, утечек нет.** hev работает, туннель
есть, защита держит, но **каждый запрос падал (FAIL — петля):** `tailscaled` аккаунта (userspace, от пользователя, без
прав) отправлял свои соединения — сервер входа, DERP (TCP), WireGuard (UDP), DoH к exit node — по правилу 5195 в
`tailsocks-hev`, а оттуда в свой же SOCKS5. В журнале `derp.Recv: read tcp4 198.18.0.1:…: connection reset`,
`netcheck: UDP is blocked`, map deadline exceeded. Ожидалось, что он привязывает сокеты к интерфейсу маршрута по
умолчанию (`SO_BINDTODEVICE`), и правила `pref 5190 oif <iface> lookup main` их выпускают; но upstream в режиме
`userspace-networking` выключает `net/netns` целиком, так что он не привязывал ничего — ни на Linux, ни на macOS, ни на
Windows. Исправление — патч `99p-tunnel-bypass` ([TUN.md](TUN.md#обход-как-tailscaled-не-попадает-в-свой-же-туннель)).

### Патч 99p в ВМ `lin` (Mac, tart, Debian 13 arm64, ядро 6.12), 2026-12-03

Не служба TUN, а то же устройство вручную: лаборатория `near`/`far` тестов утечек (`netns.sh`), `s2check far` (сервер
входа, DERP, STUN, exit node `xp`, ловушка-«сайт» `203.0.113.80`, которая записывает адрес отправителя), в `near` маршрут
по умолчанию через `vnear`, `tailscaled` аккаунта от `s2test` (без прав) в userspace с SOCKS5 и `TS_TUNNEL_BYPASS`,
hev 2.20.0 (собран в ВМ из закреплённого архива) от root с конфигурацией как у `hev.Config`, правила и таблица как в
`hev.LinuxPlan` и `hev.LinuxBypass`. Запросы «сайта» — от root (без привязки) через туннель. Скрипт —
набор для ВМ (не публикуется). Набор `p99p` (tailscaled `3c09722e…`).

| Случай | Результат |
|---|---|
| **контроль без патча** (набор `sd3`, то же ядро без 99p): аккаунт запускается при включённом hev | **петля воспроизведена:** вход не завершился, а `tailscaled` за ~50 с вырос до 1,3 ГБ RSS (каждое соединение через SOCKS5 порождало новое), OOM убил агент ВМ — ВМ перезапущена. Значит, без патча петля не только рвёт связь, но и съедает память |
| hev включён при работающем аккаунте | ok: сайт отвечает через exit node через 5 с (ловушка видит адрес exit node, не `10.77.0.1`) |
| аккаунт перезапущен при включённом hev | ok: `Running`, сайт через exit node через ~1 с |
| сокеты `tailscaled` | ok: все не-loopback привязаны к `vnear` (`ss -e`: UDP `0.0.0.0%vnear`, `[::]%vnear`, TCP к серверу входа и DERP `%vnear`) |
| мимо туннеля | ok: 0 пакетов от `10.77.0.1` к сайту после включения hev (контроль захвата: до hev запрос шёл напрямую — 6 пакетов) |
| SOCKS5 умер (`kill -9` `tailscaled`) | ok: запрос падает (curl 56), ловушка ничего не видела, hev работает, мимо 0 |
| hev умер (`kill -9`) | ok: в таблице 8420 только blackhole, запрос падает (curl 7), ловушка ничего не видела, мимо 0; аккаунт остаётся `Running` (его сокеты привязаны) |
| память | `tailscaled` аккаунта до 40 МБ RSS |

**Итого: ok 11 (плюс контроль без патча — петля); FAIL 0.** Unit-тест `TestTunnelBypassBindsToDevice` в той же ВМ от
пользователя без прав — PASS (настоящий `SO_BINDTODEVICE`, без `SO_MARK`); весь пакет `net/netns` — PASS от root и от
пользователя.

- Заметка: magicsock объявляет адрес туннеля `198.18.0.1:порт` среди своих локальных конечных точек. Пиры попробуют его
  и не достучатся (disco), это шум, не утечка; убрать — в очередь.
- **NOT CHECKED:** служба TUN и прослойка целиком (`hev-on` через службу, `TS_TUNNEL_BYPASS` из прослойки — только
  unit-тест), systemd-resolved и DNS через туннель, сервер входа в интернете (в лаборатории он в подсети `vnear`), смена
  интерфейса, ядро < 5.7 (отказ `hev-on` — только unit-тест), Ubuntu на PC повторно, macOS и Windows с 99p.

### Доказательство 5b и exit node пропал (ВМ PC, сборка `f857c2b0`), 2026-12-03

Сессия PC, одноразовые ВМ: Linux — Ubuntu 26.04, Windows — ВМ с набором TUN; здесь — её итог.

| Случай | Linux | Windows |
|---|---|---|
| 5b: exit node снят пользователем (прямой путь по замыслу) — чьи прямые потоки | ok: все прямые потоки — `tailscaled` аккаунта (привязаны мимо туннеля) | ok, чисто |
| exit node пропал (защищённый случай) | ok: 0 прямых пакетов к сайтам; **кроме DNS** — единственные пакеты не от `tailscaled` (ниже) | ok, чисто |
| **утечка DNS** | **FAIL → исправлено.** Во всех состояниях hev. Когда у интерфейса выхода в systemd-resolved тоже `~.` (`resolvectl domain wan0 '~.'` и `default-route yes`; так же `Domains=~.` systemd-networkd и некоторые настройки NetworkManager и VPN), resolved спрашивает **оба** канала `~.` — `tailsocks-hev` и `wan0`. Его сокет для каждого канала привязан к этому каналу, и правило `pref 5190 oif wan0 lookup main` его выпускало: 5 из 5 имён и `getent` дошли до DNS провайдера через `wan0` (пользователь `systemd-resolve`). Без `~.` у `wan0` туда уходили только обратные запросы (PTR) для собственных адресов `wan0` | — |

**Исправление** ([TUN.md](TUN.md#dns-1), Linux): защита hev ставит свою таблицу nftables `tailsocks_hev` (цепочка
`dns`, postrouting): DNS (53 и 853, UDP и TCP) через любой интерфейс, кроме `lo` и `tailsocks-hev`, отбрасывается,
если пакет не от сокета владельца (`tailscaled` аккаунта работает от владельца). Таблица — часть защиты: ставится до
hev, сверяется каждые 5 с, снимается вместе с защитой (`hev-off`, `off`, `reset`), остаётся после сбоя службы.
Правило маршрутизации для портов DNS проверено и отвергнуто: ядро не держит им привязанный сокет (ниже).

**Проверка в ВМ `lin` (Mac, tart, Debian 13 arm64, ядро 6.12, systemd 257), 2026-12-03:**
- лаборатория (набор для ВМ, не опубликован): `wan1` (dummy) с DNS
  `10.66.0.53`, `~.` и `default-route yes`, как на PC; `tailsocks-hev` (dummy) с `100.100.100.100` и `~.`; правила 5190
  для всех интерфейсов, 5195 и таблица 8420 как у службы; 5 имён через `getent` и PTR адреса `wan1`. **Контроль без
  защиты DNS — 12 пакетов DNS на `wan1` (утечка воспроизведена); с защитой — 0 на `wan1`, вопросы идут в туннель (28);
  после снятия защиты — снова на `wan1` (32): снятие возвращает как было.** ok 3, FAIL 0;
- `TestHevDNSTraffic` (root, своё сетевое пространство): сокет root, привязанный к uplink, при правилах hev отправляет
  DNS на `wan0` (контроль); с таблицей — `EPERM` для 53 и 853, IPv4 (адрес в подсети и за шлюзом) и IPv6, SYN к 853 по
  TCP отброшен (счётчик); порт 443 не тронут; сокет владельца проходит; таблица, изменённая другой программой, не
  считается. Там же: правило `ipproto udp dport 53 lookup 8420` привязанный сокет **не** останавливает ни в IPv4
  (ядро при неудаче поиска маршрута для привязанного сокета считает адрес соседним и отправляет через интерфейс
  привязки), ни в IPv6 (blackhole не подходит привязанному сокету, следующее правило 5190 выпускает). PASS; весь пакет
  `tunservice` от root — PASS (кроме `TestDaemonCheckIsTheSame`: читает исходник, в ВМ его нет).

**NOT CHECKED:** служба и прослойка целиком на Linux с этим исправлением (защита DNS через `Guard` — только unit-тесты
и лаборатория), Ubuntu на PC повторно, настоящий hev вместо dummy-интерфейса, NetworkManager/networkd как источник `~.`.

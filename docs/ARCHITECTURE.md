# Архитектура TailSocks Desktop

Здесь — варианты, сравнение, выбранная схема и почему.
Факты сверены по исходникам tailscale v1.104.5 (`appctr/tailscale_src` Android-репозитория,
чистый upstream — `appctr/orig`; пути ниже — от корня исходников) и по Android-репозиторию.
Ничего не собиралось: всё, что требует запуска, вынесено в спайки этапа M0
(пробные проверки, не публикуются) и помечено **[спайк]**.

Сокращения: **TS** — tailscaled; **приложение** — наш Rust-процесс (UI + супервизор + клиент LocalAPI; в раундах 1–2 эту роль играл Go-сайдкар `tailsocksd`, убран в раунде 3); **UI** —
Rust/egui-приложение; **P##** — патч `appctr/patches/NN-*.patch` Android-репозитория.

> **Раунд 4 (2026-11-30), решение автора:** пока используем прослойку на Go `tailsocksd` — вариант (в) + (г).
> Действуют §2 «Выбор» и §3.0. Где дальше сказано, что приложение само запускает демоны, держит шину
> или ходит в LocalAPI, теперь это делает прослойка. Прямой клиент на Rust (раунд 3) — запасной путь.

## 1. Исходные факты, которые определяют выбор

| Факт | Где проверено |
|---|---|
| Android-мост `appctr` уже устроен «по-десктопному»: запускает TS дочерним процессом (`--tun=userspace-networking --socks5-server --statedir --socket`) и говорит с ним только через LocalAPI; умеет подключаться к уже запущенному демону (`AttachExternal`) | `appctr/daemon.go`, `run.go`, `localapi.go` |
| Мост — ≈20,7 тыс. строк Go, 149 экспортируемых функций «строка → JSON», 280 тестов; Android-зависимости локализованы (`nativetun.go`, `netstate.go`, `recovery.go`, `netmon_android.go`, `pidfd_*`, `timezone.go`, `SIGUSR1`, пути `files/`) | `appctr/*.go` |
| Полное Android-дерево патчей на десктопе **сейчас не собирается, но причина узкая**: патч 08 безусловно вызывает `setAndroidNetMon` из файла с тегом `android`; патчи 18/19/24/26 ссылаются на два файла с тегом `linux` (`android_vpn.go`, `android_drive.go`). Остальные `android_*.go` (`android_loopback.go`, `android_remote.go`, `android_vpn_egress.go`, `proxy_guard.go`) собираются на всех ОС. Значит, **одна файл-заглушка `//go:build !android` (и `!linux` для двух символов) открывает сборку на десктопе**, не трогая Android. Мост импортирует `net/androidvpn` (24) и `WakePollingMonitors` (21) — тоже лечится заглушками/тегами | `appctr/patches/08,09,19`, теги `//go:build` в `tailscale_src/cmd/tailscaled/android_*.go`, `.github/workflows/go-tests.sh:46` |
| Мост — **синглтон**: ≈170 переменных уровня пакета (`cmd`, `PC`, `lastOptions`, `daemonGeneration`, `localClient`…), `doLocalRequest` всегда в один сокет; смена аккаунта в Android = полный рестарт демона | `appctr/run.go:12-32`, `localapi.go:148-230`, `lifecycle.go` |
| **Windows: демон без подключённого клиента уходит в простой.** Когда завершается последний LocalAPI-запрос, сервер делает `SetCurrentUser(nil)`, и без `Prefs.ForceDaemon` (Unattended) профиль становится пустым: «Tailscale will disconnect and remain idle until a GUI or CLI client connects». Касается и `--windows-mode=dev` | `ipn/ipnserver/server.go:429-447`, `ipn/ipnlocal/local.go:4970-4983` |
| Android loopback guard (P23) по умолчанию закрывает **только собственные слушатели приложения на их портах**; остальное пересылается, как в upstream. Закрыто всё только в режиме Strict | заголовок `cmd/tailscaled/android_loopback.go` (патч 23) |
| Upstream уже использует `feature.Hook` прямо в `cmd/tailscaled` — механизм, которым можно разрезать патчи-хабы без заглушек | `cmd/tailscaled/tailscaled_drive.go:21`, `tailscaled.go:185` |
| **Windows без админа штатно:** `--windows-mode=dev` запускает TS не службой; pipe принадлежит пользователю и открыт только ему; `client/local` сам находит dev-pipe и проверяет владельца. В `userspace-networking` wintun не создаётся | `cmd/tailscaled/tailscaled.go:225, 356-390`, `safesocket/pipe_windows.go:139`, `client/local/local.go:119-157` |
| Windows: имя службы `Tailscale` (`tailscaled_windows.go:93`), имя и GUID wintun-адаптера, `%ProgramData%\Tailscale` зашиты; в режиме по умолчанию `--socket` обязан быть под `\\.\pipe\ProtectedPrefix\Administrators\` (любое имя под ним допустимо) | `cmd/tailscaled/tailscaled_windows.go`, `net/tstun/tun_windows.go`, `tailscaled.go:364` |
| Один TS = один активный профиль; два tailnet одновременно — только разными процессами (или `tsnet`-узлами) | `ipn/ipnlocal/profiles.go`, `local.go` `resetForProfileChangeLocked` |
| macOS: GUI-варианты официального клиента отдают LocalAPI по `127.0.0.1` + токен `sameuserproof`; open-source TS — unix-сокет. `client/local` умеет оба, **но с ловушками**: без `UseSocketOnly=true` он на macOS сначала идёт к официальному GUI, даже если задан `Socket`; на Windows проверка владельца pipe есть только для dev-pipe по умолчанию, для своего `--socket` нужен свой `Dial` через `ConnectCurrentUserContext`; токен App Store-варианта лежит в контейнере и ищется через `lsof`, у Standalone файл 0640 root:admin — пользователю без прав admin он недоступен. Сам Android-мост `client/local` почти не использует (прямой `net.Dial("unix")` в шести файлах) | `client/local/local.go:84-150`, `safesocket/safesocket_darwin.go:236-344`, `appctr/localapi.go:41,162` |
| Linux: operator — **настройка профиля** (`tailscale set --operator`), а не флаг демона; новый профиль создаётся с пустым `OperatorUser`, `isLocalAdmin` на Linux всегда «нет» | `ipn/ipnlocal/profiles.go:837-860`, `ipn/ipnauth/ipnauth.go:165-225` |
| Наш TS читает **конфигурацию официального**: env-файл `%ProgramData%\Tailscale\tailscaled-env.txt` / `/etc/tailscale/tailscaled-env.txt` (macOS), политики `HK{LM,CU}\Software\Policies\Tailscale` (корпоративный GPO применится к нам), общий каталог логов | `envknob/envknob.go:568-640`, `util/syspolicy/source/policy_store_windows.go:23`, `logpolicy/logpolicy.go:210-235` |
| Тег `clientupdate` на Debian ставит **официальный пакет** `tailscale`, на Windows — официальный MSI; запускать обновление может и control plane | `clientupdate/clientupdate.go:206-232` |
| macOS open-source TS ставит маршруты `route add … -iface utun`, свои сокеты привязывает `IP_BOUND_IF`; KB 1065 говорит, что этот вариант **не может использовать exit node**, а запрета в коде нет | `wgengine/router/osrouter/router_userspace_bsd.go:103+`, `net/netns/netns_darwin.go:298`, `ipn/ipnlocal` `checkExitNodePrefsLocked` |
| Go cgo на Windows — только mingw-w64; при c-archive два рантайма и общие сигналы | golang/go#45395; заметки `05-rust-ecosystem.md` §8a |

## 2. Связка Rust ↔ Go: варианты

| Критерий | (а) TS отдельно, Rust сам ходит в LocalAPI | (б) Go внутри Rust-процесса (cgo, `tsnet`/`ipnlocal`) | (в) Go-сайдкар со своим API владеет TS | (г) системная TUN-служба + userspace-демоны |
|---|---|---|---|---|
| Переиспользование моста (20 тыс. строк, 280 тестов) | низкое: шину, extraargs, Taildrop-прогресс, DNS-сервер, remote, tailcat переписать на Rust | среднее: тот же код, но gomobile-фасад → `//export` C-ABI с колбэками | **высокое**: gomobile-фасад меняется на HTTP | ортогонально (это про развёртывание) |
| Транспорт LocalAPI на трёх ОС | писать на Rust (unix, pipe с проверкой владельца, sameuserproof) | не нужен | `client/local` + свой `Dial` и `UseSocketOnly` (ловушки — §1); почти даром | — |
| Одновременные аккаунты | да | да (N `tsnet`), но без `cmd/tailscaled`: нет P02/P20/P29, нет HTTP-прокси | да | **да** |
| TUN-режим | да (через системный TS) | **нет** (GUI-процесс пришлось бы запускать с правами) | да | да |
| Поверх чужого официального TS | да | **нет** | да | — |
| Падение Go | UI жив | **роняет UI** | UI жив, туннели переживают рестарт UI | — |
| Сборка | Go без cgo | cgo на трёх ОС, mingw на Windows, `lipo` двух рантаймов | Go без cgo, кросс-компиляция с одного раннера; Rust на MSVC | — |
| Цена | простой первый день, переписывать много | самая неудобная сборка | новый локальный IPC-протокол (спроектировать и защитить) | — |

**Выбор после раунда 4: (в) + (г)** — прослойка `tailsocksd` и системная TUN-служба. Автор решил начать с неё. Плюсы:
готовый Go-клиент LocalAPI той же версии, меньше своего кода для Windows pipe и шины, прослойка держит
шину при закрытом окне (S2). Минус — свой протокол и ещё один процесс. Код Android-моста не
переносим как есть: он рассчитан на один демон и неверно управляет процессами на Windows. Берём
оттуда отдельные части и тесты.

**Прежний выбор, раунд 3: (а) + (г).** В раундах 1–2 был выбран (в), Go-сайдкар `tailsocksd`.
Исследование R1 (заметка `desktop-plan/07-bridge-vs-rust.md`) показало, что цена (а) в
таблице завышена:
- мост сам ходит в LocalAPI обычным `net/http` по unix-сокету (`appctr/localapi.go:148-172`),
  типы шины у него написаны вручную (`appctr/bus.go`, импортов tailscale нет) — переносить
  на Rust нечего, кроме этих же ручных типов;
- пакеты tailscale мост линкует только для Taildrive (`driveimpl`), netcheck, web UI,
  Tailcat, релея пульта и нативного TUN Android; Taildrive-хост — это и так
  `tailscaled serve-taildrive` (`cmd/tailscaled/tailscaled_drive.go:20,44`), netcheck и
  `set` — CLI `tailscale`;
- loopback guard, пароль SOCKS, proxy guard и тег `App` уже живут в патченом tailscaled;
- DNS-сервер моста, SIGUSR1/netroute, `killall`, нативный TUN и строковый gomobile-API
  существуют только из-за Android;
- мост и так не собирается на десктопе без заглушек, а на Windows его управление процессом
  неверно (`lifecycle.go:122,263,331`) — супервизор пришлось бы переписывать в любом случае.

(в) добавлял второй протокол поверх LocalAPI, который надо спроектировать, защитить и
версионировать, и второй слой супервизии. Переписать нужную часть моста на Rust — ≈3–4 тыс.
строк, 3–4 недели; 280 тестов моста становятся спецификацией. Транспорт LocalAPI на Rust —
свой крейт ≈1 тыс. строк: готовые `tailscale-localapi` 0.6.0 (unix, pipe, macOS port+token,
но только status/whois/cert) и `tslocal` 0.2.2 (только unix) не умеют `watch-ipn-bus`.
Прецедент — официальный Android-клиент: Kotlin-клиент LocalAPI с ручными типами.

Эксперимент на Mac (без sudo и логина): копия патченого дерева + заглушка на 30 строк
собрала `tailscaled`/`tailscale` для darwin и `tailscaled.exe` для Windows; демон в
userspace отдал `NeedsLogin`, поток шины пошёл JSON-строками, Rust-проба на 40 строк
(`std::os::unix::net::UnixStream`) прочитала оба без Go. Попутно: путь сокета 114 байт не
биндится (на macOS предел 104); несуществующий `TS_LOGS_DIR` молча игнорируется и логи
уходят в `~/.local/share/tailscale` с общим log ID; при `--socks5-server=…:0` реальный порт
виден только в логе; `/shutdown` закрыт политикой (403).

(б) по-прежнему отпадает: без TUN, самая неудобная сборка, падение Go роняет GUI.
tailscale-rs (0.7.1 от 06.11.2026) — preview без MagicDNS, exit node, subnet routes,
Taildrop, Taildrive, Serve, LocalAPI и SOCKS, и это узел внутри процесса — те же минусы, что
у (б) и `tsnet` (§3.7).

**Когда пересматривать:** понадобится логика, работающая при полностью закрытом UI сверх
самих tailscaled; перенос шины в S4 окажется сильно дороже; удалённое управление или
Tailcat понадобятся в M1; tailscale-rs получит exit node, MagicDNS и аудит. Go по
требованию остаётся: короткоживущие хелперы для Tailcat (M2) и удалённого управления (M3),
не по процессу на аккаунт.

## 3. Выбранная схема

### 3.0 Действующая схема (раунд 4)

```
 ┌────────────── сеанс пользователя, без прав администратора ──────────────┐
 │  tailsocks-app (Rust/egui)      tailsocks CLI (Go)    tailsocks mcp (Go) │
 │  окно, трей, уведомления,             │                     │            │
 │  автозапуск, обновления               │                     │            │
 │        └──────── наш протокол: unix-сокет 0700 / pipe ──────┘            │
 │                                 ▼                                       │
 │  tailsocksd (Go, одна на пользователя)                                  │
 │  аккаунты, порты, настройки, супервизор, шина, журнал                   │
 │        │ LocalAPI: свой сокет или pipe у каждого демона                 │
 │        ├──────────────► tailscaled A (userspace, SOCKS5 + HTTP)         │
 │        ├──────────────► tailscaled B (другой аккаунт, свои порты)       │
 │        └──────────────► ByeDPI аккаунта (по желанию, M1.5)              │
 └────────┬────────────────────────────────────────────────────────────────┘
          │ LocalAPI, права по Q26
 ┌────────▼──── система: не больше одного TUN ─────────────────────────────┐
 │ наш tailscaled — служба TUN (M2)  ИЛИ  официальный Tailscale            │
 │                                        (режим «только интерфейс»)       │
 └─────────────────────────────────────────────────────────────────────────┘

 Трафик идёт мимо прослойки:
 программа ──► SOCKS5/HTTP ──► пароль (если задан) ──┐
 программа ──► TUN (M2) ─────────────────────────────┤
                                                     ▼
     tailscaled: процесс ─► правило ─► путь и защита exit node (и для DNS)
                                                     ▼
             tailnet │ exit node │ напрямую, если разрешено │ отказ с причиной
```

- **Границы.** Прослойка управляет, `tailscaled` передаёт трафик. Пароль, процессы, правила и защита
  exit node — патчи `tailscaled`, чтобы проверка шла в момент подключения. Пока написаны только пароль
  SOCKS5 и защита (Android). Пароль HTTP, правила процессов и десктопные исправления D8 ещё не сделаны.
- **Процессы живут отдельно.** Падение окна не трогает прослойку и демонов, падение прослойки —
  демонов. Новая прослойка сверяет pid и сокет с записанными и подключается к живым, а не
  запускает вторых. На Windows без прослойки узел с выключенным Unattended отключается (S2).
- **Одна прослойка на пользователя:** блокировка на сокете или pipe. Второй экземпляр передаёт
  команду первому и выходит. Версия протокола не подошла — понятная ошибка и предложение перезапустить.
- **Секреты** (ключ входа, пароль прокси) передаются только по этому каналу, в аргументы и журнал не
  попадают и обратно не отдаются. Где их хранить, решаем в M0 (keyring).
- **Права.** Прослойка и окно работают без них. Администратор нужен только установщику и службе TUN.
- **Замена прослойки.** UI использует Rust-интерфейс `Backend`; в тестах его заменяет подделка.

> Схема ниже — раунд 3, запасной путь. Границы прав, аккаунты, TUN и работа с официальным
> клиентом из неё действуют и сейчас.

```
 ┌──────────────── сессия пользователя (без прав) ──────────────────────────────┐
 │                                                                              │
 │  tailsocks (Rust/egui) — окно, трей, уведомления, автозапуск, keyring,        │
 │      │  реестр аккаунтов, порты, политика loopback guard, супервизор,         │
 │      │  клиент LocalAPI (крейт tailsocks-localapi), апдейтер                  │
 │      │ LocalAPI: HTTP/JSON + watch-ipn-bus, у каждого демона свой сокет:      │
 │      │ unix: $XDG_RUNTIME_DIR/tailsocks/<id>/ts.sock (каталог 0700, peer-UID) │
 │      │ win:  --windows-mode=dev, pipe текущего пользователя                   │
 │      ├──────────────────────────────┐                                        │
 │      ▼                              ▼                                        │
 │  TS userspace «A»               TS userspace «B»  — другой tailnet           │
 │   --tun=userspace-networking --port=0 --statedir=…/A --socket=<свой>         │
 │   --tailsocks-state-dir=…/A  TS_LOGS_DIR=…/A/logs (создан заранее)           │
 │   [--windows-mode=dev] --socks5-server=127.0.0.1:N (+пароль)  HTTP (+пароль) │
 │   + byedpi «A» (дочерний процесс, M1.5)                                      │
 │                                                                              │
 │  Go по требованию: tailscaled serve-taildrive, хелпер Tailcat (M2),          │
 │  хелпер удалённого управления (M3)                                           │
 └───────────────────────────────────────┬──────────────────────────────────────┘
                                         │ LocalAPI (права: operator / группа admin / пользователь Windows)
                                         ▼
 ┌──── система (root / SYSTEM): не больше одного TUN-демона ───────────────────┐
 │ либо НАШ: tailscaled с desktop-профилем патчей, служба «TailSocks»,          │
 │           сокет /var/run/tailsocks/… | \\.\pipe\ProtectedPrefix\Administrators\│
 │           TailSocks\tailscaled, TUN tailsocks0 / utun / wintun, --port=41642 │
 │ либо ЧУЖОЙ: официальный Tailscale («просто GUI», без наших патчей)           │
 └─────────────────────────────────────────────────────────────────────────────┘
```

Два слоя и одна привилегированная часть:

1. **UI + супервизор** (Rust + egui) — один процесс без прав. Go в него не линкуется.
   Запускает userspace-демоны (не как дети окна: launchd-агент с `AbandonProcessGroup`,
   `systemd --user` с `KillMode=process`, на Windows — процесс вне Job Object окна), при
   старте находит живые по pidfile и сокету и подключается заново. Можно закрыть или
   обновить UI — туннели работают (на Windows — с оговоркой из §3.2). Общие вещи (список
   аккаунтов, порты, политика guard, админ-консоль, апдейтер) — здесь же.
2. **Демоны TS** трёх видов: N userspace-инстансов (без прав — одновременные аккаунты и
   прокси-режим); не больше одного системного TUN-демона (наш патченый TS как служба ОС);
   либо чужой официальный TS, к которому UI подключается как клиент LocalAPI.

**Принцип:** с правами работает только upstream-TS (с desktop-профилем патчей) и
установщик. Наш Rust-процесс никогда не работает с правами.

### 3.1 Клиент LocalAPI на Rust (раньше — «API сайдкара»)

- Крейт `tailsocks-localapi`: HTTP/1.1 по unix-сокету / named pipe (и macOS port+token для
  App Store-варианта официального в режиме «просто GUI»), поток `watch-ipn-bus` с
  переподключением и масками. Своего IPC-протокола нет — только LocalAPI tailscaled.
- **Никакого TCP на loopback** для управления. Каталог 0700 + peer-UID; на Windows —
  pipe текущего пользователя (`--windows-mode=dev`), клиент проверяет владельца.
- Типы — вручную (`serde`), как у официального Android-клиента и у `appctr/bus.go`, плюс
  golden JSON в `schema/`, записанный с живого tailscaled нашей версии. При бампе tailscale
  golden-тесты ловят изменения LocalAPI. В режиме «просто GUI» поверх официального версия
  LocalAPI чужая — поддерживаем окно версий и показываем отказ с причиной, если поле не то.
- Отказ — не-2xx с причиной, никаких молчаливых `null` (правило Android-проекта).
- CLI `tailsocks …` и MCP-сервер `tailsocks mcp` (M1.5, §7.6) — тонкие клиенты прослойки (раунд 4).

### 3.2 Жизненный цикл

- Цель — демоны TS переживают рестарт UI: при старте UI «усыновляет» живые инстансы по
  pidfile и сокету (в Android это есть: adoption, `AttachExternal` — логика переносится на
  Rust). **Три
  препятствия, которые надо снять, иначе честно писать «обновление перезапускает туннели»:**
  1. **Windows уходит в простой без клиента** (§1): нужен `ForceDaemon` (Unattended) на
     каждом инстансе. Для userspace-инстанса пользователя его семантика «настройки меняет
     только владелец» безвредна — владелец тот же; для системной службы это меняет
     поведение при нескольких пользователях (вопрос автору). Проверить в S2/S4.
  2. **Менеджеры служб убивают детей**: launchd — группу процессов агента без
     `AbandonProcessGroup`, `systemd --user` — cgroup при `KillMode=control-group`. Решение:
     `AbandonProcessGroup`/`KillMode=process` или каждый инстанс — свой unit/агент.
  3. **Windows не даёт заменить запущенный `tailscaled.exe`**: версионные каталоги бинарей,
     переключение при следующем рестарте инстанса.
- Сон и смена сети: netmon на десктопе работает сам; после пробуждения — одно
  `ReconnectRelays`-подобное действие, не цикл. Выход пользователя из системы:
  userspace-инстансы умирают с сессией (это нормально и это надо сказать в UI); TUN-служба
  живёт по своим правилам (Unattended или нет — вопрос автору).
- Инварианты Android сохраняются: пассивное управление (никаких частых циклов и
  рестартов «на всякий случай»), ручной Stop окончателен, автопереподключение —
  ограниченное число попыток, Reset-then-Apply для Serve.

### 3.3 Совместимость с установленным официальным Tailscale

| Ресурс | Конфликт | Решение |
|---|---|---|
| TUN, маршруты `100.64.0.0/10`, DNS | два TUN-демона дерутся | наш TUN недоступен, пока работает официальный; UI объясняет и предлагает «GUI поверх официального» или userspace |
| Сокет / pipe | одинаковые умолчания | у нашего системного TS свой `--socket` (на Windows — под `ProtectedPrefix\Administrators\TailSocks\`, это разрешено) |
| UDP 41641 | один порт | userspace `--port=0`, наш системный — 41642 |
| Windows: служба `Tailscale`, wintun-адаптер и GUID, `%ProgramData%\Tailscale` | зашиты в коде | **desktop-патч D1** параметризует; полнота списка — систематический grep литерала `Tailscale` в S5 |
| Env-файл `tailscaled-env.txt` официального (Windows `%ProgramData%\Tailscale`, macOS `/etc/tailscale`), политики `HK{LM,CU}\Software\Policies\Tailscale`, файл `--syspolicy-file` (по умолчанию `/etc/tailscale/syspolicy.json` / `%ProgramData%\Tailscale\syspolicy.json`, `cmd/tailscaled/syspolicy.go:24-45`), каталог логов | наш TS читает чужую конфигурацию и корпоративный GPO для Tailscale | в D1: свой путь env-файла (на macOS тоже патч), свой ключ политик или осознанно выключенный `syspolicy` (решение про MDM — вопрос автору); `TS_LOGS_DIR` на каждый инстанс |
| macOS: LaunchDaemon `com.tailscale.tailscaled`, `/Library/Tailscale` | умолчания | свой label и пути флагами |
| Linux: `tailscale0`, `/var/lib/tailscale`, unit `tailscaled` | умолчания | `--tun=tailsocks0`, свой unit и `StateDirectory`. **Имени мало:** цепочки `ts-*` и таблица 52 общие, нужен отказ при чужом TUN до очистки в демоне (S2) |

### 3.4 Что теряется поверх чужого TS

Нет SOCKS5-пароля (P02), `App=tailsocks` (P06/P27), loopback guard (P23), прямого приёма
Taildrop в папку (P03); на Linux без operator — только чтение; к macOS Standalone
(sysext) без прав admin не подключиться (файл токена 0640 root:admin), к App Store-варианту
— через поиск токена в контейнере (`lsof`). UI показывает это
списком (как экран Exposure в Android). Если запущен официальный GUI, приложение не
регистрирует Taildrive-файлсервер и не забирает Taildrop-файлы — иначе два клиента
будут драться; об этом тоже говорится явно.

### 3.5 Безопасность одновременных аккаунтов и локальных прокси

Правка после двух раундов критики — в черновике этого не было.

**Кому мы на самом деле не доверяем.** Проверка peer-UID / owner-SID пропускает любой
процесс того же пользователя, а keyring (Secret Service, Credential Manager) не имеет ACL
на приложение. Поэтому процессы того же пользователя — **фактически доверенные**; против
них «мастер-выключатель автоматизации» и «подтверждение в окне» — защита от ошибок, а не
граница. Реальные «другие процессы»: **другие пользователи машины** и **песочницы**
(Flatpak/Snap, App Sandbox, AppContainer, JS в браузере). Отсюда: каталог сокетов не
выдаётся в Flatpak, в DACL pipe нет `ALL APPLICATION PACKAGES`, LocalAPI наших демонов никогда не
отдаёт секреты обратно.

**Loopback guard (P23) — как он работает и что меняем.**

- Netstack отправляет любой поток к адресу узла (и с IPv4-, и с IPv6-адреса tailnet) на
  `127.0.0.1:<порт>` (`wgengine/netstack/netstack.go:1799`, UDP — `:2130`). Пир tailnet A
  поэтому попадёт на SOCKS/HTTP инстанса B и получит выход в чужой tailnet. Guard смотрит
  только на порт.
- **Решение автора (Q7):** в режиме прокси закрываем только порты наших прокси у всех аккаунтов, остальное
  как в Android. Список портов ведёт прослойка.
- **Режим «как TUN»** (прежняя рекомендация, в M1 не делаем). Порт разрешён пирам, только
  если в таблице слушателей ОС есть сервис на **не-loopback** адресе (`0.0.0.0`, `::`, адрес
  интерфейса) — `GetExtendedTcpTable`/`UdpTable` на Windows, `/proc/net/{tcp,udp}{,6}` на
  Linux, `net.inet.{tcp,udp}.pcblist` на macOS; кэш ≈1 с. **Уточнение раунда 3:** открывается
  только wildcard-слушатель без отдельного loopback-слушателя на том же порту; слушатели
  только на LAN-IP или `docker0` не открываются (точная формулировка — PLAN §2.2, D5). Это ровно то, что пир увидел бы в TUN-режиме:
  RDP, SMB, sshd, опубликованные порты Docker доступны, а сервисы «только на 127.0.0.1» —
  все наши прокси при любых портах, dev-серверы, БД — нет. Гонки при смене портов и
  Android-овский failsafe (`failsafeClosed` = порты Android 8080/33445/48115/1053, на
  десктопе бесполезны) при этом исчезают. Тонкость: сервис только на `[::]` с V6ONLY
  (по умолчанию на Windows) в userspace недостижим вообще — показать на экране Exposure.
  Альтернатива «закрыть всё» (Strict) оказалась **строже TUN** и ломает LAN/Docker-сценарии.
  Это новый desktop-хунк к P23 (D5).
- **Путь к политике передаётся явно** (флаг или env), файл лежит в каталоге инстанса 0700
  (на Windows — `%LocalAppData%` с ACL пользователя). Сейчас P23 выводит его из сокета:
  `filepath.Join(filepath.Dir(socketPath), "tailnet-reach")` (`android_loopback.go:163`). Для
  pipe `\\.\pipe\…` это `\\.\pipe\tailnet-reach` — общее пространство имён, куда любой
  локальный пользователь может создать pipe и отдать «всё открыто». Запись политики —
  атомарная (temp + rename) и до старта демона; failsafe на десктопе — Strict.

**Сокеты.** Upstream ставит на unix-сокет TS права 0666, а на macOS пользователь группы
`admin` имеет запись в LocalAPI — то есть в **чужой** userspace-инстанс (logout, exit node,
Taildrop). Сокет TS и файл политики — в одном каталоге 0700, созданном
приложением заранее (`$TMPDIR` на macOS, `$XDG_RUNTIME_DIR` на Linux), никогда не в общем
`/tmp`. Короткие имена — лимит пути unix-сокета на macOS 104 байта.

**Пароли прокси.**

- **HTTP-прокси авторизации не имеет нигде** — ни в upstream, ни в Android-дереве (в
  `cmd/tailscaled/proxy.go` проверки `Proxy-Authorization` нет). Нужен новый общий патч
  `http-proxy-auth` (Basic для absolute-URI и CONNECT, `407` + `Proxy-Authenticate`,
  сравнение за постоянное время, заголовок не уходит дальше).
- **Конфликт с системным прокси** (продуктовый критик): системный прокси Windows (WinINET)
  и многие приложения (Electron, Office, системные службы) пароль не передают, Chromium не
  умеет SOCKS5 с паролем. Решение — разные умолчания по сценарию: **одиночный пользователь,
  прокси на `127.0.0.1` — можно без пароля** (с предупреждением и строкой на экране
  Exposure; при режиме guard «как TUN» пиры его не видят); **несколько пользователей на
  машине или прокси в LAN — только с паролем**. Решает автор (Q8). Вариант дороже — приложение
  проверяет владельца TCP-соединения (PID → пользователь) — оценить в S2.
- **WebDAV-прокси Taildrive** — всегда с паролем: без него любой локальный пользователь
  читает и пишет все шары от вашего имени (`appctr/drive.go:224`).
- **Секретов нет в argv, unit-файлах, plist и реестре.** P02 читает пароль SOCKS5 из
  окружения — для userspace это нормально (окружение видят тот же UID и root), для
  системного демона нет: `systemctl show -p Environment` и unit читают все, plist
  SMAppService лежит в бандле, `HKLM\…\Services\…\Environment` читают Users; на Linux
  `/proc/<pid>/cmdline` виден всем (прокси control plane с паролем в URL, `--authkey`).
  Варианты: `*_FILE` (root 0600 / systemd `LoadCredential=`) или передача через LocalAPI.
- **ByeDPI** — SOCKS без пароля, который соединяется куда угодно, включая `127.0.0.1`: его
  порт только на loopback, никогда в LAN, и под guard.

**Маршрутизация в нужный tailnet — только по имени.** Все tailnet'ы используют одни и те же
`100.64.0.0/10` и `fd7a:115c:a1e0::/48`, адреса узлов совпадают. PAC маршрутизирует по
суффиксу MagicDNS (`*.<tailnet>.ts.net`, split-домены); голые `100.x` — в «основной» аккаунт.
PAC понимают приложения с системным прокси; ssh, RDP, игры, большая часть CLI — нет: для них
сгенерированный `ssh_config` с `ProxyCommand tailsocks nc --account A %h %p` и та же команда
для других TCP-клиентов. Системный прокси на Windows задаётся на пользователя и может
перебить корпоративный PAC — включать только по явной кнопке.

**Windows с несколькими пользователями.** Upstream-служба пускает одного пользователя за раз,
постоянная подписка приложения на шину заблокирует второго («already in use»). Userspace-инстансы
у каждого пользователя свои — **динамические порты на пользователя**. Политика для TUN-службы
— вопрос автору.

**Повышение привилегий через бинарь службы.** TUN-служба (SYSTEM/root) **никогда** не
запускается из каталога, куда может писать пользователь: не из `%LocalAppData%`, не из
`~/Applications`, не из AppImage, не из версионного каталога пользователя; `wintun.dll` — там
же, где служба (иначе подмена DLL). Только Program Files, `/Applications` (подписанный бандл;
можно ли SMAppService.daemon из `~/Applications` — проверить и запретить), `/usr`/`/opt`
root:root. «Включить TUN» из portable-сборки = установить копию туда. Указатель на текущую
версию — под ACL администраторов. «Здоровье установки» проверяет, что путь службы и все
родительские каталоги не открыты на запись обычным пользователям. Особый случай macOS:
`.app`, перетащенный в `/Applications`, принадлежит пользователю — значит, и демон внутри
бандла. Проверить, сверяет ли launchd/SMAppService подпись демона при каждом запуске; если нет —
демон копируется в root-каталог (`/Library/PrivilegedHelperTools`), а «обновляется вместе с
`.app`» превращается в отдельный шаг с правами.

**Linux-группа `tailsocks` (D4) почти равна root.** Запись в LocalAPI позволяет включить
Tailscale SSH (работает от root) и через Serve/Funnel выставить любой localhost-порт машины,
включая сервисы других пользователей (`ipn/ipnlocal/local.go:5041-5062`,
`ipn/localapi/serve.go:80-110`). Мастер говорит это прямо и добавляет в группу только
владельца.

### 3.6 Особые подсистемы

- **Удалённое управление.** В userspace — как в Android (loopback + whois через netstack).
  В TUN-режиме вариант «слушать `<tailnet-IP>:28115` + whois по адресу пира» **сам Android
  отверг** (`appctr/remote.go:225-245`, `remote_auth.go:105-112`): ядро ОС доставляет пакет на
  tailnet-адрес с любого интерфейса, и на macOS/Windows (weak host, без аналога Linux-правила
  `ts-input`) сосед по LAN может прислать пакет с подделанным `100.x`. Поэтому: слушатель
  привязан к TUN-интерфейсу (`IP_BOUND_IF` / `SO_BINDTODEVICE`), интерфейс входа проверяется
  (`IP_PKTINFO`), главная проверка — токен; в S6 — тест подделанного SYN из LAN. Запасной
  путь — P22. Порт 28115 в P23 зашит константой — у каждого инстанса должен быть свой.
  Удалённо на ПК можно только включать и выключать **уже созданные** шары и папку Taildrop;
  новый путь (на ПК это `/`, `C:\`, `~/.ssh`) добавляется только локально
  (`appctr/remote_files.go:7-12`).
- **Taildrive.** Клиент в TUN-режиме ходит на `100.100.100.100:8080` напрямую. Раздача
  шар на Windows upstream требует GUI-процесса, который поднимает файловый сервер и
  сообщает адрес через LocalAPI `drive/fileserver-address` (`drive/remote_nonunix.go`) —
  у официального это закрытый GUI, у нас — `tailscaled serve-taildrive` + логика `appctr/drive.go`, переписанная на Rust. В
  userspace-режиме клиентский доступ к чужим шарам идёт через SOCKS5-фоллбек
  (`drive_client.go`) или `localapi/v0/dial`; патч D2 снят в раунде 3. Хост на Linux —
  штатный `drive/shares` (tailscaled сам запускает `serve-taildrive` от имени пользователя),
  на Windows/macOS — `tailscaled serve-taildrive`, перезапуск при смене списка шар.
- **Taildrop** (в M1 готов). `tailscaled` пишет принятые файлы в закрытую папку аккаунта (P03, `TS_TAILDROP_DIR`;
  upstream копит их в state-каталоге до `file get`), а прослойка переносит их в папку пользователя.
  Проверку имён делает upstream (`feature/taildrop/fileops_fs.go:201-220`, `taildrop.go:133-177`:
  запрещённые символы, невидимые вроде U+202E, зарезервированные имена Windows) — **свои проверки
  в Rust не пишем** (свежий фикс Android про `..` в имени показывает, как они ошибаются). Прослойка
  ставит принятым файлам Mark-of-the-Web (`Zone.Identifier`, ZoneId=3) и `com.apple.quarantine`, в Linux
  такой метки нет. Для исполняемых (`.exe`, `.lnk`, `.command`, `.desktop`…) есть «Показать в папке», но
  нет «Открыть». Отправляет тоже прослойка: очередь переживает закрытие окна.
- **Логи.** Лог `tailscaled` — файл аккаунта, в который идёт его stderr. Файл и `.1` — примерно по 5 МБ. Наш `tailscaled`
  ограничивает его сам и до записи закрывает в нём пароли прокси, поэтому прослойка для этого не нужна (`patches/desktop/66`).
  Замок на файле показывает, что это делает он. Если замка нет (демон старой версии), лог обрезает и пароли закрывает
  прослойка. После завершения процесса она закрывает пароли, а лишнее обрезает. Переименовывать файл
  нельзя: stderr останется в старом, а Windows не даст переименовать открытый файл. Поэтому файл копируется в `.1` и очищается.
  Свой лог (`tailsocksd.log`) прослойка обрезает сама. **Патч 66 ещё не собирали и не запускали.**
- **«Подключить Taildrive как диск».** Windows WebClient по умолчанию не шлёт Basic по
  `http` (`BasicAuthLevel=1`); значение в HKLM **не менять** (иначе пароли уйдут открытым
  текстом любому WebDAV-серверу) — Digest или https, проверить в спайке. Linux — только
  gvfs (монтирование на пользователя), не davfs2 (root/fstab, на всю систему).
- **DNS-сервер моста (`127.0.0.1:1053`)** на десктопе потребителя не имеет: приложения
  через SOCKS (`socks5h`) резолвят MagicDNS силами TS, порт в системных DNS-настройках не
  указать, а без TUN адреса `100.x` всё равно недостижимы. В Android он нужен TUN-движкам.
  На десктоп его не переносим (правка после критика); вернуться, если найдётся сценарий.

### 3.7 Почему не `tsnet` для одновременных аккаунтов

`tsnet` позволяет держать N узлов в одном процессе, но тогда теряется `cmd/tailscaled`
(наши P02/P20/P29 живут в `cmd/tailscaled/proxy*.go`), HTTP-прокси (`Loopback()` его не
умеет), изоляция падений и «один и тот же бинарь TS во всех режимах». Пул дочерних TS
дороже по памяти (каждый со своим gVisor) — замерить на M1 (**[спайк]**), но код один.
`tsnet` остаётся кандидатом для Tailcat-подобных лёгких узлов.

## 4. macOS: Network Extension или LaunchDaemon

| | open-source TS как LaunchDaemon (utun) | Network Extension (system extension, Developer ID) | NE из App Store |
|---|---|---|---|
| Swift | не нужен: SMAppService и UNUserNotificationCenter из Rust через `objc2` | `NEPacketTunnelProvider`, `OSSystemExtensionRequest`; Go в NE как c-archive (в open-source есть заготовки под тег `ts_macext`) | то же + песочница |
| Аккаунт Apple | Developer ID + нотаризация для нормальной раздачи (технически работает и без) | обязателен, NE-entitlement, подтверждение пользователя | обязателен + ревью |
| До входа пользователя | **да** | нет | нет |
| SSH-сервер, Funnel | да | нет | нет |
| Использовать exit node | **KB: нет; код: не запрещено** — **[спайк]**. Гипотеза: `route add 0.0.0.0/0 -iface utun` конфликтует с существующим default route; лечится патчем (`0/1` + `128/1`). Глобальный DNS через `scutil` upstream уже умеет (`net/dns/manager_darwin.go:127-180`) | да | да |
| Цена | $99/год (если нотаризация) | $99/год + Swift + ревью entitlements | $99/год + ревью + песочница |

**Решение по умолчанию: без NE на старте.** macOS v1 = userspace-инстансы (root не
нужен вовсе) + опциональный TUN через LaunchDaemon. Первый же спайк M0 проверяет exit
node на open-source TS. Если ограничение не снимается desktop-патчем D3, NE переходит в
v1; Swift-часть тогда изолирована в `macos/TailSocksNE/` и говорит с приложением тем же
LocalAPI (TCP + токен, `client/local` умеет). До решения exit node на macOS доступен в
прокси-режиме (SOCKS через exit node идёт в netstack — **[спайк]**).

## 5. Привилегии и установка

| | Windows | macOS | Linux |
|---|---|---|---|
| **Без прав (по умолчанию)** | установка в профиль (`%LocalAppData%\Programs\TailSocks`) или portable zip; TS с `--windows-mode=dev` и своим pipe; админ не нужен ни разу | `.app` в `~/Applications` или `/Applications` | AppImage / tar / пакет; демоны TS как `systemd --user` или отвязанные процессы UI |
| **TUN-демон** | служба «TailSocks» (SYSTEM), `wintun.dll` рядом с exe (подписанный prebuilt WireGuard LLC; текст лицензии на распространение — проверить), нянька `/subproc` и `/firewall` как в upstream | LaunchDaemon через `SMAppService.daemon` (macOS 13+; plist и бинарь внутри `.app`, пользователь одобряет в «Объектах входа»). Запасной путь — `.pkg` с postinstall | systemd unit `tailsocks-tailscaled.service` по образцу upstream (`Type=notify`, `StateDirectory`, `Conflicts=tailscaled.service`; `ExecStopPost=--cleanup` только если официальный не активен — старт и cleanup чистят общие `ts-*` цепочки и DNS) |
| **Кто ставит** | MSI (WiX), один запрос UAC; компоненты: UI, TS, wintun, служба, правило брандмауэра; вариант «без службы» | DMG с `.app`; демон — кнопкой «Включить TUN» в приложении. `SMAppService.daemon` почти наверняка требует нормальной подписи: **macOS без нотаризации = только userspace** | deb/rpm ставят unit, не включая; мастер первого запуска через `pkexec` включает unit |
| **Права в работе** | любой допущенный к pipe пользователь Windows имеет запись | пользователь группы `admin` имеет запись (`isLocalAdmin`) | operator — **настройка профиля**, новый профиль создаётся без неё, поэтому «выдать один раз» не держится. Варианты: desktop-патч «запись разрешена группе `tailsocks`» (как группа `admin` на macOS) или повторная выдача при каждом новом профиле. Без прав — только чтение, UI показывает это и кнопку «Выдать права» (тихо ничего не делает). Вопрос автору, спайк S9 |
| **Автозапуск** | `HKCU\…\Run` для UI (UI поднимает демоны); служба — Automatic | `SMAppService.mainApp` (UI), демоны — launchd-агентом или отвязанно | `systemd --user` (демоны), XDG autostart (UI) |

**TUN — только из per-machine установки.** Служба SYSTEM/root указывает только на бинарь в
Program Files или `/usr` (иначе — повышение прав, см. §3.5; AppImage к тому же монтируется по
новому пути при каждом запуске). Из per-user и portable-сборки кнопка «Включить TUN» ведёт к
установщику. MSI не обновляет установку из одного контекста в другой — per-user и per-machine
встанут рядом (две копии, два автозапуска, два UI): детектор второй копии — в M2.

**Если у пользователя работает официальный Tailscale в TUN-режиме с exit node**, underlay
нашего userspace-демона (control, DERP, WireGuard UDP) пойдёт через его TUN — через exit node
чужого tailnet: в userspace upstream выключает netns (`netns.SetEnabled(!onlyNetstack)`,
`cmd/tailscaled/tailscaled.go:881`). Проверить в S2; desktop-патч — включать netns и в
userspace, если на машине чужой TUN.

**Linux-мелочи.** `pkexec` без polkit-агента (Sway, Hyprland) падает с «No authentication
agent» — явная ошибка и подсказка `sudo systemctl …`. Flatpak не ставит system units и TUN;
трею нужен `--talk-name=org.kde.StatusNotifierWatcher`, автозапуску — Background-портал.
`systemd --user` unit на AppImage ломается при AppImageUpdate (меняется имя файла).

## 6. Репозитории и переиспользование Go-патчей без копипасты

### 6.1 Варианты

| Вариант | Оценка |
|---|---|
| Android-репо как submodule, патчи как есть | только как временный источник: хабы 08/09/19 ломают десктоп, `build.sh` пишет в `TAILSCALE_VERSION`/`SHA256` и требует NDK |
| Форк tailscale с коммитами, `replace` | ломает философию «чистый tarball + sha256 + атомарные патчи» и воспроизводимую сборку F-Droid |
| Синхронизируемая копия / subtree | дрейф |
| **Общий репозиторий `tailsocks-core` + профили патчей** | **рекомендуется**: один бамп версии TS, общие тесты, явные зависимости |

### 6.2 Профили патчей

```
tailsocks-core/patches/
  common/   01 socks-proxy-dial  02 socks5-auth  03 taildrop-dir+progress
            06a hostinfo-app (App=tailsocks через TS_APP/desktop-хук — в Android он в файле `//go:build android`)  07a drive-userdial
            09a netstack-faketun-serviceip  11 noop-dns-fallback  14a dns-forwarder-netstack
            15 dnscache-static-hosts  20 socks5-resilience  23 loopback-guard  27 peer-app
            29 proxy-loopback-guard  H0 tailsocks-hooks
  android/  05 06b 07b 12 13 14b(rescue) 16 18 21 22 24 25 26 28 30
  desktop/  D0 desktop-stubs (быстрый путь, пока хабы не разрезаны)
            D1 windows/macos-names (служба, wintun, ProgramData, ACL, NRPT, hosts, env-файл, ключ политик)
            D3 darwin exit-node routing (если спайк подтвердит)
  series.common  series.android  series.desktop
```

**Разрезка хабов (патч H0).** В upstream-файлы попадают только объявления
`feature.Hook` и вызовы `if f, ok := hookX.GetOk(); ok { f(…) }`; определения
регистрируются в `init()` Android-файлов под их тегами. Десктоп ничего не регистрирует,
заглушки не нужны:

- **08** → `hookNetMon` (бывший `setAndroidNetMon`), `hookTUNMode` (android-vpn),
  `hookLocalAPIListener` (P30); хунк `UseNetstackForIP` для service IP — в common.
- **09** → общая часть (fake TUN, поток к service IP остаётся в gVisor) — в common;
  `isLocalEgress` (25) и `ProcessLocalTCPPort` (22) — hook-поля `netstack.Impl`.
- **19** → `forwardRemoteManagement`, `guardLoopback`, `attachAndroidVPNEgress`,
  `serveTailSocksDrive` — hooks; `guardLoopback` регистрирует common.

Патчи по-прежнему генерируются из диффа `orig/ ↔ tailscale_src/` (правило «не править
`.patch` руками»), но генератор берёт манифест «файл → профиль/патч» из данных, а не из
кода скрипта. `prepare-tree.sh <profile> <out>` качает, сверяет sha256, накладывает
`series.common` + `series.<profile>` с `-F0` и ничего не пишет в свои файлы версий.

### 6.3 Разделение моста

```
tailsocks-core/go/
  core/        переносимое: localapi (через client/local), bus, events, engine_watch,
               status, api, settings_sync, extraargs, serve_services, taildriveaccess,
               netmapcache, taildrop(+send), drive, drive_client, dns, dnscache, log,
               adminhttp, webui, netcheck, remote*, setup*, tailcat*
               (интерфейсы Paths, NetIfaces, Clock)
  supervisor/  запуск и усыновление N инстансов TS (из daemon.go / run.go)
  android/     nativetun, netstate, recovery, netmon_android, pidfd, timezone, linkBinaries
  mobile/      gomobile-фасад package appctr (тонкие обёртки над core)
```

Зависимости от патчей 21/24 и `SIGUSR1` уходят в `android/`; тогда `core` собирается на
macOS/Windows, и 280 тестов идут на трёх ОС (сейчас — только Linux).

**Порядок без поломки Android (пересмотрен после критика):**

0. **Быстрый путь для M0–M1 — без рефакторинга.** Полный Android-набор патчей + один
   desktop-патч `D0-desktop-stubs`. Критик второго раунда **собрал** такое дерево под шесть
   целей с `CGO_ENABLED=0`: все пакеты компилируются, падают только `cmd/tailscaled` и мост.
   Точный список заглушек: Linux — `setAndroidNetMon`; Windows и macOS — ещё
   `androidVPNMode`, `androidVPNTunName`, тип `androidVPNRouter`, `newAndroidVPNTUN` (из
   `android_vpn.go`, `linux`) и `serveTailSocksDrive` (`android_drive.go`, `linux`); мост —
   `netmon.WakePollingMonitors` на macOS/Windows (патч 21 исключён там тегом
   `!windows && !darwin`) и `syscall.SIGUSR1` на Windows. Патч 24 мосту на десктопе не нужен,
   `wlynxg/anet` вне Android — обёртка над `net`. `prepare-tree.sh` обязан повторить
   «load-bearing» шаг `build.sh`: `go get anet@<версия>` + `go mod tidy`. Android не
   трогается.
   **Мост на Windows компилируется, но работает неверно**: `waitProcessGone` проверяет
   процесс через `Signal(0)` (на Windows сразу ошибка — преемник стартует при живом
   предшественнике), `Stop` шлёт `os.Interrupt` (на Windows не работает → `TerminateProcess`
   через 2 с), `killLeftoverDaemons` зовёт `/system/bin/killall` (на десктопе no-op; «починить»
   до `killall` — убить официальный tailscaled и чужие аккаунты). LocalAPI `POST /shutdown`
   требует политику `AllowTailscaledRestart` (без syspolicy — 403). После раунда 3 мост на десктопе не используется: супервизор пишется на Rust (Windows:
   handle + `WaitForSingleObject`, остановка через `/shutdown` с политикой
   `AllowTailscaledRestart` в своём `--syspolicy-file`) — `lifecycle.go:122,263,331` остаются
   только как перечень ловушек. Цена: на десктопе в дереве
   остаются Android-хунки, поэтому нужен аудит их инертности: P12 (сокет 0666 — на
   платформах с peer-credentials права решает `ipnauth`, проверить), P13 (ветки `isAndroid`
   — константа, вырезаются компилятором), P14b (DNS rescue — выключить env), P22 (порт
   remote — инертен без файла-выключателя), P23 (политику генерирует приложение, §3.5).
1. Hooks в патчах-хабах внутри Android-репо при зелёном CI — после M1.
2. Вынос `core/` с фасадом; 3. отдельный репозиторий `tailsocks-core`, submodule в обоих.

Шаги 1–3 — **изменения Android-репозитория, решение автора** (вопрос Q4 в PLAN). До них
desktop-репо подключает Android-репо (только патчи и `TAILSCALE_VERSION`/`SHA256`)
read-only submodule-ом и свой `prepare-tree.sh`, который ничего в submodule не пишет.

### 6.4 Раскладка `tailsocks-desktop`

```
tailsocks-desktop/
├─ core/                  submodule → tailsocks-core (патчи, prepare-tree, go/core)
├─ go/                    module: replace tailscale.com => ../build/ts-src
│  ├─ cmd/tailsocksd/     прослойка; cmd/tailsocks — CLI и `tailsocks mcp`
│  └─ internal/           supervisor, accounts, localapi (обёртка над client/local), protocol
│                         tailscaled и tailscale собираются из build/ts-src; хелперы Tailcat — M2
├─ crates/                Cargo workspace
│  ├─ tailsocks-app/      eframe: окно, экраны, i18n
│  ├─ tailsocks-backend/  интерфейс `Backend`, клиент протокола прослойки, подделка для тестов
│  ├─ tailsocks-tray/     tray-icon / ksni
│  ├─ tailsocks-platform/ single instance, автозапуск, keyring, уведомления, SMAppService, tailsocks://
│  ├─ tailsocks-updater/  манифест, minisign, запуск установщика
│  └─ tailsocks-worldmap/ полигоны суши из Android + egui Painter
├─ schema/                протокол прослойки: примеры запросов, ответов и событий для тестов Go и Rust
├─ i18n/{en,ru}/          Fluent .ftl (+ конвертер из Android strings.xml)
├─ macos/                 Info.plist, entitlements, LaunchDaemon plist, (позже) TailSocksNE/
├─ packaging/{windows,macos,linux}/
├─ scripts/
├─ .github/workflows/
├─ docs/                  (+ _RU после старта кода)
├─ CLAUDE.md, agents.md   инварианты из Android
└─ build/                 (gitignored) ts-src, orig, артефакты
```

## 7. Сквозные вопросы

### 7.1 Автообновление

| Вариант | Вывод |
|---|---|
| velopack | хорош для per-user; обновлять per-machine службу и wintun им неудобно — только для portable/userspace-канала, если понадобится |
| self_update | только бинарь — нет |
| Sparkle / WinSparkle | нужна ObjC-обвязка, нет Linux — нет на v1 |
| **Свой минимальный апдейтер** | **да, и навсегда минимальный**: проверить манифест → скачать → проверить подпись ed25519/minisign (как upstream `distsign`) → запустить установщик (MSI сам делает откат; на macOS — замена `.app`, демон SMAppService внутри бандла обновляется вместе; Linux — пакетный менеджер / AppImageUpdate). Каналы stable/beta по тегу `-beta.N`, как в Android. Защита: номер версии в подписанном манифесте и отказ от отката на более старую; план ротации ключа minisign (второй ключ в клиенте заранее); что делать при компрометации аккаунта релизов — записать в `SECURITY.md` |

Установщик после проверки подписи не запускается из `%TEMP%` (процесс того же пользователя
успеет подменить файл между проверкой и повышением через UAC): копия в каталог только для
администраторов или Authenticode-проверка самим установщиком.

**Upstream-апдейтер выключен всегда** (`ts_omit_clientupdate`): на Debian он ставит
официальный пакет `tailscale`, на Windows — официальный MSI, а запустить обновление может и
control plane.

### 7.2 Секреты

- Ключи узла — в state TS, владелец TS. Системный: `%ProgramData%\TailSocks` (ACL
  SYSTEM + Administrators), `/Library/TailSocks` (0700 root), `/var/lib/tailsocks`.
  Userspace: каталог пользователя 0700. `--encrypt-state` (TPM) — опция, решение автора:
  ломает перенос state на другую машину.
- Токены Admin API, OAuth, пароли SOCKS5/WebDAV, ключ бэкапа — `keyring-core` + стор ОС.
  На Linux без Secret Service — явная ошибка и предложение «зашифрованный файл по
  паролю»; в открытом виде молча ничего не сохраняется.

### 7.3 Трей, один экземпляр, автозапуск

- `tray-icon`: на macOS к моменту создания иконки уже должен крутиться цикл событий — в
  примере egui иконка создаётся **внутри** creator-замыкания `run_native`, а не до него
  (правка после критика). Главная ловушка: события меню и трея разбираются в `update()`, а
  при скрытом или свёрнутом окне eframe его не вызывает (невидимые окна на Windows не
  получают `RedrawRequested`) — трей «молчит». Нужен `MenuEvent::set_event_handler` с
  `ctx.request_repaint()` или прокси в winit-цикл — проверить в S1. На Linux — встроенный в
  `tray-icon` бэкенд `ksni` (SNI по D-Bus, без GTK; отдельный крейт не нужен). В Windows-ВМ и
  RDP без 3D wgpu уходит на WARP, а glow — на GDI OpenGL 1.1: проверить в S1. GNOME без AppIndicator — иконки нет:
  первый запуск проверяет SNI-хост (`org.kde.StatusNotifierWatcher`) и говорит об этом
  явно; повторный запуск показывает окно.
- Один экземпляр UI — local socket **по пути в каталоге пользователя с проверкой
  владельца** (не abstract/namespaced: там любой пользователь может слать argv или занять
  имя заранее); повторный запуск передаёт argv / `tailsocks://` первому. Грамматика ссылки —
  только id экрана, без предзаполнения полей (иначе `tailsocks://login?server=…` уводит
  в чужой tailnet).
- macOS: activation policy accessory (без иконки в Dock, когда окно скрыто).
- Если eframe и трей не уживутся на macOS — трей уходит в отдельный маленький процесс;
  источник истины всё равно приложение, перестройка дешёвая.

### 7.4 i18n

Fluent (`fluent-bundle`), `i18n/{en,ru}/*.ftl`; конвертер из Android `values*/strings.xml`
(en, ru, zh-CN, zh-TW, ko, ja) для совпадающих строк. Правило Android «каждая строка
сразу EN+RU» — проверка в CI. Кириллица есть в шрифтах egui по умолчанию, CJK — из
системы.

### 7.5 Ограничения egui

| Ограничение | Где больно | Обход |
|---|---|---|
| Wayland: ненадёжная вставка, нет drag&drop | Taildrop перетаскиванием | кнопка «Отправить…» (портал), пункт в файловом менеджере, `tailsocks send` |
| IME на native не подтверждён | ввод CJK | ручной тест в M0 |
| AccessKit на native не проверен | экранные дикторы | тест Narrator/VoiceOver/Orca в M2; все действия дублируются в трее и CLI |
| Карта мира | exit-ноды, карта tailnet | полигоны суши из Android (`WorldLand*.kt`) + `egui::Painter`: офлайн, без tile-серверов и утечки местоположения в OSM |
| wgpu в долгоживущем фоне | память трей-приложения | renderer `glow` или уничтожение viewport при скрытии — замерить |
| Нет нативных виджетов | «выглядит как ОС» | пресеты под ОС поверх `Visuals`, системный акцент и тема, Mica/Acrylic — из нашего набора egui (PLAN §2.1a) |
| Viewport из трея при скрытом окне падает на Windows | окно из меню трея | свой патч eframe (`pinus-egui-kit`) |

### 7.6 MCP

MCP-клиент сам запускает `tailsocks mcp` от имени пользователя и общается с ним
через stdin/stdout. TCP-порт не нужен. Для удалённой машины или WSL клиент может запустить ту же
команду через SSH или `wsl.exe` (проверить в M1.5).
- Это тонкий клиент прослойки `tailsocksd`, без отдельного состояния (раунд 4; ниже «напрямую в LocalAPI» читать как «через прослойку»). Чтение идёт напрямую в
  LocalAPI живых демонов; для данных, которые есть только у приложения, нужно запущенное
  приложение, иначе понятная ошибка.
- stdout занят протоколом, логи пишем только в stderr или файл. Библиотеку и версию
  протокола выбираем в M1.5 после проверки.
- На Windows `tailsocks mcp` и CLI держат свою шину, пока работают: иначе без открытого приложения и
  Unattended демон отключается после каждого запроса (S2). Закончили — он
  отключится, и ответ должен это показать, если прокси был нужен дальше.
- Инструментов немного, с постоянными именами и схемами. Долгие операции имеют таймаут и отмену.
- Доступ только по токену с уровнем (Q27, [MCP.md](MCP.md)). Инструменты выполняет и права проверяет прослойка,
  `tailsocks mcp` только передаёт вызовы. Вопрос, если он нужен, показывает приложение. На уровне «полный доступ»
  вопросов нет. Управления TUN нет ни на одном уровне (Q26).
- Приложение само не меняет конфиги MCP-клиентов: показывает готовый фрагмент и кнопку
  «Копировать», а также команду проверки `tailsocks mcp --check`.

**MCP: уроки AppFunctions на Android** (ответ головной сессии, 2026-11-30; проверка на POCO только на
чтение, сами функции не вызывались). Система видит все 14 функций. Почему ими не может
пользоваться ассистент, не доказано; главная гипотеза — для сторонних приложений Gemini пока
открыт только в закрытом preview. MCP от одного ассистента не зависит, но в AppFunctions
раньше были и наши ошибки, и их надо не повторить:
- **Регистрация не доказывает, что вызов работает.** На Android сервис был `abstract`, а потом
  функции не индексировались, хотя сборка проходила. Проверяем весь путь на релизной сборке: клиент нашёл
  сервер, получил список инструментов, вызвал, демон изменился. Нужен и свой тестовый клиент в CI.
- **Один путь записи** для UI, CLI и MCP. На Android `selectExitNode` и `connect` писали только IP, а
  `setMagicDns` и `setAllowLanAccess` — ключи, которые никто не читал; первые два при этом отвечали
  «успех». Это уже исправлено.
- **После изменения перечитываем состояние демона** и различаем «запрошено», «применяется»,
  «применено», «отказ» и «таймаут». Ошибка — `isError` с причиной, а не `success=true`
  и не пустой список. По коду Android, недоступный демон сейчас выглядит как «узлов нет».
- **Если часть запроса отброшена** (например, недопустимые флаги ByeDPI), это видно в ответе.
- **Статус показывает отдельно** MCP-сервер, каждый демон и TUN.
- **Журнал вызовов без секретов** (токен, инструмент, аккаунт, результат, время) виден в UI: сразу понятно,
  дошёл ли вызов. Его ведёт прослойка, и при закрытом приложении тоже. Имя токену даёт пользователь, а не клиент.

**MCP: модель угроз.** Клиент запускает сам пользователь, с правами пользователя. Недоверенные
данные приходят от пиров. Имена узлов, Hostinfo, имена файлов Taildrop и комментарии политики задают пиры —
это путь для prompt injection. Read-инструменты никогда не отдают токены, auth keys,
пароли и токены спаривания; окно подтверждения показывает изменение, которое отрисовал
приложение, а не текст агента.

### 7.7 Системное «Поделиться»
Требование автора (2026-11-30): «SHARE для поделиться что в винде, что в макоси». Делаем в обе стороны.

**Другая программа → TailSocks** (файлы, ссылки, текст). Открывается экран «аккаунт → устройство →
отправить». Без выбора пользователя ничего не уходит. Расширение или второй запуск только передаёт
файлы основному приложению, а отправляют их прослойка и Taildrop. Имён и адресов tailnet у расширения
нет. Ошибка видна пользователю, временные копии удаляются после отправки или отмены.

**TailSocks → другая программа:** принятый файл, адрес устройства. Ссылка для входа и auth key не передаются.
Написано в M1, **не собиралось и не запускалось**: `share.rs`. Передать можно только файл или IP-адрес, строку
передать нельзя. Файл передаётся без нашей копии, и его метку «из интернета» мы не трогаем. Останется ли она у копии в
другой программе, не проверяли. На macOS меню открывается после кадра egui: у меню свой цикл событий, а winit
в это время ещё обрабатывает щелчок. В Linux кнопка неактивна, подсказка это объясняет. Порталы не проверяли.

**Windows** (`share/win.rs`, общая часть с тестами — `share/offers.rs`). Решения приняты по исходникам крейтов:
- **Зависимость:** крейт `windows` 0.62.2, только для Windows. Его и все его крейты уже использует
  `tauri-winrt-notification`, они есть в `Cargo.lock` и скачаны, новых крейтов нет. Включены
  `ApplicationModel_DataTransfer`, `Storage_Streams` (без неё нет `StorageFile`) и `Win32_UI_Shell`. Размер не измеряли.
- **Когда открывается:** winit откладывает вложенные события, но **не перерисовку**: на ней он аварийно завершится. Вызов COM может
  запустить цикл сообщений, поэтому щелчок только запоминает, чем поделиться, и ставит таймер потока. Его вызывает
  цикл сообщений winit, когда сам winit ничего не обрабатывает. Это поток окна, winit уже сделал его STA.
- **Окно:** eframe отдаёт `HWND` через `raw-window-handle`, но для этого нужна ещё одна прямая зависимость. Берём
  `GetActiveWindow` в момент щелчка: он видит только окна своего потока. Если активного окна нет, показываем ошибку.
- **Обработчик `DataRequested`** нужен и после `ShowShareUIForWindow`, поэтому остаётся до следующего щелчка. Все обработчики
  берут только последний выбор. Поэтому даже обработчик закрытого окна или тот, который не удалось снять, не отдаст
  старое. Если окно «Поделиться» не открылось из-за ошибки, отдавать нечего.
- **Файл** открывает Windows, асинхронно и только для чтения, поток окна не ждёт. Запрос на это время откладывается
  (`GetDeferral`) и всегда завершается, в том числе после ошибки. Заголовок — «Файл» или «IP-адрес», без имён
  устройств, людей и сетей. Имя самого файла другая программа увидит.
- **Ошибки** приложение показывает само. Они идут через `Shell`, который живёт дольше окна, поэтому поздняя ошибка
  дождётся следующего окна. Если Windows уже ждёт данные, ошибка будет и в окне «Поделиться». Если системе нечего открыть
  (`IsSupported`), первый щелчок покажет ошибку, а дальше кнопка неактивна. Иногда Windows сообщает об успехе, но
  ничего не открывает. Поэтому если за 10 секунд она не запросила данные, приложение предупреждает.
- **Отмена** ничего не требует. Закрытие окна ничего не отправляет: файл уже могла получить только та программа,
  которую выбрал пользователь.

| | TailSocks в меню | «Поделиться» из TailSocks |
|---|---|---|
| Windows | нужна package identity: пакет с внешним расположением (почти пустой MSIX рядом с обычным установщиком) и `windows.shareTarget`. Подпись — сертификатом, которому доверяет компьютер. Windows 10 2004+ ([пакет](https://learn.microsoft.com/windows/apps/develop/windows-integration/integrate-sharesheet-unpackaged), [приём](https://learn.microsoft.com/windows/apps/develop/windows-integration/integrate-sharesheet-receive)) | `IDataTransferManagerInterop`, по документации работает и без пакета ([отправка](https://learn.microsoft.com/windows/apps/develop/windows-integration/integrate-sharesheet-send)) |
| macOS | расширение `.appex` (`com.apple.share-services`) внутри `.app`; нужна подпись | `NSSharingServicePicker` |
| Linux | единого меню нет: пункт в файловом менеджере; что умеют порталы, проверить | пока «недоступно»; что умеют порталы, проверить |

**Зависимости.** Подпись (Q6): без неё это только для разработки. Портативная версия в меню Windows сама
не появится, у неё остаются окно, drag&drop и, если проверим, «Отправить». Всё остальное готово: Taildrop в
протоколе прослойки, экран отправки и `--send`, который передаёт файлы уже открытому приложению.

**TailSocks в системном меню: проект** (предложение, кода нет, всё проверить в спайке).
1. Расширение или вход Windows не знает аккаунтов, устройств и ключей и ничего не отправляет. Оно собирает
   файлы в новую закрытую папку со случайным именем. Текст и ссылка сохраняются как `.txt`, ссылка не открывается. Список
   файлов записывается последним, поэтому папка без него считается неполной. Если места нет или копирование не удалось, ошибка показывается прямо в меню.
2. Приложение получает **только имя этой папки**, а не путь. Оно ищет её лишь в своём общем каталоге,
   проверяет, что это обычные файлы, а не ссылки за его пределы, и открывает экран отправки. Неизвестное имя или
   неполная папка — видимая ошибка. Другая программа может в худшем случае открыть этот экран, но без выбора
   пользователя ничего не отправится.
3. Папка удаляется после отмены и когда файлы отправлены. Пока хоть один файл в очереди или его можно
   отправить ещё раз, она остаётся. После сбоя приложение при запуске сначала спрашивает очередь у
   прослойки. Если прослойка не отвечает, ничего не удаляется.
4. **macOS:** `.appex` (`com.apple.share-services`) внутри `TailSocks.app`. Общий каталог — группа приложений
   (App Group), а имя папки передаётся своей схемой URL. Обе части подписывает одна команда разработчика (Team ID).
5. **Windows:** пакет с внешним расположением объявляет `windows.shareTarget` и запускает обычный
   `tailsocks-desktop.exe`. Он читает `ShareOperation`, копирует файлы по правилам из пункта 1 и передаёт имя
   папки уже открытому приложению. О завершении (`ReportCompleted`) он сообщает только после копирования.

**Метка «из интернета».** При копировании через общий каталог она может пропасть. Если она была у исходного файла,
она должна остаться и у копии. Если система не позволяет её проверить или сохранить, приложение говорит об этом.

**Другие точки входа (предложение автора):** пункт в контекстном меню, «что в новое, что в старое», и
небольшое окно для перетаскивания. Открывают тот же экран отправки. «Поделиться» они не заменяют.

| | Новое меню Windows 11 | Старое меню («Показать дополнительные параметры», Windows 10) | macOS |
|---|---|---|---|
| Как | `IExplorerCommand` и **тот же подписанный пакет**, что для «Поделиться» ([документация](https://learn.microsoft.com/windows/apps/desktop/modernize/integrate-packaged-app-with-file-explorer)) | команда в реестре пользователя (`HKCU`), по нашей оценке без подписи и прав администратора; проверить | «Сервисы» или быстрое действие Finder; проверить, нужна ли подпись |
| Портативная версия | нет | включает пользователь, в настройках есть «убрать» | проверить |

В старом и новом меню не должно быть двух одинаковых пунктов. При удалении приложения убираем только свои
записи. **Окно для перетаскивания** появляется у края экрана, пока пользователь тащит файлы.
Выключено по умолчанию; это наш выбор, автор может его изменить. На macOS и Windows проверить, можно ли узнать
о перетаскивании без особых разрешений, глобальных перехватов мыши и ложных срабатываний. Если нельзя,
окно открывает значок в трее или горячая клавиша. Wayland, скорее всего, такого не даст.

**Проверить в спайке:**
- Windows: вся цепочка с тестовым сертификатом **только в одноразовой ВМ**; обновление и удаление
  пакета; нужны ли админ и установка на всех;
- macOS: нужен ли расширению App Sandbox при Developer ID (официального ответа Apple не нашёл),
  группа приложений или другой способ передать файл, размер, появление через `pluginkit`;
- оба: большие файлы, папки, несколько файлов, закрытое приложение, несколько аккаунтов,
  устройство не в сети.

## 8. CI, сборка, подпись

**Что уже есть** (команды — в [BUILDING.md](BUILDING.md)):
- GitHub только собирает. `build.yml` по тегу `v*`, для pull request и вручную собирает пять пакетов, каждый на своей
  системе (`macos-15`, `macos-15-intel`, `windows-2025`, `ubuntu-22.04`, `ubuntu-22.04-arm`; для Linux нужна glibc 2.35),
  и проверяет, что каждая программа запускается (`scripts/smoke.sh`). По тегу `v*` он ещё делает
  черновик выпуска с `SHA256SUMS`, публикует его человек. Тестов в нём нет: их запускают на своих компьютерах
  (`scripts/pre-push.sh`, `scripts/check.sh`, `scripts/vm-check.sh`). Полные наборы тестов на раннерах GitHub есть в
  `deep.yml`, но только по ручному запуску или тегу `deep-*`. Установщиков, universal-сборки для macOS,
  minisign, SBOM и подписей (кроме ad hoc на macOS) нет.
- **Эти файлы ещё не запускались:** remote нет, закреплённый коммит Android не опубликован, а в
  `build.yml` у двух действий ещё не указан коммит.

Таблица ниже — план полной поставки. Решения в ней прежние, уже сделанное отмечено.

| Этап | Где | Как |
|---|---|---|
| prepare | ubuntu | общее дерево и кэш по `версия TS + sha256(series + patches)`. **Сейчас:** `scripts/prepare-tree.sh` на каждом раннере; позже — из отдельного репозитория ядра |
| Go (TS, CLI `tailscale`, хелперы) | один ubuntu, кросс-компиляция | `CGO_ENABLED=0` для windows/darwin/linux × amd64/arm64; `-trimpath -buildvcs=false -ldflags "-s -w -buildid="` (TS на Windows запускать с `CREATE_NO_WINDOW` — иначе при входе мелькают консоли); desktop-набор тегов (не Android-набор, и всегда `ts_omit_clientupdate`); `go test` на трёх ОС |
| Rust | нативные раннеры | Windows MSVC (Go не линкуется — проблем нет), macOS arm64+x86_64 → `lipo`, Linux на старом glibc: `ubuntu-20.04` закрыт, поэтому glibc 2.31 — контейнер bullseye или `cargo-zigbuild --target …gnu.2.31` (Go-бинари статические, касается только Rust). `macos-13` закрыт (декабрь 2025) — macOS 13 в CI не проверить, только руками; `macos-15-intel` — последний x86-раннер (до ~августа 2027). Darwin-Go собирается на Linux, склейка `lipo`/подпись — на macOS-раннере или `llvm-lipo` + rcodesign. Сборка `tailscaled` — ≈23 с на цель (замер критика), шесть целей — минуты |
| macOS | macOS | `.app` → `codesign --options runtime` → `notarytool` → `stapler` (или `rcodesign` из Linux) |
| Windows | windows | WiX → MSI; подпись: **Azure Artifact Signing для частных лиц — только США и Канада**; SignPath Foundation требует OSI-лицензию, **хотя бы один предыдущий релиз** и ревью сторонних бинарей (wintun.dll) — заявка реальна после первой беты; запасной путь — покупной OV-сертификат. wintun.dll уже подписан |
| Linux | ubuntu | deb/rpm (nfpm, как upstream), AppImage (userspace), Flatpak позже |
| Релиз | ubuntu | SHA256SUMS, minisign-манифест апдейтера, SBOM, stable/beta по тегу |
| Smoke | три ОС | userspace-TS без логина; Windows с `--windows-mode=dev`. **Сейчас** это часть `check.sh`: тесты Go и Rust управляют настоящим `tailscaled` через прослойку, с локальным control-сервером. Готовый архив после сборки никто не запускает |
| Воспроизводимость | — | Go-бинари побайтово (как Android для F-Droid); Rust — `SOURCE_DATE_EPOCH`, `--remap-path-prefix`, `Cargo.lock`; установщики и подписи по природе не воспроизводимы, сверяются неподписанные бинари |

## 9. Риски

| # | Риск | Митигация |
|---|---|---|
| R1 | macOS: open-source TS не использует exit node | спайк M0; патч D3 или NE (Q3 в PLAN); до тех пор exit node на macOS — в прокси-режиме |
| R2 | Windows: зашитые имена не дают поставить наш TUN рядом с официальным | патч D1; до него TUN на Windows — только без официального |
| R3 | Два TUN-демона на машине | детектор официального (служба/сокет/интерфейс), наш TUN блокируется с объяснением и альтернативами; на Linux проверка — в демоне до `CleanUp` (S2: иначе чужая связь рвётся) |
| R4 | LocalAPI наших демонов доступен чужим | только сокет/pipe пользователя, peer-UID/owner, без TCP; тест «чужой UID получает отказ с причиной»; матрица прав по ОС и endpoint (раунд 3) |
| R5 | Разрезка хабов ломает Android | сначала hooks внутри Android-репо при зелёном CI (`go-tests.sh` + сборка APK), потом вынос |
| R6 | eframe + трей на macOS, GNOME без SNI | прототип M0; отдельный трей-процесс как запасной путь |
| R7 | Wayland DnD/буфер, IME, AccessKit | альтернативные пути, ручные тесты |
| R8 | Подпись: цена и доступность программ Apple/Microsoft для автора | проверить до M2; запасной путь — неподписанные бета-сборки Linux/Windows |
| R9 | Память N userspace-инстансов | замер на M1, предупреждение в UI |
| R10 | Дефолт P23 закрывает сценарий «пиры ходят на мой localhost» | решение автора (Q7); отказ виден в логе и на экране Exposure |
| R11 | Гонка с официальным GUI за Taildrive-файлсервер и Taildrop | детектор, приложение уступает и сообщает |
| R12 | LocalAPI внутренний, меняется между версиями | приложение пиннит версию TS; для чужого TS — сверка `Tailscale-Version` и пометка «не проверено» |
| R13 | Брандмауэр Windows и порт 28115 | правило в MSI только на интерфейсе Tailscale |
| R14 | Торговая марка «Tailscale» | не использовать в названии; формулировки — автору |
| R15 | Windows: демон без клиента простаивает → рестарт приложения рвёт туннели | `ForceDaemon` на инстансах, проверка в S2/S4; иначе честно «обновление перезапускает туннели» |
| R16 | Одновременные аккаунты: tailnet'ы достают друг друга через loopback; локальные прокси без пароля | политика guard на все порты всех инстансов, HTTP только с паролем (§3.5) |
| R17 | Наш TS читает env-файл, политики и логи официального | D1 расширен, `TS_LOGS_DIR` на инстанс, решение про syspolicy |
| R18 | Linux: operator слетает на новом профиле | спайк S9, патч «группа tailsocks» или повторная выдача |
| R19 | Userspace на практике: брандмауэр Windows спрашивает про UDP (без админа не разрешить — больше DERP), Defender/SmartScreen на неподписанных сетевых бинарях, macOS 15+ Local Network privacy (без разрешения нет p2p в LAN), лимит пути unix-сокета 104 байта на macOS | всё — в S2; короткие пути сокетов (`$TMPDIR`/`/tmp/ts-<uid>/`), подпись к публичной бете |
| R21 | Политика guard и выключатель remote на Windows — в общем пространстве имён pipe (`\\.\pipe\tailnet-reach`) | явный путь к состоянию инстанса в D0/D1, тест «чужой процесс создал этот pipe» (§3.5) |
| R22 | Управление процессами на Windows | супервизор на Rust в M0 (S4), мост не используется |
| R23 | Underlay нашего демона уходит в TUN официального с exit node | S2; детектор чужого exit node/TUN и строка в UI (патч D7 снят в раунде 3) |
| R24 | macOS 15+ Local Network privacy: исключений для launchd-агентов нет, разрешение привязано к подписи; без него отваливаются LAN-Headscale и прямые пути к LAN-пирам; короткоживущий процесс алерт не получает | macOS-бета — после Developer ID; health распознаёт отказ LNP и говорит об этом (Apple TN3179) |
| R20 | Чистка при удалении **и после сбоя** (NRPT — только свои правила: D2 показал, что `--cleanup` их не убирает): службы, wintun (`uninstallWinTun` есть в upstream), NRPT, `/etc/resolver`, ключ `scutil`, unit'ы, `SMAppService.unregister`, keyring, logout узлов перед удалением state | пункт в M2 и в чек-листе каждой ОС |

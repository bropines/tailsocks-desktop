# Официальные клиенты Tailscale для Windows, macOS и Linux

Как они устроены, что из этого можно взять, где у них
дыры. Источники: исходники tailscale v1.104.5 (`appctr/tailscale_src` Android-репозитория,
чистый upstream — `appctr/orig`; пути ниже — от корня исходников), документация
tailscale.com/kb и открытые issues github.com/tailscale/tailscale (реакции на 2026-11-29).
Полные заметки исследования: `side-session-notes/…/desktop-plan/03-official-source.md` и
`04-official-pain-web.md`.

## 1. Что открыто, а что нет

Репозиторий `tailscale/tailscale` открыт под BSD-3-Clause: tailscaled, CLI, LocalAPI,
`client/local` (Go-клиент LocalAPI), `tsnet`, Linux-трей `client/systray`, веб-клиент
`client/web`. **GUI для Windows и macOS закрыты** (README: «small GUI wrappers … not open
source»). В дереве от них остались только следы: `tsgui.dll` и MSI `-winui` в
`clientupdate/clientupdate_windows.go`, `tailscale-ipn.exe` в `util/osshare`,
`version/prop.go` с вариантами macOS, заглушки `sysext`/`vpn-config` в
`cmd/tailscale/cli/configure_apple.go`. Сборщиков MSI/pkg/DMG, Authenticode-подписи и
нотаризации в открытом коде нет (`cmd/dist` собирает только tgz/deb/rpm/Synology/QNAP).

Вывод: всё, что над tailscaled, — трей, окна, установщики, подпись, обновление на macOS,
Taildrive-хост на Windows, «Send with Tailscale» в Проводнике — придётся делать самим.
Зато серверная часть (tailscaled + LocalAPI) одинакова на всех ОС и полностью открыта.

## 2. tailscaled на каждой ОС

| | Windows | macOS (open-source tailscaled) | Linux |
|---|---|---|---|
| Как живёт | служба SCM `Tailscale`; родитель-«нянька» запускает тот же exe с `/subproc`, LocalAPI в нём; отдельный `/firewall` — killswitch на WFP | LaunchDaemon `com.tailscale.tailscaled` (`tailscaled install-system-daemon`, `cmd/tailscaled/install_darwin.go`) | systemd `tailscaled.service`, `Type=notify`, `Restart=on-failure` |
| TUN | wintun (`wintun.dll` рядом с exe), адаптер `Tailscale` с фиксированным GUID | `utun` | `tailscale0`, root или `CAP_NET_ADMIN` |
| Без прав | `--tun=userspace-networking` не создаёт wintun (на живой Windows не проверено); `--windows-mode=dev` — запуск не службой, pipe `\\.\pipe\tailscale-<SID>` только для владельца | `userspace-networking` без root | `userspace-networking` без root, state в `$XDG_DATA_HOME/tailscale` |
| Состояние | `%ProgramData%\Tailscale\server-state.conf`, ACL SYSTEM+Administrators | `/Library/Tailscale/tailscaled.state` | `/var/lib/tailscale/tailscaled.state` |
| LocalAPI | named pipe `\\.\pipe\ProtectedPrefix\Administrators\Tailscale\tailscaled` (создать может только админ — так клиент знает, что это служба); SDDL пускает Users и SYSTEM | unix-сокет `/var/run/tailscaled.socket` | unix-сокет `/run/tailscale/tailscaled.sock` |
| Права LocalAPI | любой допущенный пользователь — чтение и запись; «один пользователь за раз», второй получает `Tailscale already in use by …` | запись: root, uid демона, `--operator`, группа `admin`; остальные — только чтение | запись: root, uid демона, `--operator`; остальные — только чтение |

Ссылки: `cmd/tailscaled/tailscaled.go` (флаги, `--windows-mode` стр. 225), 
`cmd/tailscaled/tailscaled_windows.go`, `install_windows.go`, `paths/paths.go`,
`safesocket/pipe_windows.go`, `safesocket/unixsocket.go`, `ipn/ipnauth/ipnauth.go:166-225`,
`ipn/ipnserver/server.go:340-455`.

**macOS GUI-варианты** (App Store с Network Extension и Standalone с System Extension)
поднимают LocalAPI на `127.0.0.1:<порт>` с токеном, который лежит в файлах
`sameuserproof-*` в `/Library/Tailscale` (`safesocket/safesocket_darwin.go`; серверную
`InitListenerDarwin` зовёт закрытый код). `client/local` умеет к ним подключаться, но:
у Standalone файл токена `sameuserproof-<порт>` — 0640 root:admin, то есть пользователю без
прав admin недоступен; токен App Store-варианта лежит в контейнере приложения и ищется
через `lsof` (`safesocket_darwin.go:236-344`). И наоборот: **без `UseSocketOnly=true`
`client/local` на macOS сначала идёт к официальному GUI, даже если задан свой `Socket`** —
наши демоны надо адресовать с этим флагом (`client/local/local.go:84-150`).

Общие защиты LocalAPI (`ipn/localapi/localapi.go:245-290`): запрос с `Referer`/`Origin`
или чужим `Host` получает 403 (защита от CSRF и DNS rebinding). Наш клиент не должен
слать эти заголовки.

## 3. Профили и мульти-аккаунт

Один демон хранит несколько профилей, **активен один** (`ipn/ipnlocal/profiles.go`,
`SwitchProfile` → `resetForProfileChangeLocked` сбрасывает netmap и control client). На
весь демон общие: machine key, TUN, DNS, порт WireGuard. Два tailnet одновременно в
одном демоне не работают; для этого нужны отдельные демоны (разные `--statedir`,
`--socket`, `--port`) или `tsnet`-узлы. Это самый старый открытый запрос — tailscale#183
(2020, 349 реакций).

На Windows профиль принадлежит пользователю (SID); пока подключён один пользователь,
другой ждёт. `Prefs.ForceDaemon` (unattended) держит демон без GUI, но тогда настройки
меняет только владелец режима (KB 1088).

## 4. Варианты на macOS

По [KB 1065](https://tailscale.com/kb/1065/macos-variants):

| | App Store (NE) | Standalone (sysext) | open-source tailscaled |
|---|---|---|---|
| GUI | да | да | нет |
| Работает до входа пользователя | нет | нет | да |
| Автообновление | App Store | Sparkle | нет |
| Exit node — использовать | да | да | **нет** (только раздавать) |
| Funnel | нет | нет | да |
| Tailscale SSH-сервер | нет | нет | да |
| Taildrop | да | да | неполный |

App Store и Standalone не уживаются на одной машине. В open-source есть только третий
вариант; NE/sysext-обвязка (тег `ts_macext`) закрыта.

**Важно для нас:** «нельзя использовать exit node» у open-source tailscaled на macOS — это
то, что надо проверить первым делом, если идём без Network Extension (см.
[ARCHITECTURE.md §3](ARCHITECTURE.md)). Причина в KB не названа; в коде запрета на
darwin нет (`checkExitNodePrefsLocked` блокирует только Synology/QNAP) — вероятно, дело в
маршрутах/DNS utun-варианта. Не проверено.

## 5. Linux

Официального полноценного GUI нет. Есть `tailscale systray` (`client/systray`, ~850 строк
на `fyne.io/systray`, бета с 1.88): Connect/Disconnect, переключение профилей, exit node
(Mullvad страна/город, recommended), «More settings» открывает веб-клиент. **Не умеет:**
вход из меню, список пиров, Taildrop, настройки, health-предупреждения, Taildrive, SSH.
Нужны D-Bus и StatusNotifierItem (GNOME — расширение AppIndicator), XFCE не поддержан,
в GNOME Mullvad только до уровня страны (KB 1597). Для управления без sudo — `tailscale
set --operator=$USER`; это настройка **профиля**: новый профиль создаётся без неё
(`ipn/ipnlocal/profiles.go:837-860`), а «админской группы» на Linux нет. Сторонние: Trayscale (GTK4, MIT, ~1100★), KTailctl (KDE, GPL-3,
~330★: фильтры пиров, мульти-аккаунт, флаги стран), несколько трей-клиентов.

`tailscale web` (`client/web`) — веб-интерфейс на `localhost:8088`, сделан для NAS.

## 6. DNS

В `userspace-networking` демон DNS ОС не трогает вообще. С TUN (`net/dns/manager_*.go`):

- **Windows:** NRPT-правила для split DNS (до 50 доменов на правило; групповые политики
  могут перезаписать — есть `gp.ChangeWatcher`), «catch-all» правило против утечки при
  exit node, MagicDNS-имена в `hosts`.
- **macOS:** `/etc/resolver/<домен>` для split DNS, глобальный резолвер через `scutil`.
- **Linux:** systemd-resolved / NetworkManager / resolvconf / прямое редактирование
  `/etc/resolv.conf`; «DNS fight» при чужой перезаписи — health `resolv-conf-overwritten`.

Health-коды, которые GUI должен понимать и объяснять человеческим языком
(`health/warnings.go`, `tsconst/health.go`): `dns-set-os-config-failed`,
`dns-forward-failing`, `dns-empty-base-config`, `resolv-conf-overwritten`,
`set-network-category-failed` (Windows), `macos-screen-time-controlclient`,
`docker-stateful-filtering`, `no-derp-connection`, `mapresponse-timeout`,
`tls-connection-failed`, `state-store-health`, `ip-forwarding-off`, `update-available` и др.

## 7. Фичи по ОС (что умеет upstream-демон)

| Функция | Windows | macOS tailscaled | Linux |
|---|---|---|---|
| Использовать exit node | да (+ WFP killswitch) | KB: нет, код: не запрещено — проверить | да |
| Быть exit node / subnet router | да, через netstack с SNAT (`handleSubnetsInNetstack`) | да, через netstack | да, через ядро (iptables/nft, `ip_forward`) |
| Tailscale SSH-сервер | **нет** (`featureknob.CanRunTailscaleSSH`) | да | да |
| Taildrive — раздавать | только если GUI поднимет файловый сервер и сообщит адрес (`drive/fileserver-address`); `driveimpl.NewFileServer` открыт | да (дочерние `serve-taildrive`) | да |
| Taildrop — приём | файлы копятся в `<statedir>/files/…`, забираются `file get`; прямой режим в папку upstream включает только macOS GUI и NAS. У нас прямой режим даёт патч 03 (`TS_TAILDROP_DIR`) | так же | так же |
| Обновление | MSI + Authenticode + Ed25519 `distsign` (`clientupdate_windows.go`) | **нет** для самосборного | apt/dnf/apk/тарболл, root |

## 8. tsnet

`tsnet.Server` — полноценный узел в процессе, без TUN, прав и сокета ОС
(`tsnet/tsnet.go`). Несколько узлов в одном процессе допустимы (свои `Dir` и
`Hostname`). Есть `Loopback()` — SOCKS5 и LocalAPI на одном локальном порту (HTTP-прокси
там TODO). Минусы: нет маршрутов и DNS ОС (MagicDNS только для `Dial` самого узла),
Taildrop/Taildrive/SSH подключать вручную, весь узел живёт в памяти процесса. Хороший
кандидат для «одновременных аккаунтов» и Tailcat-подобных вещей; не замена демону для
TUN-режима.

## 9. Feature tags

`feature/featuretags/featuretags.go` (~90 тегов, `ts_omit_<name>`, зависимости в `Deps`),
`cmd/omitsize` — замер размера. Для десктопа нельзя слепо брать Android-набор из
`appctr/build.sh`: он выключает `resolved`, `networkmanager`, `dbus`, `iptables`,
`syspolicy`, `desktop_sessions` — ровно то, что нужно с настоящим TUN. А вот
`clientupdate` нам надо выключать всегда: на Debian он ставит официальный пакет
`tailscale`, на Windows — официальный MSI (`clientupdate/clientupdate.go:206-232`).
**`unixsocketidentity` выключать нельзя**: без него любой локальный пользователь
получает полный доступ к LocalAPI. `logtail` (логи в Tailscale Inc.) — отдельное решение
автора: отключается `--no-logs-no-support`.

## 10. Где болит (и что из этого решаемо клиентом)

Ранжирование — наша оценка: реакции в issues + применимость к десктопному клиенту.

| Боль | Issue (реакции) | Решаемо клиентом? |
|---|---|---|
| Несколько tailnet одновременно | [#183](https://github.com/tailscale/tailscale/issues/183) (349) | **Да, с оговорками** — по демону на аккаунт в прокси-режиме, для приложений, понимающих прокси (маршрутизация по имени; адреса `100.64/10` у tailnet'ов пересекаются); в TUN — переключение |
| Windows без прав администратора | [#2791](https://github.com/tailscale/tailscale/issues/2791) (122) | **Да** — прокси-режим (`userspace-networking` + `--windows-mode=dev`) |
| Автоматический exit node в недоверенных Wi-Fi | [#3302](https://github.com/tailscale/tailscale/issues/3302) (128) | **Да** — правила по сети (SSID/шлюз) |
| Исключить домены из exit node | [#7766](https://github.com/tailscale/tailscale/issues/7766) (52) | Частично: в прокси-режиме — PAC/правила; в TUN — дорого |
| Control plane через прокси / DPI | [#19856](https://github.com/tailscale/tailscale/issues/19856), [#10696](https://github.com/tailscale/tailscale/issues/10696) (110) | **Control** — да (прокси, ByeDPI, порт 443 уже есть в Android). Обфускация WireGuard — нет (ядро + сервер) |
| Конфликты с другими VPN, метрики, Docker | [#1552](https://github.com/tailscale/tailscale/issues/1552) (96), [#3877](https://github.com/tailscale/tailscale/issues/3877) | Диагностика и подсказки — да |
| Linux: нет нормального GUI, DNS-fight, `--operator` | [#2334](https://github.com/tailscale/tailscale/issues/2334), [#18294](https://github.com/tailscale/tailscale/issues/18294) | **Да** — полный GUI, мастер настройки operator/polkit |
| Taildrop: нет автоприёма в Downloads на Linux, нет «в буфер» | [#2312](https://github.com/tailscale/tailscale/issues/2312), [#4896](https://github.com/tailscale/tailscale/issues/4896) | **Да** |
| Портативная версия, опциональный автозапуск (Windows) | [#4890](https://github.com/tailscale/tailscale/issues/4890) (50) | **Да** — портативный прокси-режим |
| macOS: работа без входа пользователя | [#987](https://github.com/tailscale/tailscale/issues/987) (87) | Да, если наш вариант — LaunchDaemon |
| mDNS/Bonjour через tailnet | [#1013](https://github.com/tailscale/tailscale/issues/1013) (298) | Нет (ядро), разве что ретранслятор — исследование |
| Свои записи MagicDNS, wildcard | [#1543](https://github.com/tailscale/tailscale/issues/1543) (1191) | Локально — да (свой DNS-слой моста), в tailnet — нет |
| Split tunneling по приложениям (Windows) | [#15489](https://github.com/tailscale/tailscale/issues/15489) | Через прокси-режим и правила — да; в TUN — нет на старте |

Не подтвердились как заметная боль (поиском не нашли issues с реакциями): «нет
прокси-режима», «нет Serve/Funnel в GUI», «выбор exit node по стране/задержке».
Это не значит, что функции не нужны, — просто их ценность наша гипотеза.

## 11. Лицензия и имя

- Код tailscale — BSD-3: можно использовать и менять, сохраняя уведомление об авторских
  правах; нельзя использовать имена авторов для продвижения. В About — лицензии всех
  компонентов (как в Android, `assets/licenses.json`).
- «Tailscale» — зарегистрированная торговая марка; в названии продукта её не
  использовать. «TailSocks … for Tailscale» и формулировки совместимости — вопрос автору
  (публичной brand-политики не нашли).
- Независимые клиенты против hosted control plane в ToS явно не запрещены и не
  разрешены (полностью не вычитано). Headscale поддерживает последние ~10 версий клиента.

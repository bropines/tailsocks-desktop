# Сборка, проверка и пакеты

[English version](BUILDING.md)

## Быстрая сборка

Три шага: поставить инструменты, склонировать, запустить один скрипт.

```sh
git clone https://github.com/bropines/tailsocks-desktop && cd tailsocks-desktop && scripts/build.sh
```

`scripts/build.sh` сначала проверяет инструменты. Если чего-то нет, он печатает точную команду для вашей системы и
останавливается; сам он ничего не ставит и `sudo` не запускает. Потом скачивает закреплённый Android-репозиторий (из него
берутся патчи `tailscaled`), собирает патченый `tailscaled` и наши программы на Go, само приложение и делает пакет в
`build/package`. Первая сборка занимает несколько минут и скачивает около 6 МБ исходников Tailscale и зависимости Go и Rust.

Нужны (версии — те, с которыми проект проверяется):

| Инструмент | Версия |
|---|---|
| Go | 1.21 или новее; точную версию из `go/go.mod` он скачает сам |
| Rust (`rustup`) | версия из `.github/workflows/build.yml` (`RUSTUP_TOOLCHAIN`) или новее |
| Компилятор и компоновщик C | любой `cc`, `gcc` или `clang` |
| `git`, `curl`, `tar`, `patch`, `python3` | любые |
| `objdump` (Linux) | из `binutils` |

Поставьте их одной из этих строк (скрипт печатает то же для вашей системы):

**Debian, Ubuntu, Mint**
```sh
sudo apt update && sudo apt install -y build-essential git curl patch python3 binutils
curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh   # Rust; потом откройте новую оболочку
# Go: https://go.dev/dl/ (Go из apt часто слишком старый)
```

**Fedora, RHEL**
```sh
sudo dnf install -y gcc make git curl patch python3 binutils
curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh
# Go: sudo dnf install -y golang (если 1.21 или новее) или https://go.dev/dl/
```

**Arch, Manjaro**
```sh
sudo pacman -S --needed base-devel git curl patch python binutils go rustup && rustup default stable
```

**openSUSE**
```sh
sudo zypper install -y gcc make git curl patch python3 binutils go
curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh
```

**macOS**
```sh
xcode-select --install
brew install go
curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh
```

**Windows** (всё в Git Bash)
```sh
git config --global core.autocrlf false   # ДО клонирования, иначе патчи перестанут подходить
winget install Git.Git Python.Python.3.12 GoLang.Go Rustlang.Rustup
winget install Microsoft.VisualStudio.2022.BuildTools --override "--wait --quiet --add Microsoft.VisualStudio.Workload.VCTools"
# Chocolatey: choco install git python golang rustup.install visualstudio2022buildtools visualstudio2022-workload-vctools
```

В Linux для сборки не нужны пакеты разработки графики: X11, Wayland и значок в трее открываются во время работы. Чтобы
запустить окно, нужна обычная графическая сессия (X11 или Wayland). Если окно не открывается, поставьте пакеты
`libxkbcommon`, `libwayland-client` и `libxcb` своего дистрибутива (обычно они уже есть); значку в GNOME нужно расширение
AppIndicator. Не проверено на каждом дистрибутиве.

После сборки скрипт печатает, где лежит пакет и как его запустить, например `build/package/TailSocks-<версия>-<система>/`.
Окно без аккаунта:

```sh
cargo run -p tailsocks-app -- --demo
```

Флаги `scripts/build.sh`:

| Флаг | Что делает |
|---|---|
| (нет) | быстрая сборка: без ByeDPI, hev (TUN) и виджетов macOS (`TAILSOCKS_BYEDPI=no TAILSOCKS_HEV=no TAILSOCKS_WIDGETS=no`) |
| `--full` | ещё собирает ByeDPI и hev из закреплённых исходников (скачиваются и сверяются по SHA-256) и в macOS виджеты (нужен полный Xcode) |
| `--check` | после сборки запускает `scripts/check.sh` |
| `--help` | справка |

Переменные среды: `TAILSOCKS_ANDROID=ПУТЬ` (свой клон Android-репозитория вместо скачивания закреплённого коммита),
`CARGO_BUILD_JOBS=3 GOFLAGS=-p=2` (меньше нагрузки), `RUSTC_WRAPPER=sccache` (кэш сборок Rust), `GOFLAGS=-trimpath`.
Повторный запуск безопасен: готовые шаги пропускаются.

## Что делают скрипты

То же вручную, по шагам:

```sh
scripts/fetch-android.sh     # build/android: маленький клон на закреплённом коммите (не нужен, если есть ../tailsocks и задан TAILSOCKS_ANDROID)
scripts/build-daemon.sh      # build/ts-src, tailscaled и наши программы Go в build/bin/ОС-ПРОЦЕССОР
scripts/package.sh           # пакет в build/package
```

Дальше — подробности (прежний текст).

## Подробности

Нужны Go и Rust. Для `go test -race` ещё нужен компилятор C, а для проверки Rust под другие
системы — их цели:
```bash
rustup target add x86_64-pc-windows-msvc x86_64-unknown-linux-gnu
```
Android-репозиторий `scripts/build.sh` скачивает сам (`scripts/fetch-android.sh`); можно взять свой клон рядом
(`../tailsocks`) или путь к нему в `TAILSOCKS_ANDROID`. Из него берутся патчи точного коммита из `patches/core.env`, рабочая папка не читается.
Собрать дерево Tailscale, `tailscaled` и наши программы:
```bash
scripts/build-daemon.sh
```
Скрипт скачивает официальный архив Tailscale (около 6 МБ), сверяет его SHA-256 и накладывает патчи
только при точном совпадении. Подробности в [patches/README.md](../patches/README.md). Из git
worktree его не запускать: дерево общее. Вместо него —
`scripts/setup-worktree.sh ПУТЬ_К_ОСНОВНОЙ_КОПИИ`. После правок в `go/` запустите
`scripts/build-layer.sh`.

Что изменилось в Android с нашего коммита:
```bash
scripts/android-diff.sh
```

## Проверить всё
```bash
scripts/check.sh
```
Скрипт проверяет форматирование, запускает clippy и `go vet` для трёх систем и все тесты, в том
числе с настоящим `tailscaled`. Переводы и `schema/v1.json` проверяют обычные тесты. Скрипт
останавливается на первой ошибке и ничего не пропускает. Если не хватает демона или цели Rust, он
подскажет нужную команду. Тесты идут только на текущей системе. Чтобы меньше нагружать компьютер:
```bash
CARGO_BUILD_JOBS=3 GOFLAGS=-p=2 scripts/check.sh
```
`TEST_PARALLEL` — сколько параллельных тестов одного пакета Go идёт сразу, по умолчанию 6. Они в основном ждут
`tailscaled`, поэтому на мощном компьютере можно больше, например `TEST_PARALLEL=12`. Новые тесты на утечки, порты
и время параллельными не делайте. Правила и старые исключения описаны в начале `go/internal/server/server_test.go`.

`go test` вручную запускайте с `-count=1`: кэш Go не замечает изменений в `schema/` и новый
`tailscaled`.

## Быстрая проверка
```bash
scripts/quick.sh main
```
Обычная проверка для ежедневной работы и слияния в `main`. Она проверяет форматирование, а clippy, `go vet` и
тесты запускает только для того, что изменилось после указанного коммита (и ещё не в коммите), и для всего, что от
этого зависит. Зависимости находит `scripts/affected.py`. Если он не может понять, что затронуто (например, патчи,
`schema/`, скрипты, условия сборки Go или версии зависимостей), скрипт ничего не тестирует, завершается с ошибкой и
просит запустить `check.sh`. **Это не полная проверка.** В конце он перечисляет, что пропустил. Перед слиянием
в `main` и перед выпуском нужен `scripts/check.sh`.

## Пакет
```bash
scripts/package.sh
```
В `build/package` появятся папка, архив и его SHA-256, а в самой папке — `SHA256SUMS`. Внутри
приложение, `tailsocksd`, `tailscaled`, CLI `tailscale` и `tailsocks`, `tailsocks-cat` и `ciadpi` (ByeDPI), а также
лицензии Tailscale, Go, модулей Go, Rust, крейтов, шрифтов и ByeDPI. `ciadpi` собирают до пакета, из архива исходников,
который проверяется по закреплённому списку:
```bash
scripts/build-byedpi.sh byedpi-source.tar.gz
```
Для другой цели перед командой нужны `GOOS` и `GOARCH`, для Windows — mingw-w64. Как сделать архив и что нужно на каждой
системе — в [packaging/byedpi](../packaging/byedpi/README.md). После изменения `pin.env` нужны новый архив и новый
`ciadpi`: прежние скрипты не примут. **На Linux и Windows ByeDPI ещё не собирали.** Без него пакет
собирается только с `TAILSOCKS_BYEDPI=no`. Без `ciadpi` тесты с настоящей программой пропускаются как NOT CHECKED. Другую
программу для них задаёт `TAILSOCKS_CIADPI`, но `check.sh` и `quick.sh` её не берут.

Для режима «TUN через hev» в папку `tun` пакета кладётся `hev-socks5-tunnel` (MIT) с лицензией. Его собирают из
закреплённого архива выпуска (`packaging/hev/pin.env`, версия и SHA-256):
```bash
scripts/build-hev.sh --fetch /tmp/hev && scripts/build-hev.sh /tmp/hev/hev-socks5-tunnel-2.20.0.tar.xz
```
Подробности — в [packaging/hev](../packaging/hev/README.md). Без него пакет собирается только с `TAILSOCKS_HEV=no`.
**Ещё ни на одной системе не собирали: NOT CHECKED.**

Если какой-то лицензии не хватает, скрипт останавливается. Можно указать цель:
`darwin-arm64`, `darwin-amd64`, `windows-amd64`, `linux-amd64` или `linux-arm64`. Пакет собирается на своей
системе и своём процессоре, и только Mac собирает оба пакета для macOS.

- **macOS:** `TailSocks.app` только с подписью ad hoc, без Developer ID и нотаризации. Скачанную
  копию Gatekeeper сразу не откроет. Нужна macOS 13 или новее. Пункт «Отправить через TailSocks» (Службы) описан в
  `Info.plist`, его русское имя — в `Resources/ru.lproj/ServicesMenu.strings`. macOS сама находит его в «Программах», сборка ничего
  не регистрирует. **В Finder не проверено.**
  Виджеты и действия «Команд» (F166, `packaging/macos/widgets`) собирает `scripts/build-widgets.sh` через `xcodebuild`, нужен
  полный Xcode (не только Command Line Tools). Пакет кладёт `TailSocksWidgets.appex` в `Contents/PlugIns`, `TailSocksIntents.appex`
  в `Contents/Extensions` и помощник `tailsocks-widgets` в `Contents/MacOS`, подписывает их ad hoc (расширения — с песочницей из
  `Shared/Sandbox.entitlements`). Без Xcode — `TAILSOCKS_WIDGETS=no`. Тексты меняют в `i18n/*/widget.ftl`, потом
  `scripts/widget-strings.py` (с `--check` только проверяет). macOS находит виджеты, когда приложение лежит в «Программах» и было
  открыто; сборка ничего не регистрирует. Список расширений только читает `pluginkit -m -v -p com.apple.widgetkit-extension`.
  **Без Developer ID:** App Group недоступна, поэтому общий каталог — `~/Library/Application Support/TailSocks/widget/` через
  временное исключение песочницы. Будут ли macOS показывать такие виджеты и выполнять их кнопки — **не проверено.**
- **Linux:** `4ec148c` собран в Ubuntu 26.04 и открылся в демо в Ubuntu, Fedora 45 и Arch, но ему нужна glibc 2.43. Теперь скрипт
  печатает нужную версию и останавливается, если она новее 2.35 (Ubuntu 22.04). Другой предел задаёт `TAILSOCKS_GLIBC`, только
  для пакета, который никому не передают. Нужен `objdump`. **С этой проверкой скрипт ещё не запускали.** `./menu.sh add` из папки пакета добавляет
  приложение в меню пользователя (`.desktop` и значок, без прав администратора), `./menu.sh remove` убирает. После переноса
  папки надо снова запустить `add`. Запись с теми же путями проверена только на Mac. Для каждого установленного Nautilus, Nemo,
  Caja, Dolphin и Thunar `add` добавляет ещё один файл, «Отправить через TailSocks», а `remove` убирает все такие файлы. Если файл
  с тем же именем создан не скриптом, `add` ничего не меняет и называет его, `remove` его оставляет. После установки другого
  файлового менеджера снова запустите `add`. Тест `linux_menu` запускает скрипт во временной папке, **в самих файловых менеджерах
  не проверено.**
- **Windows: скрипт не проверен.** Нужны Git Bash и Rust с MSVC. Сборка дерева там тоже не
  проверена. Можно собрать `build/ts-src` и `build/bin/windows-amd64` на другом компьютере и
  скопировать, символические ссылки в `ts-src` тоже. Подписи нет. `wintun.dll` берётся из архива hev (SHA-256 закреплён), лежит в `tun\bin` рядом с hev; hev для Windows собирается только на Windows через clang для MSVC, см. [packaging/hev](../packaging/hev/README.md#windows).
  Ни сборка, ни первый запуск не добавляют ссылки, пункт меню и ярлык «Отправить»: это делают только переключатели в настройках.
  Перед удалением папки программы их надо выключить.

**«Подключить как диск» в Windows** — отдельная программа `tailsocks-mount.exe` (`go/cmd/tailsocks-mount`, Go и
[cgofuse](https://github.com/winfsp/cgofuse) в варианте без cgo: DLL WinFsp она загружает сама). Поэтому ей не нужны ни
mingw, ни SDK WinFsp, и её можно собрать на любой системе. `package.sh` для `windows-amd64` делает это сам, вручную:
```bash
cd go && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false \
  -ldflags "-s -w -H=windowsgui" -o ../build/bin/windows-amd64/tailsocks-mount.exe ./cmd/tailsocks-mount
```
`-H=windowsgui` убирает окно консоли; пароль программа читает из стандартного ввода, а отвечает одной строкой в вывод.
WinFsp в пакет не входит: его ставит пользователь со страницы winfsp.dev (лицензия — в [RELEASE.md](RELEASE.md)).
Логика файловой системы (`go/internal/davfs`) проверяется тестами на любой системе; **с настоящим WinFsp не проверено.**

Значок пакетов лежит в `packaging/icon`, тест сверяет его с рисунком в `icon.rs`. В macOS из него делается `.icns`, а в
Windows его и имя программы добавляет `build.rs`, там это **ещё не собирали**.

Это переносимые папки в архивах, установщиков нет. Лицензия проекта лежит в пакете как `LICENSE.txt` и вместе с
другими лицензиями. Настоящих подписей нет. Как выпускать версию — в [RELEASE.md](RELEASE.md).

## Проверки и CI
Порядок работы (что и когда запускать, что пушить) описан в
[CONTRIBUTING.md](../CONTRIBUTING.md#development-pipeline) (на английском).

| Скрипт | Что делает |
|---|---|
| `scripts/pre-push.sh` | Быстрая проверка, несколько минут: `cargo fmt`, `gofmt`, clippy для трёх систем, `go vet` для трёх, `cargo test`, `go test -short`. Если нет Rust-цели, останавливается со строкой `rustup target add ...`; `--no-cross` пропускает clippy других систем и пишет `NOT CHECKED`. `--install` / `--uninstall` ставят и убирают её как git-хук pre-push. |
| `scripts/check.sh` | Полная проверка: то же без `-short` (в том числе с настоящим `tailscaled` и `-race`, кроме Windows). Работает на macOS, Linux и Windows (Git Bash). |
| `scripts/vm-check.sh` | `check.sh` на всех системах, до которых дотягивается этот компьютер (здесь и в VM tart `lin`; настройки в заголовке), и точные шаги для остальных. `--host`, `--lin`, `--steps`, `--pre-push`, `--lin-go-only` (в VM с малым диском только `go vet` и `go test -short`, остальное отмечается как NOT CHECKED). В VM заходит через `tart exec`, кэш `build/` и `target/` хранится там, а проверка диска останавливает прогон до сборки. Запускайте перед тегом. |
| `scripts/smoke.sh [DIR]` | «Запускается ли»: запускает каждую программу собранного пакета с безобидной командой (версия или справка) во временном домашнем каталоге, за секунды, без сети, аккаунтов и дисплея. Часть, которую пакет может не содержать, выводится как «not in this package», а нужной программы нет в пакете — ошибка. GitHub запускает его после `package.sh`. |

Новые тесты: тест, которому нужен настоящий демон, сеть, много портов или долгое время, вызывает `integ.Need(t)`
(`go/internal/integ`). Под `-short` он пропускается, в `check.sh` идёт.

**Почему Go-тест может упасть в другой системе.** Обычные причины: путь с `/` там, где Windows даёт `\`; программа не
находится, потому что в имени нет `.exe`; ошибка запуска, которая в одной системе `ErrNotFound`, а в другой
`ErrNotExist`; открытый файл, который Windows не даёт удалить или переименовать; errno вроде `EADDRINUSE`, который в
Windows `WSAEADDRINUSE`; время на loopback, которое различается между системами и нагруженными раннерами. Поэтому
тесты собирают пути через `filepath` и `t.TempDir()`, проверяют результат способом, не зависящим от системы, а код
под конкретную систему держат за build-тегами. Тест, которому нужен демон, сеть или время, вызывает `integ.Need(t)`.

На GitHub (он только собирает; всё тестирование идёт на наших компьютерах):
- **`.github/workflows/build.yml`** запускается по тегам `v*`, для pull request (в том числе из форков) и вручную. На пяти
  системах (macOS arm64 и Intel, Windows, Linux x64 и arm64) собирает закреплённого демона и пакет, затем запускает
  `scripts/smoke.sh` на пакете и проверяет, что каждая программа стартует. По тегу `v*` ещё делает черновик
  пред-выпуска. Тестов в нём нет ([RELEASE.md](RELEASE.md)). На пуш в ветку он не запускается.
- **`.github/workflows/deep.yml`** запускает полные наборы тестов (`scripts/check.sh`) на Linux, macOS и Windows, только
  вручную (Actions, «deep») или по тегу `deep-*`. Раннеры GitHub медленные, часть тестов там может быть нестабильной;
  настоящие ворота — наши компьютеры.

## Проверки на Windows-ПК
В Git Bash; установлены Git for Windows, Go, Rust (MSVC) и Visual Studio Build Tools. Один раз:
```sh
git -c core.autocrlf=false clone https://github.com/bropines/tailsocks-desktop.git && cd tailsocks-desktop
rustup target add aarch64-apple-darwin x86_64-unknown-linux-gnu
scripts/fetch-android.sh
export TAILSOCKS_ANDROID="$PWD/build/android"
scripts/build-daemon.sh
```
Перед пушем, затрагивающим Windows: `scripts/pre-push.sh`. Полный `scripts/check.sh` и тесты утечек и TUN нужны, когда
изменение может на них повлиять (патчи ядра, слой, прокси, TUN, защита).
Перед тегом, на коммите выпуска:
```sh
export TAILSOCKS_ANDROID="$PWD/build/android"   # если изменился patches/core.env, заново fetch-android.sh и build-daemon.sh
scripts/check.sh
scripts/package.sh windows-amd64
```
и то же в VM с Ubuntu (один раз `rustup target add aarch64-apple-darwin x86_64-pc-windows-msvc`), с
`scripts/package.sh linux-amd64`. `scripts/vm-check.sh --steps` печатает эти строки для текущего коммита.
Тесты одного пакета: `cd go && go test -count=1 ./internal/<пакет>/...`.

## Тесты Go на Windows
```bash
scripts/windows-kit.sh
```
Скрипт собирает `build/windows-kit` для Windows amd64: тесты Go, `tailscaled.exe`,
`tailsocksd.exe` и `run.cmd`. Набор только для одноразовой VM: без файла-метки `run.cmd` не
запустит тесты. Подробности — в его `README.txt`.

## Клиент на Rust под Linux
`tests/real.rs` прошёл в Debian 13 (arm64) три раза подряд, под обычным пользователем. Тесту можно указать папку с `tailsocksd` и `tailscaled`
через `TAILSOCKS_BIN`, поэтому репозиторий на той машине не нужен. Для arm64 тест собирается на Mac
статически, без компилятора C. Нужна цель Rust `aarch64-unknown-linux-musl` (31 МБ с
static.rust-lang.org):
```bash
rustup target add aarch64-unknown-linux-musl
```
```bash
CARGO_TARGET_AARCH64_UNKNOWN_LINUX_MUSL_LINKER=rust-lld cargo test --no-run -p tailsocks-backend --test real --target aarch64-unknown-linux-musl
```
```bash
GOOS=linux GOARCH=arm64 scripts/build-layer.sh
```
Скопируйте на Linux-машину тест, `tailsocksd` и `tailscaled`. Нужна и команда `pkill` (пакет
`procps`). Запуск из папки с этими файлами:
```bash
TAILSOCKS_BIN="$PWD" ./real-ХЕШ
```

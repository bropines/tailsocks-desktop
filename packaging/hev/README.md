# hev-socks5-tunnel в сборке

Для режима «TUN через hev» ([docs/TUN.md](../../docs/TUN.md#tun-через-hev)). `scripts/package.sh` кладёт
`hev-socks5-tunnel` (в Windows `hev-socks5-tunnel.exe`) в папку `tun` пакета, рядом с `tailscaled` службы: служба TUN
ищет его только там и запускает от root или LocalSystem, поэтому файл и папки над ним должны меняться только
администратором (служба это проверяет перед каждым запуском).

## Исходники
- Проект: https://github.com/heiher/hev-socks5-tunnel, лицензия MIT, выпуск `2.20.0` (13.11.2026), коммит
  `75dbc1e9ace6c70d3d1b94df7c283efe1de7effc` (`pin.env`).
- Архив — `hev-socks5-tunnel-2.20.0.tar.xz` из выпуска, а не архив GitHub «Source code»: только в нём есть подмодули
  (`third-part/lwip`, `hev-task-system`, `yaml`). SHA-256 взят из списка файлов выпуска (поле `digest` API GitHub),
  при первой сборке (02.12) скачанный архив ему соответствовал.
- Готовые программы выпуска не используются: собираем сами из проверенного архива.

## Сборка
```sh
scripts/build-hev.sh --fetch DIR          # скачать закреплённый архив в DIR и проверить SHA-256
GOOS=darwin GOARCH=arm64 scripts/build-hev.sh DIR/hev-socks5-tunnel-2.20.0.tar.xz
```
Результат: `build/bin/GOOS-GOARCH/hev-socks5-tunnel`, `hev-socks5-tunnel.LICENSE` и `hev-socks5-tunnel.build` (версия,
SHA-256 архива и программы; для Windows ещё `wintun.dll`, `wintun.LICENSE` и строка `wintun` с SHA-256). `package.sh` сверяет запись с `pin.env` и с программой.

| Система | Что нужно | Проверено |
|---|---|---|
| macOS arm64/amd64 | Xcode Command Line Tools, `make` | arm64 — да (02.12, 316 128 байт, работает в ВМ `mac-tun`); amd64 — НЕ ПРОВЕРЕНО |
| Linux amd64/arm64 | `gcc`, `make`; для другого процессора — `CC` | НЕ ПРОВЕРЕНО |
| Windows amd64 | на самом Windows: Git Bash из x64 Native Tools Command Prompt Visual Studio, GNU make и clang (LLVM) в `PATH`, `llvm-ar` | НЕ ПРОВЕРЕНО |

`TAILSOCKS_HEV=no scripts/package.sh` делает пакет без hev; тогда «TUN через hev» не включится и скажет, что программы нет.

## Windows
Как собирает сам upstream (`.github/workflows/ci.yml`, задача `windows-msvc-x64`): его `Makefile` при `OS=Windows_NT` берёт
`clang --target=x86_64-pc-windows-msvc`, `llvm-ar` и слинкованные `kernel32 ws2_32 iphlpapi advapi32`, а wintun берёт из
`third-part/wintun`. Мы делаем то же, архив не меняем и патчей нет (`scripts/build-hev.sh` для `windows-amd64`). Нужно:
1. Visual Studio (Build Tools) с компонентом «Clang» или LLVM, `make` (например `choco install make` или
   `winget install ezwinports.make`; Git for Windows его не содержит) и Git for Windows (`sh`, `tar` с xz, `install`).
2. Открыть «x64 Native Tools Command Prompt for VS» и запустить в нём `bash.exe` из Git for Windows **без** `-l`/`--login`:
   login-оболочка пересобирает `PATH` и может потерять `INCLUDE` и `LIB`. Скрипт сам проверяет `OS`, `VSCMD_ARG_TGT_ARCH=x64`,
   `INCLUDE`, `make`, `clang`, `llvm-ar` и останавливается с причиной.
3. `GOOS=windows GOARCH=amd64 scripts/build-hev.sh --fetch DIR`, затем `GOOS=windows GOARCH=amd64 scripts/build-hev.sh DIR/hev-socks5-tunnel-2.20.0.tar.xz`.
   (Если Go в этой оболочке нет, задайте `GOOS` и `GOARCH` вручную, как выше: скрипту нужны только они.)
4. Проверить: запустить `build/bin/windows-amd64/hev-socks5-tunnel.exe` без аргументов (должна быть справка), затем
   `scripts/package.sh windows-amd64` (проверит запись `.build` и `wintun.dll`).

**wintun.dll.** hev грузит его сам, `LoadLibraryExW(L"wintun.dll", LOAD_LIBRARY_SEARCH_APPLICATION_DIR | LOAD_LIBRARY_SEARCH_SYSTEM32)`,
то есть только из папки своей программы. Поэтому `package.sh` кладёт `wintun.dll` в `tun\bin` рядом с `hev-socks5-tunnel.exe` и
`tailscaled.exe` (им это тоже нужно), а лицензию в `licenses/wintun/`. DLL берётся из того же закреплённого архива
(`third-part/wintun/bin/amd64`), её SHA-256 закреплён отдельно (`WINTUN_SHA256` в `pin.env`), и она не меняется: лицензия
Wintun запрещает изменять DLL и требует оставлять подпись WireGuard.

**Почему не MinGW.** Проверено на этом Mac с mingw-w64 (GCC 16) на архиве 2.20.0: сборка падает не только на
`typedef unsigned int mode_t` (`hev-sys-windows.h:30`, конфликт с `sys/types.h`), а дальше ещё на `MSG_TRUNC`
(`hev-socks5-udp.c:396`), `usleep` как макросе (`hev-compat.h`), `#pragma warning` под `-Werror` (`wintun.h`) и `_setjmp` с одним
аргументом (в MinGW у него два). Это пять правок в чужом коде, а переключение задач (`hev-task-longjmp` разбирает `jmp_buf`
в формате MSVC) на MinGW никто не проверял, поэтому такая сборка была бы нечестной. Если всё же понадобится: правки
должны лежать как патч в `packaging/hev/patches/`, применяться после проверки SHA-256, попадать в `.build`, а программа должна
пройти реальный TUN-тест на Windows.

## Память
Конфигурацию пишет служба (`go/internal/hev/config.go`): стек задачи 24 КиБ, буфер TCP 16 КиБ, MTU 1500. Это меньше
значений по умолчанию (86 КиБ, 64 КиБ, 8500): расход памяти растёт с числом соединений.

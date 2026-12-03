# Тесты прослойки и TUN

Подробности к [TEST-PHASE_RU.md](TEST-PHASE_RU.md). **Ни тесты, ни намеренные поломки не запускались.** Поломки выполняют только при общей проверке. В шаге 2 схема может содержать дополнительные поля других изменений. Предложение шага 6 рассчитано на Android `1539d734`; сначала проверьте его применимость к `3a0f3c52`.

Команды выполняйте из корня репозитория, по одной тяжёлой задаче. Каждую поломку выполняйте отдельно и отменяйте.

1. Сборка и vet:
   - `TAILSOCKS_ANDROID=/path/to/tailsocks GOFLAGS=-p=2 nice -n 10 scripts/build-daemon.sh`
   - `(cd go && for os in darwin linux windows; do GOOS=$os GOFLAGS=-p=2 nice -n 10 go vet ./... || exit 1; done)`
2. Схема: после первой команды убедитесь, что разница только добавляет поля и запрос 57, затем выполните остальные:
   - `(cd go && GOFLAGS=-p=2 nice -n 10 go test -count=1 ./internal/protocol -update)`
   - `(cd go && GOFLAGS=-p=2 nice -n 10 go test -count=1 ./internal/protocol)`
   - `nice -n 10 cargo test -j 2 -p tailsocks-backend same_as_go`
3. TUN: `(cd go && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./internal/tunservice ./internal/tunmac ./internal/tunwin ./internal/wfpblock ./internal/vmonly)`. Затем поломки из [TUN-TESTS_RU.md](TUN-TESTS_RU.md).
4. Прослойка:
   - `(cd go && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./internal/account ./internal/supervisor)`
   - `(cd go && GOFLAGS=-p=2 nice -n 10 go test -count=1 -run 'RemovedPorts|Reach|Closing|FlowsOfAnother|LiveSettings|StopIsFinished|ProblemsAreVisible' ./internal/server)`

   | Поломка | Должен упасть |
   |---|---|
   | Не задавать начальный `reachChanged` | `TestUpdateReach` |
   | Писать `close` только в режиме по умолчанию, затем также для собственных открытых прокси аккаунта | `TestReachPolicy` в обоих случаях |
   | Не сохранять удалённые порты в `save` | `TestClosedPorts`, `TestRemovedPortsStayClosed` |
   | Исключить `closed` из политики | `TestUpdateReach` |
   | Возвращать nil из `unrecorded` | `TestDaemonWithoutARecord` |
   | Освобождать порты после одной проверки | `TestClosedLooks` |
   | Пропустить `finishRemovals` | `TestRemovedPortsStayClosed` |
   | Считать `all_closed` опасным, затем игнорировать 60 с | `TestOpenTooLong` в обоих случаях |
   | Пропустить последнюю попытку, проверку настройки, затем `left` | `TestStopIfStillOpen` каждый раз |
   | Не сохранять `NotSaved` | `TestKeepReachStop` |
   | Не сбрасывать `ReachStopped` при запуске | `TestStopForReach` |

   **Теста пока нет:** удаление сброса в `Instance.Start` не обнаруживается, поскольку `TestKeepReachStop` очищает поле вручную.
5. Приложение: `nice -n 10 cargo test -j 2 -p tailsocks-app`. Поломки: убрать `stop_if_open` из `settings_call` (падает `sends_only_what_changed`) и не показывать `not_saved` (падает `says_why_the_layer_has_stopped_the_account`). Затем сделать скриншот 560×420 каждого языка.
6. Предложение проверять только в отдельном одноразовом дереве ядра из папки `ts-src`; `PATCH` — полный путь к предложению.
   - Применить: `patch -p1 -F0 -i "$PATCH"`.
   - Проверить: `GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./net/tsdial ./net/dns/resolver`; должно пройти.
   - Отменить только часть `tsdial.go`. Четыре случая отказа `TestExitGuardBeforeTheSystemsRoutes` должны упасть, контроли пройти. Затем выполнить тесты утечек.
7. Полная проверка: координатор один раз запускает `CARGO_BUILD_JOBS=2 GOFLAGS=-p=2 nice -n 10 scripts/check.sh` на объединённом дереве.
8. Только одноразовые ВМ:
   - **Linux:** шаги TUN, DNS с доступом к LAN и контроль.
   - **Windows:** шаги README 1–2, новый случай DNS, pipe `admin`, отсутствие ложного предупреждения при exit node.
   - **macOS:** сначала проверьте список anchor и правила интерфейса; **при ошибке остановиться**. Затем проверьте права, DNS, патч 88 с контролем утечки и чужие правила.
   - DNS без контроля, показавшего утечку, — NOT CHECKED.

## Смена портов прокси

Команды Go запускаются из `go/`. **Ничего не запускали.**

1. `go test -count=1 ./internal/protocol -update`. **`schema/v1.json` нужно пересоздать**; новые запросы 58–59 могут конфликтовать с другими изменениями.
2. `go vet ./...`, затем `go test -count=1 ./internal/account ./internal/doctor`.
3. `go test -race -count=1 ./internal/supervisor`.
4. `go test -count=1 ./internal/server -run 'AccountPorts|PortsAfterACrash|RemovedPorts|ProblemsAreVisible|OwnProxy|OtherCore|Reach'`.
5. `go test -count=1 ./cmd/tailsocks -run 'WantedPort|TestPorts|Usage|Off'`.
6. Из корня: `cargo test -j 2 -p tailsocks-backend -p tailsocks-app`, скриншот настроек каждого языка, затем `check.sh` координатора.

| Поломка (возвращать после каждой) | Должен упасть |
|---|---|
| Убрать проверку другого аккаунта или `closed` в `checkPorts` | `TestCheckPorts` |
| Не добавлять старые порты в `closed` при `save` | `TestSetPorts`, `TestPortsAfterACrash` |
| Убрать проверку `otherPorts` в `updateReach` | `TestSetPortsOrder`, `TestOtherPortsOfTheNextLayer` |
| Убрать `notePorts()` из `New` | `TestOtherPortsOfTheNextLayer` |
| Убрать паузу в `closeAndWait` | `TestSetPortsOrder`, `TestUpdateReach` |
| Пропустить `find()` в `SetPorts` | `TestSetPortsWithoutARecord` |
| Заменить `giveUpLocked` на `startLocked` | `TestSetPortsDoesNotStart` |
| Вызвать `startLocked` дважды с `stopLocked` между ними, ожидая первый демон | `TestAccountPorts` (число запусков) |
| Убрать `p.Reach != i.reach()` из `run` | `TestPortsAfterACrash` |
| Проверять только текущие порты в `cleanRelays` | `TestRelaysWithOldPorts` |
| Убрать `c.moved` из условия цикла | `TestOldPortsInTheEnvironment` |
| Вернуть `None` из `moved()` в `apps.rs` | `warns_while_the_system_uses_an_old_port` |
| Отправлять без вопроса в `ports.rs` | `changes_only_after_the_question` |
| Убрать `Call::Ports` из `notify.rs` | `a_proxy_for_the_control_server_is_the_users_change` |

## TUN в прослойке, CLI и приложении

После объединения запросы TUN имеют номера 60–64. **Ничего не запускали.**

Используйте `nice -n 10`, `GOFLAGS=-p=2` и `cargo -j 2`. Команды Go — из `go/`.

1. `go vet ./internal/protocol ./internal/client ./internal/server ./cmd/tailsocks` с `GOOS=darwin`, затем `linux`, затем `windows`.
2. `go test -count=1 ./internal/protocol -update`, затем проверить разницу схемы.
3. `go test -race -count=1 -run TUN ./internal/server ./cmd/tailsocks`. `TestTUNCommandsWindows` выполнить в Windows.
4. `cargo test -j 2 --locked -p tailsocks-backend same_as_go`, затем `cargo test -j 2 --locked -p tailsocks-app` с фильтрами по одному: `tun`, `languages_have`, `general::notify`.
5. Из корня: `TAILSOCKS_TUN_PREVIEW=1 TAILSOCKS_TUN_DEMO=STATE cargo run -j 2 -p tailsocks-app -- --demo --page tun --lang ru --screenshot /abs/x.png`. `STATE`: `absent`, `unknown`, `other`, `none`, `off`, `on` или `unsure`; для блокировки оставить пустым.
6. Координатор: `check.sh`, затем ВМ.

Ломайте по одному, проверяйте падение теста и восстанавливайте:

| Поломка | Должен упасть |
|---|---|
| `newTUN` игнорирует ограничитель или принимает любое непустое значение | `TestTUNGate` |
| Любая ошибка соединения становится `absent` или убрана проверка пустого состояния | `TestTUNProblems` |
| Общий замок вокруг `change` | `TestTUNOff` |
| CLI off читает статус до `--yes`, или прямой доступ пропускает `--yes` | `TestTUN` |
| Убрать одно описание ограничения: CLI / приложение | `TestTUNTexts` / `every_state_limit…` |
| `Noted` не передаёт `can` | тест `noted.can` в `notify.rs` |
| Неизвестная блокировка становится «off» | `unknown_is_never_off` |
| Ошибка опроса сохраняет старый `tun` | `asks_every_few_seconds…` |
| `renew` сохраняет `asked` | `old_answers_do_not_count` |
| Off также требует `change.is_none()` или `may_change` | `off_is_always_possible` |
| Выбор прямого доступа отправляется сразу | `direct_access_needs_a_yes` |
| «kill switch» в подписи macOS | `promises_no_kill_switch` |

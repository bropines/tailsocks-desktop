# Messages start with "diag-".
diag-title = 진단
diag-tab-state = 상태
diag-tab-logs = 로그
diag-tab-report = 보고서
diag-close = 닫기
diag-no-service = 백그라운드 프로그램에 연결되어 있지 않습니다
diag-needs-service = 이 기능에는 TailSocks 백그라운드 프로그램이 필요하지만 연결되어 있지 않습니다.
diag-old-service = 실행 중인 TailSocks 백그라운드 프로그램이 이 창보다 오래되어 아직 이 기능을 모를 수 있습니다. 그러면 교체하세요. 버튼은 이 창 상단이나 설정의 “TailSocks 정보”에 있습니다.

diag-warnings = 경고
diag-warnings-none = Tailscale이 보고한 문제가 없습니다
diag-warnings-unknown = 실행 중인 계정이 없습니다
diag-health-last-known = 마지막으로 알려진 경고
diag-since-now = 1분 미만
diag-since-minutes = { $count ->
        [one] { $count }분 동안
       *[other] { $count }분 동안
    }
diag-since-hours = { $count ->
        [one] { $count }시간 동안
       *[other] { $count }시간 동안
    }
diag-since-days = { $count ->
        [one] { $count }일 동안
       *[other] { $count }일 동안
    }

diag-checks = 설정 점검
diag-checks-hint = 점검은 살펴보기만 합니다. 아무것도 변경하거나 전송하지 않습니다.
diag-checks-again = 다시 점검
diag-checks-fine = 문제 없음
diag-checks-fine-count = 정상: { $count }
diag-checks-problems = 문제: { $count }
diag-checks-unknown = 알 수 없음: { $count }

diag-report = 보고서
diag-report-line = 복사하기 전에 내용을 볼 수 있습니다
diag-report-hint = 버전, 상태, 설정(예, 아니요, 개수만), 점검 결과, 개인 정보를 제외한 로그의 마지막 줄이 들어 있습니다. 복사하기 전에 모든 내용을 볼 수 있습니다. TailSocks는 이를 어디에도 전송하지 않습니다.
diag-report-make = 보고서 만들기
diag-report-read = TailSocks는 모든 개인 정보를 알아볼 수 없습니다. 공유하기 전에 보고서를 읽어 보세요.
diag-report-copy = 복사

diag-log-service = 백그라운드 프로그램
diag-log-search = 검색
diag-log-pause = 일시 중지
diag-log-continue = 계속
diag-log-about = 복사 및 저장
diag-log-hide = 개인 정보 숨기기
diag-log-hide-hint = 개인 정보는 여기, 검색, 복사하거나 저장하는 내용에서 숨겨집니다. 노드 키, 로그인 링크, 이메일 주소, tailnet 이름, 이 컴퓨터와 사용자 이름, 공개 IP 주소를 숨깁니다. 100.64.0.0/10 같은 로컬 주소는 그대로 둡니다. 다른 개인 정보는 남을 수 있습니다. 로그인 키와 비밀번호는 항상 숨겨집니다.
diag-log-not-hidden = 개인 정보가 여기에 표시되며, 복사본과 파일에도 포함됩니다.
diag-log-copy = 선택 항목 복사
diag-log-copy-all = 표시된 항목 복사
diag-log-copy-hint = 줄을 클릭하면 선택됩니다. Shift를 누르고 클릭하면 그 줄까지 표시된 모든 줄이 선택됩니다. 선택하지 않으면 표시된 모든 줄이 복사됩니다. 저장하면 로그 전체를 가져옵니다.
diag-log-save = 저장…
diag-log-older = 이전 줄 불러오기
diag-log-many = 줄이 매우 많으면 이 페이지에는 최신 줄만 남습니다. 파일에는 모두 남아 있습니다.
diag-log-gap = 일부 줄이 없습니다. 읽기 전에 삭제되었습니다.
diag-log-old = 더 새로운 줄이 있을 수 있습니다. 백그라운드 프로그램에 연결되어 있지 않습니다.
diag-log-loading = 로그를 불러오는 중…
diag-log-no-layer = 백그라운드 프로그램에 연결되어 있지 않습니다
diag-log-no-layer-line = 로그는 백그라운드 프로그램이 읽습니다. 응답하면 줄이 표시됩니다.
diag-log-failed = 로그를 읽을 수 없습니다
diag-log-again = TailSocks가 몇 초마다 다시 시도합니다.
diag-log-empty = 이 로그는 비어 있습니다
diag-log-empty-line = 새 줄이 여기에 자동으로 나타납니다.
diag-log-filtered = 필터가 모든 줄을 숨기고 있습니다
diag-log-loaded = 불러온 줄: { $count }
diag-log-reset = 초기화
diag-level-all = 모든 줄
diag-level-warnings = 경고 및 오류
diag-level-errors = 오류
diag-level-hint = 수준은 단어를 보고 추측한 것입니다. 수준을 알 수 없는 줄은 항상 표시됩니다.
diag-save-path = 로그 전체를 이 파일에 저장합니다(전체 경로):
diag-save-replace = 이미 있는 파일을 덮어쓰기
diag-save = 저장
diag-saved = 저장됨: { $path }

# The warnings of tailscaled, as on Android.
diag-health-no-derp-connection = 릴레이에 연결되어 있지 않습니다
diag-health-no-derp-home = 릴레이에 연결되어 있지 않습니다
diag-health-derp-timed-out = 릴레이가 응답하지 않습니다
diag-health-derp-region-error = 릴레이 지역을 사용할 수 없습니다
diag-health-not-in-map-poll = 조정 서버에 연결할 수 없습니다
diag-health-mapresponse-timeout = 조정 서버가 응답하지 않습니다
diag-health-tls-connection-failed = 보안 연결 실패
diag-health-network-status = 네트워크 없음
diag-health-no-udp4-bind = UDP를 사용할 수 없습니다
diag-health-magicsock-receive-func-error = 네트워크 오류
diag-health-login-state = 로그인 필요
diag-health-tailsocks-login-unconfirmed = 로그인 서버가 로그인을 확인하지 않았습니다
diag-health-dns-forward-failing = Tailscale DNS가 응답하지 않습니다
diag-health-local-log-config-error = 네트워크에서 로그를 요구합니다
diag-health-local-log-config-error-text = 이 네트워크는 기기가 로그를 업로드하도록 요구합니다. TailSocks는 절대 업로드하지 않으므로 tailscaled의 연결이 끊어집니다. 네트워크 관리자가 네트워크 흐름 로그를 끌 수 있습니다.
diag-health-tailsocks-exit-guard = 킬 스위치가 트래픽을 차단하고 있습니다
diag-health-tailsocks-exit-guard-text = 선택한 출구 노드를 통하는 경로가 없어서 TailSocks가 우회하게 될 트래픽을 차단하고 있습니다. 연결 중에 이 메시지가 보이면 잠시 기다리세요. 계속되면 다른 출구 노드를 선택하거나 끄세요. 출구 노드가 없으면 웹사이트에 이 기기의 주소가 보입니다.
diag-health-tailsocks-exit-guard-dns = DNS 요청이 직접 나가고 있습니다
diag-health-tailsocks-exit-guard-dns-text = DNS가 출구 노드를 통해 작동하지 않아서 허용하신 대로 TailSocks가 이 기기에서 요청했습니다. DNS 서버는 사이트 이름과 이 기기의 주소를 볼 수 있습니다. 사이트 연결은 여전히 출구 노드를 우회하지 않습니다.

# The checks. A Go test compares these with go/internal/doctor/findings.go.
diag-check-check-not-finished = 이 점검이 제시간에 끝나지 않았습니다.
diag-check-check-not-finished-advice = 다시 시도하세요. 디스크나 네트워크 폴더가 응답하지 않을 수 있습니다.
diag-check-check-failed = 이 점검이 실패했습니다: { $reason }
diag-check-layer-ok = TailSocks 백그라운드 프로그램의 버전 번호가 이 프로그램과 같습니다({ $version }).
diag-check-layer-old = 실행 중인 TailSocks 백그라운드 프로그램({ $version })이 이 프로그램({ $client })보다 오래되었습니다.
diag-check-layer-old-advice = TailSocks 창 상단의 “교체”를 클릭하세요. tailscaled나 시작 설정이 바뀐 경우 실행 중인 계정이 한 번 다시 시작되며 연결이 잠시 끊어집니다.
diag-check-layer-new = 이 프로그램({ $client })이 실행 중인 TailSocks 백그라운드 프로그램({ $version })보다 오래되었습니다.
diag-check-layer-new-advice = 이 프로그램의 새 버전을 시작하세요.
diag-check-layer-unknown = 버전을 비교할 수 없습니다. 백그라운드 프로그램: { $version }, 이 프로그램: { $client }
diag-check-tailscaled-ok = TailSocks의 tailscaled가 있습니다({ $version }).
diag-check-tailscaled-missing = tailscaled가 없습니다: { $path }
diag-check-tailscaled-missing-advice = TailSocks를 다시 설치하세요.
diag-check-tailscaled-other = TailSocks 옆에 있는 tailscaled는 TailSocks용으로 만들어진 것이 아닙니다({ $version }). 킬 스위치를 모릅니다.
diag-check-tailscaled-other-advice = TailSocks를 다시 설치하세요.
diag-check-tailscaled-version = tailscaled의 버전은 { $version }이지만 TailSocks에는 { $wanted }이(가) 필요합니다.
diag-check-tailscaled-version-advice = TailSocks를 다시 설치하세요.
diag-check-tailscaled-unknown = tailscaled의 버전을 알 수 없습니다: { $reason }
diag-check-daemon-ok = 실행 중인 tailscaled의 버전이 올바릅니다({ $version }).
diag-check-daemon-other = 실행 중인 tailscaled는 TailSocks용으로 만들어진 것이 아닙니다({ $version }). 킬 스위치를 모릅니다.
diag-check-daemon-other-advice = 이 계정을 중지한 뒤 다시 시작하세요. 프록시를 통한 연결이 끊어집니다.
diag-check-daemon-version = 실행 중인 tailscaled의 버전이 아직 { $version }이며 { $wanted }이(가) 아닙니다.
diag-check-daemon-version-advice = 이 계정을 중지한 뒤 다시 시작하세요. 프록시를 통한 연결이 끊어집니다.
diag-check-daemon-unknown = 실행 중인 tailscaled의 버전을 알 수 없습니다: { $reason }
diag-check-rights-ok = 데이터 폴더는 본인만 열 수 있습니다.
diag-check-rights-open = 본인 외에도 다음에 대한 권한이 있습니다: { $path }. 이 컴퓨터의 다른 사용자가 그곳의 내용을 보거나 변경할 수 있습니다.
diag-check-rights-open-advice = 데이터 폴더를 본인만 열 수 있도록 설정하세요.
diag-check-rights-owner = 다른 사용자의 소유입니다: { $path }
diag-check-rights-owner-advice = 본인을 소유자로 설정하세요. 관리자 권한으로 시작한 뒤 이런 일이 생깁니다.
diag-check-rights-unknown = 누가 데이터 폴더를 열 수 있는지 알 수 없습니다: { $reason }
diag-check-write-ok = 데이터 폴더의 권한이 쓰기를 허용합니다.
diag-check-write-no = TailSocks가 { $path }에 쓰지 못할 수 있습니다
diag-check-write-no-advice = 본인에게 쓰기 권한을 주고 디스크가 읽기 전용이 아닌지 확인하세요.
diag-check-write-unknown = TailSocks가 데이터 폴더에 쓸 수 있는지 알 수 없습니다: { $reason }
diag-check-space-ok = 데이터 폴더의 여유 공간은 { $free } MB입니다.
diag-check-space-low = 데이터 폴더의 여유 공간이 { $free } MB뿐입니다. 공간이 없으면 설정과 키를 저장할 수 없습니다.
diag-check-space-low-advice = 공간을 확보하세요.
diag-check-space-unknown = 여유 공간을 알 수 없습니다: { $reason }
diag-check-place-ok = 데이터 폴더는 로컬 디스크에 있으며 알려진 OneDrive나 iCloud Drive 폴더에 있지 않습니다.
diag-check-place-network = 데이터 폴더가 네트워크 폴더({ $name })에 있습니다. 그곳에서는 설정과 키가 손실될 수 있습니다.
diag-check-place-network-advice = TailSocks가 실행되는 동안에는 아무것도 옮기지 마세요. 먼저 계정과 함께 TailSocks를 끄세요.
diag-check-place-cloud = 데이터 폴더가 { $name }에 있습니다. 키가 복사되며, 두 컴퓨터가 같은 키를 사용해서는 안 됩니다.
diag-check-place-cloud-advice = TailSocks가 실행되는 동안에는 아무것도 옮기지 마세요. 먼저 계정과 함께 TailSocks를 끄세요.
diag-check-place-unknown = 데이터 폴더가 로컬 디스크에 있는지 알 수 없습니다: { $reason }
diag-check-ports-unknown = 사용 중인 포트를 알 수 없습니다: { $reason }
diag-check-port-ours = 계정의 tailscaled가 포트 { $port }을(를) 사용합니다.
diag-check-port-free = 포트 { $port }은(는) 비어 있습니다.
diag-check-port-others-unknown = 본인의 프로그램 중 포트 { $port }을(를) 쓰는 것은 없습니다. 다른 사용자의 프로그램이 쓰는지는 시스템이 알려 주지 않습니다.
diag-check-port-others-unknown-advice = 쓰는 프로그램이 있다면 계정이 시작될 때 알려 줍니다.
diag-check-port-missing = tailscaled는 실행 중이지만 포트 { $port }에서 수신하는 것이 없습니다.
diag-check-port-missing-advice = 방금 시작한 것이 아니라면 로그를 확인하세요.
diag-check-port-busy = 다른 프로그램이 포트 { $port }을(를) 사용합니다: { $process }
diag-check-port-busy-advice = 그 프로그램을 종료하세요. 그 전까지 이 계정이 시작되지 않을 수 있습니다.
diag-check-port-busy-unknown = 다른 프로그램이 포트 { $port }을(를) 사용합니다. 이름은 알 수 없습니다.
diag-check-port-busy-unknown-advice = 다른 사용자의 프로그램일 수 있습니다. 종료될 때까지 이 계정이 시작되지 않을 수 있습니다.
diag-check-port-user-unknown = 포트 { $port }이(가) 사용 중입니다. 이 계정의 tailscaled가 쓰는지는 알 수 없습니다.
diag-check-port-account-unknown = 계정의 tailscaled를 알 수 없어서 누가 포트 { $port }을(를) 써야 하는지 알 수 없습니다: { $reason }
diag-check-tailscale-none = 다른 Tailscale 클라이언트의 흔적이 없습니다.
diag-check-tailscale-installed = 다른 Tailscale 클라이언트가 설치되어 있지만 실행 중이 아닙니다: { $what }
diag-check-tailscale-running = 다른 Tailscale 클라이언트가 실행 중입니다: { $what }. 둘을 동시에 사용할 수 있습니다.
diag-check-tailscale-running-advice = 이 컴퓨터가 비슷한 이름으로 한 네트워크에 두 번 나타날 수 있습니다. 다른 클라이언트가 출구 노드나 다른 네트워크로의 경로를 사용하면 TailSocks의 연결도 그곳을 거칩니다.
diag-check-tailscale-unclear = 이 tailscaled가 TailSocks의 것인지 알 수 없습니다: { $what }. { $reason }
diag-check-tailscale-unknown = 다른 Tailscale 클라이언트가 실행 중인지 알 수 없습니다: { $reason }
diag-check-netbird-running = NetBird가 실행 중입니다: { $what }. TailSocks는 함께 작동합니다.
diag-check-netbird-running-advice = 둘 다 100.64.0.0/10의 주소를 사용할 수 있습니다. 킬 스위치가 켜져 있으면 설정의 킬 스위치에서 NetBird 네트워크를 허용하지 않는 한 TailSocks는 NetBird의 주소를 거부합니다.
diag-check-clock-maybe-wrong = tailscaled가 서버의 인증서가 현재 시각에 유효하지 않다고 알립니다. 이 컴퓨터의 시계가 잘못되었을 수 있습니다.
diag-check-clock-maybe-wrong-advice = 날짜, 시간, 시간대를 확인하세요.
diag-check-byedpi-ok = 이 패키지의 ByeDPI가 있습니다.
diag-check-byedpi-missing = 계정이 이 패키지의 ByeDPI를 사용하지만 없거나 실행할 수 없습니다. 없으면 계정이 시작되지 않습니다.
diag-check-byedpi-missing-advice = TailSocks를 다시 설치하세요. 이 패키지에 ByeDPI가 없으면 계정 설정에서 다른 프로그램을 선택하거나 ByeDPI를 끄세요.
diag-check-share-ok = 다른 기기가 사용할 수 있는 공유 폴더: { $count }. 누가 읽거나 변경할 수 있는지는 네트워크 규칙이 결정합니다.
diag-check-share-shields = 폴더가 공유되어 있지만 계정이 들어오는 연결을 차단하므로 아무도 접근할 수 없습니다.
diag-check-share-problem = 폴더 공유가 켜져 있지만 공유된 폴더가 없습니다: { $reason }
diag-check-share-problem-advice = 공유 폴더 페이지에서 해결 방법을 알려 줍니다.
diag-check-share-folder = 없어졌거나 사용할 수 없는 공유 폴더: { $count }
diag-check-share-folder-advice = 복원하거나 공유 폴더에서 제거하세요.
diag-check-share-new = 다른 프로그램이 추가하거나 변경한 폴더: { $count }. 공유되지 않습니다.
diag-check-share-new-advice = 공유 폴더 페이지에서 확인하세요. 그곳에서 동의하거나 제거하세요.
diag-check-lan-open = 프록시가 다음 로컬 네트워크에 열려 있습니다: { $addresses }. 그곳의 누구나 연결할 수 있지만 비밀번호가 필요하며, 비밀번호는 암호화되지 않고 전송됩니다.
diag-check-lan-closed = 프록시가 { $address }의 로컬 네트워크에 닫혀 있습니다: { $reason }
diag-check-lan-closed-advice = 의도한 네트워크라면 프록시 설정에서 주소를 다시 여세요. 이 컴퓨터에서는 여전히 작동합니다.
diag-check-lan-unknown = 프록시가 { $address }의 로컬 네트워크에 열려 있는지 알 수 없습니다.
diag-check-lan-problem = 로컬 네트워크 접근에 문제가 있습니다: { $reason }
diag-check-lan-problem-advice = 해결될 때까지 프록시 설정에서 닫아 두세요.
diag-check-dpi-both = 한 계정에서 ByeDPI가 켜져 있고, 이 프로그램도 차단을 우회하려고 연결을 변경합니다: { $what }. 함께 사용하면 연결이 끊어질 수 있습니다.
diag-check-dpi-both-advice = 제어 서버에 연결할 수 없으면 둘 중 하나를 끄세요.
diag-check-dpi-other = 이 프로그램이 차단을 우회하려고 연결을 변경합니다: { $what }. 모든 계정에서 ByeDPI가 꺼져 있어서 서로 방해하지 않습니다.
diag-check-dpi-unknown = 한 계정에서 ByeDPI가 켜져 있습니다. zapret나 GoodbyeDPI 같은 다른 프로그램도 연결을 변경하는지 알 수 없습니다: { $reason }

# Messages start with "devices-".

# The account of both screens
devices-unknown = 계정을 아직 알 수 없습니다.
devices-outdated = 마지막으로 알려진 상태입니다. 최신이 아닐 수 있습니다.
devices-open-accounts = 계정 열기
devices-account-stopped = “{ $name }” 계정이 꺼져 있습니다. 기기를 보려면 켜세요.
devices-account-waiting = “{ $name }” 계정이 실행 중이 아닙니다. 다시 시작됩니다.
devices-account-failed = “{ $name }” 계정을 시작할 수 없었습니다.
devices-account-connecting = “{ $name }” 계정에 연결하는 중…
devices-account-loading = “{ $name }”의 기기를 불러오는 중…
devices-account-login = “{ $name }” 계정에 로그인되어 있지 않습니다.
devices-account-approval = 이 기기는 “{ $name }” tailnet의 관리자가 승인해야 합니다.
devices-account-off = “{ $name }” 계정의 연결이 끊어져 있습니다. 기기를 보려면 연결하세요.
devices-account-other = “{ $name }” 계정이 연결되어 있지 않습니다. 상태: { $state }.

# Both lists
devices-search = 이름, 주소, 시스템으로 검색
devices-online = 온라인
devices-offline = 오프라인
devices-state-unknown = 알 수 없음
devices-was-online = 온라인이었음
devices-was-offline = 오프라인이었음
devices-not-found = 찾은 항목이 없습니다
devices-clear = 검색 지우기
devices-elsewhere = 다른 필터에: { $count }
devices-show-elsewhere = 표시
devices-filter = 필터
devices-more = 더 보기
devices-search-short = 검색
devices-choose = 기기를 선택하세요
devices-kind-all = 전체
devices-kind-online = 온라인
devices-kind-mine = 내 기기
devices-kind-shared = 공유됨
devices-kind-tagged = 태그 있음
devices-kind-mullvad = Mullvad
devices-kind-own = 자체

# Devices
devices-this = 이 기기
devices-expired = 키 만료됨
devices-sort-state = 온라인 우선
devices-sort-name = 이름순
devices-empty = 볼 수 있는 다른 기기가 없습니다
devices-copy = 복사
devices-copy-name = 이름
devices-copy-full-name = 전체 이름
devices-copy-ipv4 = IPv4 주소
devices-copy-ipv6 = IPv6 주소
devices-copy-ssh = SSH 명령
devices-ssh-nc = 이 계정의 프록시를 통해 연결하며 nc가 필요합니다(Linux에서는 OpenBSD 버전).
devices-ssh-windows = ssh가 이 계정의 프록시를 사용하도록 설정되어 있어야 작동합니다: SOCKS5 { $proxy }.

# The page of one device. A reason is the end of the sentences that use it.
devices-of-account = 계정 “{ $name }”
devices-send = 파일 보내기…
devices-send-not = 파일을 보낼 수 없습니다: { $reason }
devices-use-as-exit = exit node로 사용
devices-use-as-exit-not = exit node로 사용할 수 없습니다: { $reason }
devices-exit-this = exit node로 선택됨
devices-open-exit-nodes = exit node 열기
devices-reason-not-current = TailSocks의 백그라운드 프로그램이 응답하지 않습니다
devices-reason-offline = 오프라인입니다
devices-reason-busy = 이 계정의 exit node가 이미 변경되는 중입니다
devices-reason-no-id = ID가 없습니다

# Exit nodes. What begins with "devices-kill-" is the short line for the
# message of the settings with the same end.
devices-kill = 킬 스위치
devices-kill-dns = DNS
devices-kill-off = 꺼짐: 트래픽이 exit node를 우회할 수 있습니다
devices-kill-not-running = 실행 중 아님: 지금은 아무것도 보호하지 않습니다
devices-kill-unknown = 지금 작동하는지 알 수 없습니다
devices-kill-no-exit = 켜져 있지만 exit node 없음: 트래픽이 직접 나갈 수 있습니다
devices-kill-ready = 켜져 있으며 차단이 보고되지 않았습니다
devices-kill-blocking = 연결 차단 중: exit node를 거치는 경로가 없습니다
devices-kill-direct-dns = 방금 이름을 직접 조회했습니다
devices-exit-now = Exit node
devices-exit-no-kill = 킬 스위치가 꺼져 있습니다. exit node가 작동하지 않으면 이 계정의 프록시를 통한 연결이 직접 나갈 수 있습니다.
devices-exit-last = 마지막으로 알려진 선택: { $name }
devices-exit-was = 마지막으로 알려진 선택
devices-exit-proxy = 프록시 모드에서 exit node는 이 계정의 프록시를 쓰는 프로그램에만 적용됩니다.
devices-exit-none = exit node 없음
devices-exit-selected = 선택됨: { $name }
devices-exit-selected-none = 선택된 exit node 없음
devices-exit-switching = { $name }(으)로 전환하는 중…
devices-exit-turning-off = exit node를 끄는 중…
devices-exit-failed = { $name }(으)로 전환할 수 없었습니다: { $reason }
devices-exit-none-failed = exit node를 끌 수 없었습니다: { $reason }
devices-exit-not-reported = TailSocks가 변경을 받아들였지만 다른 선택이 계속 적용 중입니다.
devices-exit-close = 닫기
devices-exit-unavailable = 선택한 exit node를 사용할 수 없습니다
devices-exit-offline = { $name }이(가) 오프라인입니다.
devices-exit-not-offered = { $name }은(는) exit node를 제공하지 않습니다.
devices-exit-missing = 이 계정에는 ID가 { $name }인 기기가 보이지 않습니다.
devices-exit-choose = 아래에서 다른 것을 선택하거나 끄세요.
devices-exit-empty = exit node를 제공하는 기기가 없습니다
devices-exit-empty-why = 기기가 제공해야 하고 관리자가 허용해야 합니다.

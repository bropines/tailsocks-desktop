# Messages start with "tun-". Every one of them gets $os: linux, macos or
# windows. On macOS the block is only partial, so only Linux may say "kill
# switch". Nothing here may promise what the limits deny: TUN is not tested.

tun-title = TUN
tun-preview = TUN은 실험적 기능입니다. 가상 머신에서만 테스트되었으므로 의존하지 마세요. 컴퓨터 전체의 네트워크를, 모든 사용자에 대해 변경합니다.

# The state in a few words. "Not known" never means "off".
tun-now-absent = TUN 서비스가 실행되지 않습니다
tun-now-no-layer = 알 수 없음: TailSocks에 연결되지 않음
tun-now-unknown = 알 수 없음
tun-now-blocking = 인터넷 없음: 차단이 켜져 있고 TUN이 작동하지 않습니다
tun-now-lost = exit node를 잃었으며 차단이 유지됩니다
tun-now-stopped = 꺼짐
tun-now-starting = 시작 중
tun-now-waiting = 중지됨, 다시 시작됩니다
tun-now-failed = 작동하지 않음
tun-now-conflict = 지금은 시작할 수 없음
tun-now-running = 실행 중, 연결 상태 알 수 없음
tun-now-connected = 연결됨
tun-now-disconnected = 연결 끊김
tun-now-connecting = 연결 중
tun-now-login = 로그인 필요
tun-now-approval = 네트워크 관리자가 이 기기를 승인해야 합니다

# One line each. The whole text opens below it.
tun-line-preview = 실험적: 가상 머신에서만 테스트됨
tun-line-blocking = 차단이 켜져 있어 인터넷이 없습니다
tun-line-direct = TUN이 작동하는 동안에도 차단이 없습니다
tun-line-other-program = 다른 프로그램이 차단을 끝냈습니다
tun-line-unknown = 차단이 켜져 있는지 알 수 없습니다
tun-line-browser = 차단이 켜져 있습니다: 여기서는 어떤 브라우저도 로그인 페이지를 열 수 없습니다
tun-browser-text = 다른 기기에서 QR 코드나 복사한 링크로 링크를 열거나, 인증 키로 로그인하세요. 이렇게 하면 다른 기기가 아니라 이 컴퓨터가 추가됩니다.
tun-line-owner-other = TUN은 다른 사용자의 것입니다
tun-line-owner-none = TUN에 아직 소유자가 없습니다
tun-line-owner-unknown = TUN의 소유자를 알 수 없습니다
tun-line-service = TUN의 상태를 알 수 없습니다
tun-line-node = 일부를 읽을 수 없었습니다
tun-lost = exit node를 잃었습니다. 다시 선택하세요
tun-lost-text = tailscaled가 선택한 exit node를 더 이상 알지 못합니다. TUN이 켜져 있는 동안에는 exit node를 선택할 때까지 차단이 유지됩니다. exit node 없이 계속하려면 TUN을 껐다가 다시 켜세요. TUN이 꺼지면 프로그램이 직접 연결할 수 있습니다.
tun-lost-choose = exit node 선택

# Its own account
tun-account-title = 계정
tun-node-later = 알 수 없음. TUN이 실행 중이고 소유자일 때 표시됩니다.
tun-value-unknown = 알 수 없음
tun-wait = 지금은 불가능합니다
tun-only-owner = 상태를 알 수 있는 동안에는 소유자만 변경할 수 있습니다
tun-choose-server = 서버를 선택하세요. 직접 운영하는 서버는 전체 주소가 필요합니다.
tun-login-key = 키로 로그인
tun-user = 사용자
tun-tailnet = 네트워크
tun-device = 이 기기
tun-key = 키 만료
tun-key-never = 없음
tun-key-expired = 만료되었습니다
tun-key-days = { $days ->
        [0] 오늘
        [one] { $days }일 후
       *[other] { $days }일 후
    }
tun-connection = 연결
tun-login-row = 로그인
tun-disconnect = 연결 끊기
tun-logout = 로그아웃
tun-new-link = TUN용 새 링크를 받을까요?
tun-new-link-server = 새 링크는 이 서버용입니다: { $server }
tun-unconfirmed = 여기서는 로그아웃되었습니다. 제어 서버가 확인하지 않았으며 이 기기를 여전히 목록에 둘 수 있습니다

# Its exit node
tun-exit-title = exit node
tun-exit-now = 현재
tun-exit-choose = 선택
tun-exit-without = exit node 없음
tun-exit-remove = 제거
tun-exit-lan = exit node 사용 중 로컬 네트워크
tun-exit-login = 먼저 로그인하고 연결하세요. tailscaled는 로그인 전에 한 선택을 저장하지 않습니다.
tun-exit-none = 없음
tun-exit-automatic = 자동으로 선택됨, 어느 것인지 알 수 없음
tun-exit-online = { $name }, 온라인
tun-exit-offline = { $name }, 오프라인
tun-exit-gone = { $name }은(는) 더 이상 이 네트워크의 exit node가 아닙니다
tun-exit-unsure = { $name }, 온라인인지 알 수 없음
tun-exit-unknown = 알 수 없음
tun-exit-search = 이름으로 검색
tun-exit-nothing = 이 네트워크에는 exit node가 없습니다.
tun-exit-not-found = 이 이름의 exit node가 없습니다.
tun-exit-suggested = 추천

# What is known now
tun-asking = TUN 서비스에 문의하는 중…
tun-no-layer = TailSocks의 백그라운드 프로그램이 응답하지 않아 TUN의 상태를 알 수 없습니다. TUN이나 그 차단이 꺼져 있다는 뜻은 아닙니다.
tun-absent = TUN 서비스가 설치되지 않았거나 실행되지 않습니다. 이전에 차단을 설정했다면 아직 남아 있을 수 있습니다. 아래의 관리자 명령으로 끝낼 수 있습니다.
tun-unknown = TUN 서비스가 무엇을 하는지 알 수 없습니다. TUN이나 그 차단이 꺼져 있다는 뜻은 아닙니다.
tun-says = 서비스 또는 백그라운드 프로그램의 메시지:
tun-state-stopped = TUN이 중지되었습니다
tun-state-starting = TUN을 시작하는 중입니다
tun-state-running = TUN 프로세스가 실행 중입니다. 네트워크가 작동하는지는 여기서 알 수 없습니다
tun-state-waiting = TUN이 종료되었으며 서비스가 다시 시작합니다
tun-state-failed = TUN이 작동하지 않습니다: 서비스가 포기했거나 무엇이 실행 중인지 알지 못합니다
tun-state-conflict = 지금은 TUN을 시작할 수 없습니다: 다른 Tailscale 클라이언트가 실행 중일 수 있습니다. 원인이 사라지면 TUN을 다시 켜세요
tun-state-other = 이 버전이 모르는 상태: { $state }
tun-wanted-on = 소유자가 TUN을 켰습니다.
tun-wanted-off = 소유자가 TUN을 껐습니다.
tun-owner-you = 당신이 TUN의 소유자입니다({ $owner }).
tun-owner-other = TUN의 소유자는 다른 사용자({ $owner })입니다. 소유자만 제어할 수 있습니다.
tun-owner-none = TUN에 소유자가 없습니다. 관리자가 아래 명령으로 소유자를 정해야 합니다.
tun-owner-unknown = TUN의 소유자는 { $owner }입니다. 당신인지는 알 수 없습니다.
tun-ssh-on = 관리자가 TUN에서 Tailscale SSH를 허용했습니다.
tun-ssh-off = TUN에서 Tailscale SSH가 꺼져 있습니다.

# The block now
tun-block-blocking = 차단이 켜져 있고 TUN이 작동하지 않아 인터넷이 없습니다. TUN이 작동하거나 직접 접속을 허용하면 복구됩니다. 브라우저도 로그인 페이지를 열 수 없습니다.
tun-block-on = 차단이 켜져 있습니다. 한계는 아래에 나열되어 있습니다. TUN이 로그인을 요청해도 브라우저가 그 페이지를 열 수 없습니다.
tun-block-lan = 차단은 로컬 네트워크는 통과시키지만 그 DNS는 통과시키지 않습니다.
tun-block-off = 지금은 차단이 없습니다. 직접 접속이 작동한다는 뜻은 아닙니다.
tun-block-no-exit = 지금은 차단이 없습니다. 서비스는 exit node가 선택되었거나 알 수 없을 때만 차단을 설정합니다. 직접 접속이 작동한다는 뜻은 아닙니다.
tun-block-direct = 직접 접속을 선택했으므로 TUN이 작동하는 동안에도 차단이 없습니다. 직접 접속이 작동한다는 뜻은 아닙니다.
tun-block-unknown = 차단이 켜져 있는지 알 수 없습니다({ $block }). 보호받고 있다고도, 꺼져 있다고도 가정하지 마세요.
tun-block-other-program = 다른 프로그램이 차단을 제거했거나 자체 규칙을 앞에 두었으며, 서비스는 이를 되돌릴 수 없습니다. 트래픽이 exit node를 우회해 직접 나갈 수 있습니다. 차단이 보호한다고도, 꺼져 있다고도 가정하지 마세요.

# Turning it on and off
tun-on = TUN 켜기
tun-on-again = 다시 시도
tun-off = TUN 끄고 차단 끝내기
tun-allow = 직접 접속 허용
tun-off-hint = TUN이 꺼지며 차단도 함께 끝납니다. 차단 설정은 다음을 위해 유지됩니다. 이 버튼은 상태를 알 수 없을 때도 작동합니다. 도움이 되지 않으면 소유자는 tailsocks-service off를, 관리자는 아래 명령을 실행할 수 있습니다.
tun-changing = 서비스를 기다리는 중입니다. TUN을 끄는 데 1분 넘게 걸릴 수 있습니다.
tun-error-tun_absent = 변경된 것이 없습니다: TUN 서비스가 설치되지 않았거나 실행되지 않습니다. 차단이 아직 남아 있을 수 있습니다
tun-error-tun_no_connection = 변경된 것이 없습니다: TUN 서비스에 연결할 수 없었습니다. 차단이 아직 남아 있을 수 있습니다
tun-error-tun_unclear = TUN 서비스가 이를 수행했는지 알 수 없습니다. 상태를 확인하세요
tun-error-tun_not_allowed = TUN 서비스가 이를 허용하지 않습니다
tun-error-tun_busy = TUN 서비스에 요청이 너무 많습니다. 몇 초 후에 다시 시도하세요
tun-error-tun_failed = TUN 서비스에서 오류가 보고되었습니다
tun-error-tun_bad_request = TUN 서비스가 요청을 받아들이지 않았습니다
tun-error-tun_protocol_mismatch = TUN 서비스의 버전이 다릅니다. 서비스와 TailSocks를 업데이트하세요
tun-error-tun_not_owner = TUN의 소유자만 할 수 있습니다
tun-error-tun_not_running = 변경된 것이 없습니다: TUN이 실행되지 않습니다

# The settings
tun-protection-title = 보호
tun-protection = { $os ->
        [linux] 킬 스위치(테스트되지 않음)
        [macos] 부분 보호(테스트되지 않음)
       *[other] 차단(테스트되지 않음)
    }
tun-protection-hint = { $os ->
        [linux] exit node가 선택되었거나 알 수 없으면 서비스가 차단을 설정합니다. 터널과 한계에 명시된 것만 내보내야 합니다. 기본값은 꺼짐입니다.
        [macos] exit node가 선택되었거나 알 수 없으면 서비스가 pf 규칙을 추가합니다. 부분적으로만 보호합니다: 컴퓨터가 시작될 때는 없고 다른 프로그램이 끝낼 수 있습니다. 아래의 한계를 읽어 보세요. 기본값은 꺼짐입니다.
       *[other] exit node가 선택되었거나 알 수 없으면 서비스가 차단을 설정합니다. 터널과 한계에 명시된 것만 내보내야 합니다. 기본값은 꺼짐입니다.
    }
tun-failure = TUN이 작동하지 않을 때
tun-failure-block = 차단. TUN이 작동하거나 직접 접속을 허용할 때까지 인터넷이 없습니다
tun-failure-direct = 직접 접속 허용. TUN이 작동하는 동안에도 차단 규칙이 없습니다
tun-failure-other = 이 버전이 모르는 선택: { $value }
tun-routes = 경로가 없는 동안 tailscaled의 직접 연결 허용
tun-routes-hint = 꺼두는 편이 더 안전합니다. 터널에 속해야 하는 tailscaled 자체 연결(예: DNS over HTTPS)에 관한 것입니다. 시스템에 경로가 지정되기 전에는 거부됩니다. 이 설정을 켜면 exit node를 우회해 직접 나갑니다.
tun-lookup = 마지막 수단으로 현재 네트워크의 DNS에 제어 서버를 문의
tun-lookup-hint = 꺼두는 편이 더 비공개적입니다. 이름으로 지정한 자체 제어 서버를 위한 것입니다. 차단이 켜져 있고 다른 방법으로 서버를 찾지 못하면, 현재 네트워크의 DNS(예: 공유기)에 그 이름 하나를 최대 10분에 한 번 문의합니다. 해당 DNS 서버와 그곳에서 평문 DNS를 볼 수 있는 사람은 그 이름을 알게 됩니다. 기억된 키가 있는 서버만 사용됩니다.
tun-lan = { $os ->
        [windows] 차단은 항상 로컬 네트워크를 막습니다. exit node 사용 중 로컬 네트워크 접근 설정은 이를 바꾸지 않습니다.
       *[other] 차단이 로컬 네트워크를 통과시키는지는 exit node 사용 중 로컬 네트워크 접근에 대한 tailscaled의 설정에 따릅니다. 그 DNS는 항상 막힙니다.
    }
tun-restarts = 변경하면 TUN이 다시 시작되어 TUN을 통한 연결이 끊어질 수 있습니다.
tun-not-owner = 소유자만, 상태를 알 수 있는 동안에만 TUN을 켜고 설정을 변경할 수 있습니다.

# Who can connect to this computer
tun-reachable = 이 컴퓨터의 프로그램은 규칙에 따라 Tailscale 네트워크의 기기에서 접근될 수 있습니다. 프록시 모드의 포트 보호는 여기서 작동하지 않습니다.

# The questions
tun-consequences = 그러면 이 컴퓨터의 모든 사용자의 프로그램이 직접 연결할 수 있습니다. 사이트에 실제 주소가 보이고, 인터넷 제공업체는 사이트 이름과 접속 위치를 보게 됩니다. 서비스가 정리하지 못하면 직접 접속이 여전히 작동하지 않을 수 있습니다.
tun-ask-on = 컴퓨터 전체에 TUN을 켤까요?
tun-ask-on-text = TUN은 실험적 기능이며 가상 머신에서만 테스트되었으므로 의존하지 마세요. TUN은 모든 사용자의 네트워크를 변경합니다. 재시작 후 서비스가 시작되면 다시 켜집니다. 차단에는 아래의 한계가 있습니다.
tun-ask-disconnect = TUN 연결을 끊을까요?
tun-ask-disconnect-text = TUN은 켜진 채로 있지만 네트워크는 끊어집니다. 차단이 켜져 있으면 인터넷이 없습니다. 차단이 없으면 다음과 같이 됩니다:
tun-ask-no-exit = exit node 없이 계속할까요?
tun-ask-no-exit-text = TUN은 네트워크에 연결된 채로 있지만 인터넷은 이를 거치지 않습니다. 차단도 끝납니다. tailscaled가 exit node를 잃은 경우에는 TUN을 끌 때까지 차단이 유지됩니다.
tun-ask-no-exit-confirm = exit node 없이
tun-ask-lan = 로컬 네트워크를 열까요?
tun-ask-lan-text = { $os ->
        [windows] 차단이 없을 때 프로그램이 exit node 사용 중에도 로컬 네트워크에 연결할 수 있습니다. 그러면 로컬 네트워크의 기기와 공유기가 이 컴퓨터의 연결을 볼 수 있습니다. 차단은 항상 로컬 네트워크를 막습니다.
       *[other] 차단이 켜져 있는 동안에도 프로그램이 exit node 사용 중에 로컬 네트워크에 연결할 수 있습니다. 그러면 로컬 네트워크의 기기와 공유기가 이 컴퓨터의 연결을 볼 수 있습니다. 차단이 켜져 있는 동안 그 DNS는 계속 막힙니다.
    }
tun-ask-lan-confirm = 열기
tun-ask-logout = TUN에서 로그아웃할까요?
tun-ask-logout-text = 이 컴퓨터의 TUN 로그인이 설정 및 exit node 선택과 함께 삭제됩니다. 그 선택이 사라지면 제어 서버가 응답하지 않아도 차단이 끝납니다. tailscaled가 exit node를 잃은 경우에는 TUN을 끌 때까지 차단이 유지됩니다.
tun-ask-off = TUN을 끄고 직접 접속을 허용할까요?
tun-ask-off-text = TUN이 꺼지며 재시작 후에도 꺼진 채로 있습니다. 차단이 끝납니다. 그 설정은 다음을 위해 유지됩니다.
tun-ask-off-confirm = 끄고 허용
tun-ask-unprotect = 차단을 끌까요?
tun-ask-unprotect-text = 지금 TUN이 작동하지 않으면 직접 접속이 즉시 허용됩니다. 작동 중이라면 실패할 때마다 직접 접속이 허용됩니다.
tun-ask-unprotect-confirm = 끄기
tun-ask-direct = TUN이 작동하지 않을 때 직접 접속을 허용할까요?
tun-ask-direct-text = TUN이 작동 중이어도 차단 규칙이 즉시 끝납니다. TUN이 실패하면 프로그램이 직접 연결합니다.
tun-ask-direct-confirm = 직접 접속 허용
tun-ask-routes = 경로가 없는 동안 tailscaled의 직접 연결을 허용할까요?
tun-ask-routes-text = 경로가 없는 동안 tailscaled가 문의하는 서버에 실제 주소가 보이며, DNS over HTTPS를 쓰면 프로그램이 조회하는 이름도 보입니다. TUN이 다시 시작되어 TUN을 통한 연결이 끊어집니다.
tun-ask-lookup = 현재 네트워크의 DNS에 제어 서버를 문의할까요?
tun-ask-lookup-text = 현재 네트워크의 DNS 서버와 그곳에서 평문 DNS를 볼 수 있는 사람이 제어 서버의 이름과 실제 주소를 알게 됩니다. 차단이 켜져 있는 동안 다른 방법으로 서버를 찾지 못할 때만 발생합니다. 잘못된 응답이 다른 서버를 당신의 서버로 위장시킬 수는 없습니다. 단, 기억될 때 이미 키가 잘못되어 있었다면 예외입니다.
tun-ask-lookup-confirm = 문의 허용
tun-cancel = 취소

# The limits of the block. The codes are in go/internal/tunservice/limits.go.
tun-limits = 차단의 한계
tun-limits-unknown = 서비스가 응답할 때까지 한계를 알 수 없습니다.
tun-limits-none = 서비스가 명시한 한계가 없습니다. 한계가 없다는 뜻은 아닙니다.
tun-other-limit = 이 버전이 모르는 한계: { $code }
tun-limit-not_at_boot = 컴퓨터가 시작될 때 서비스가 차단을 설정할 때까지 트래픽이 직접 나갑니다.
tun-limit-boot_needs_unit = 컴퓨터가 시작될 때 별도의 유닛이 차단을 설정합니다. 꺼져 있거나 실패하면 서비스가 시작될 때까지 트래픽이 직접 나갑니다.
tun-limit-boot_not_known = 컴퓨터가 시작된 직후 몇 초 동안 차단이 작동하는지 알 수 없습니다.
tun-limit-other_programs_can_end_it = 관리자 권한을 가진 다른 프로그램이 차단을 끝낼 수 있습니다.
tun-limit-noticed_late = 서비스는 차단이 제거되거나 변경된 것을 몇 초 뒤에야 알아챕니다. 그동안 트래픽이 직접 나갈 수 있습니다.
tun-limit-gap_after_removal = 차단이 제거되면 복구될 때까지 트래픽이 직접 나갑니다. 중지된 서비스는 차단을 복구하지 않습니다.
tun-limit-root_with_our_group = 차단은 tailscaled뿐 아니라 TailSocks의 그룹을 가진 root의 모든 프로그램을 내보냅니다.
tun-limit-root_with_our_mark = 차단은 tailscaled와 같은 방식으로 연결에 표시를 하는 root의 모든 프로그램을 내보냅니다.
tun-limit-tailscaled_without_route = 차단은 tailscaled의 모든 연결을 내보냅니다. 터널에 속해야 하는 연결도 시스템에 경로가 없는 동안에는 터널을 우회할 수 있습니다.
tun-limit-neighbour_discovery_anywhere = 모든 프로그램이 임의의 주소로 IPv6 이웃 탐색 패킷을 보낼 수 있습니다.
tun-limit-raw_frames = 차단은 관리자 권한 프로그램이 네트워크 카드에 직접 쓰는 것을 보지 못합니다.
tun-limit-bridged_frames = 차단은 브리지가 라우팅 없이 전달하는 것(예: 브리지된 가상 머신의 트래픽)을 보지 못합니다.
tun-limit-virtual_machines_not_known = 차단이 가상 머신과 컨테이너를 포함하는지 알 수 없습니다.
tun-limit-earlier_connections = 차단 이전에 다른 프로그램의 규칙이 허용한 연결은 계속됩니다.
tun-limit-lan_closed = exit node 사용 중 로컬 네트워크 접근이 허용되어 있어도 차단은 로컬 네트워크를 막습니다.
tun-limit-dns_ports_closed = 터널 밖에서는 tailscaled에도 포트 53과 853이 막힙니다. 이를 사용하는 서버와 기기에는 그곳에서 연결할 수 없습니다.
tun-limit-control_by_name = 터널이 작동하지 않는 동안 제어 서버를 이름으로 찾지 못할 수 있습니다. 그러면 TUN이 저절로 복구되지 않을 수 있습니다.
tun-limit-lookup_exception = 현재 네트워크의 DNS 조회가 켜져 있으면, 조회가 실행되는 동안 차단이 그 DNS 서버의 포트 53을 열며, 우리 것으로 위장할 수 있는 권한 있는 프로그램에도 열립니다.

# Beside the accounts
tun-more = 더 보기
tun-details = 자세히
tun-accounts = TUN과 프록시 계정
tun-accounts-login = TUN에는 별도의 자체 로그인이 있습니다. 아래 계정 중 어느 것도 TUN에 없으며, 키도 서로 복사되지 않습니다.
tun-accounts-ports = 프록시 계정은 TUN과 동시에 작동합니다. 주소와 포트는 그대로이며 TUN 자체는 프록시 포트를 열지 않습니다.
tun-accounts-traffic = 프록시 계정의 연결은 TUN과 그 exit node를 거쳐야 하며, 차단이 켜져 있고 TUN이 작동하지 않는 동안에는 멈춰야 합니다. 테스트되지 않았습니다.
tun-account = { $name }: SOCKS5 { $socks }, HTTP { $http }
tun-accounts-none = 프록시 계정이 없습니다.

# The commands
tun-admin = 관리자용 명령
tun-admin-hint = { $os ->
        [windows] TailSocks는 이를 실행하지 않으며 더 높은 권한이나 비밀번호를 요구하지 않습니다. 관리자 권한으로 명령 프롬프트(PowerShell이 아닌 cmd)를 열고 순서대로 입력하세요.
       *[other] TailSocks는 이를 실행하지 않으며 비밀번호를 요구하지 않습니다. 터미널에서 순서대로 입력하세요. sudo가 비밀번호를 묻습니다.
    }
tun-copy = 복사
tun-command-install = 서비스 설치
tun-command-install-hint = 관리자로 한 번, TailSocks 패키지의 "tun" 폴더에서 실행하세요. Windows에서는 먼저 wintun.dll(amd64, wintun.net에서)을 그 폴더에 넣으세요. TailSocks는 이 명령을 직접 실행하지 않습니다.
tun-command-take = 이 사용자를 TUN의 소유자로 만들기
tun-command-take-hint = TUN에 다른 소유자가 있거나 설정을 읽을 수 없으면 TUN이 꺼지고 차단이 끝납니다. 새 소유자는 이전 소유자의 노드를 받지 못하며 설정은 기본값으로 돌아갑니다.
tun-command-ssh_on = Tailscale SSH 허용
tun-command-ssh_on-hint = Tailscale SSH를 쓰면 TUN이 로그인한 tailnet을 제어하는 사람이 이 컴퓨터에 어떤 사용자로든, root로도 로그인할 수 있습니다. 그 tailnet은 TUN의 소유자가 선택합니다. TUN이 다시 시작될 수 있습니다.
tun-command-ssh_off = Tailscale SSH 끄기
tun-command-ssh_off-hint = TUN이 다시 시작될 수 있습니다.
tun-command-reset = 서비스를 중지하고 TUN을 끄고 차단 끝내기
tun-command-reset-hint = 서비스가 응답하지 않거나 소유자가 없을 때 사용합니다. 그러면 트래픽이 직접 나갈 수 있습니다. 두 번째 명령이 서비스가 아직 실행 중이라고 하면 기다렸다가 다시 실행하세요.
tun-command-last_way = 서비스 프로그램이 사라진 경우 차단 끝내기
tun-command-last_way-hint = TailSocks의 규칙만 제거합니다. 그러면 트래픽이 직접 나갈 수 있습니다. 서비스가 실행 중이면 먼저 중지하세요. 그렇지 않으면 서비스가 차단을 다시 설정합니다.
tun-mac-leaks-title = macOS: 알려진 누출이 있는 부분 보호
tun-mac-leaks = 누출: 시작 직후 몇 초, pf를 바꾸는 다른 프로그램, 규칙 제거 후 몇 초.
tun-mac-leaks-more = pf 규칙은 다음 경우에 트래픽을 막지 못합니다: 컴퓨터가 시작된 직후 몇 초 동안, 다른 프로그램이 pf의 기본 규칙을 바꾸거나 자신의 규칙을 우리 규칙보다 앞에 두거나 네트워크 인터페이스를 건너뛰게 할 때(상태가 "알 수 없음"이 됨), 규칙이 제거된 뒤 서비스가 되돌릴 때까지 몇 초 동안. tailscaled 자체는 항상 나갈 수 있습니다.
tun-reveal = 명령 보기
tun-confirming = 시스템의 확인을 기다리는 중…

# TUN via hev
tun-hev-title = hev를 통한 TUN
tun-hev-about = hev-socks5-tunnel이 컴퓨터 전체의 트래픽을 한 계정의 SOCKS5 프록시로 보냅니다. 그 계정의 tailscaled는 관리자 권한 없는 일반 프록시로 남고, TUN 서비스는 hev만 실행합니다. 이름은 계정이 확인합니다(MagicDNS 포함). 켜져 있는 동안에는 hev나 프록시가 멈춰도 tailscaled 자신 외에는 터널 밖으로 아무것도 내보내지 않습니다. TUN 모드는 한 번에 하나만 켤 수 있습니다. 실제 시스템에서는 아직 시험하지 않았습니다.{ $os ->
        [macos] {" "}macOS의 알려진 누출: 스스로 네트워크 인터페이스에 묶이는 내 프로그램과 로컬 네트워크로의 내 연결은 터널을 거치지 않을 수 있습니다.
       *[other] {""}
    }
tun-hev-off = 꺼짐
tun-hev-guard-unknown = hev를 통한 TUN의 보호가 아직 남아 있는지 알 수 없습니다. 확실히 하려면 끄세요.
tun-hev-stopping = hev를 통한 TUN을 끄는 중
tun-hev-running = 모든 트래픽이 { $name }(포트 { $port })을(를) 통과합니다
tun-hev-starting = hev를 통한 TUN을 시작하는 중
tun-hev-blocked = hev를 통한 TUN이 작동하지 않습니다. 다시 작동하거나 끌 때까지 트래픽이 차단됩니다
tun-hev-turn-on = 이 계정으로 켜기
tun-hev-turn-off = hev를 통한 TUN 끄기
tun-hev-lan = 프로그램이 로컬 네트워크에 직접 접속하도록 허용
tun-hev-native-on = 먼저 TUN을 끄세요. 한 번에 하나의 모드만 켤 수 있습니다.

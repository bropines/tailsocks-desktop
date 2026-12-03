# Messages start with "protection-".

# The proxies' password
protection-password = 프록시 비밀번호
protection-password-set = SOCKS5와 HTTP에 설정됨
protection-password-none = 설정 안 됨: 여기의 모든 사용자가 프록시를 사용할 수 있습니다
protection-password-none-old = 설정 안 됨: tailnet도 프록시에 접근할 수 있습니다
protection-password-off = 비밀번호가 없으면 이 컴퓨터의 다른 사용자가 이 계정의 두 프록시를 모두 사용할 수 있습니다. tailnet의 기기는 “로컬 프록시”에서 열어 준 프록시만 사용할 수 있습니다.
protection-password-off-old = 비밀번호가 없으면 이 컴퓨터의 다른 사용자가 이 계정의 두 프록시를 모두 사용할 수 있습니다. 들어오는 연결이 차단되어 있지 않다면 이 컴퓨터에 연결할 수 있는 tailnet의 기기도 마찬가지입니다.
protection-password-on = 사용자 이름과 비밀번호는 SOCKS5와 HTTP 두 프록시 모두에 적용됩니다.
protection-password-limits = 일부 프로그램은 프록시 비밀번호를 보낼 수 없습니다. 예를 들어 Chromium 기반 브라우저는 SOCKS5에 비밀번호를 보낼 수 없고, Windows의 시스템 프록시는 아예 보낼 수 없습니다.
protection-password-udp = 비밀번호는 SOCKS5를 통한 UDP를 덜 효과적으로 보호합니다: SOCKS5는 프로그램의 IP 주소와 포트만 확인합니다. 프로그램이 포트를 지정하지 않으면 이 컴퓨터의 다른 프로그램이 첫 요청 전에 그 자리를 차지할 수 있습니다. 드물게는 다른 계정 tailnet의 기기도 그럴 수 있습니다.
protection-password-udp-title = SOCKS5를 통한 UDP
protection-password-udp-short = tailnet으로부터 보호되지 않음
protection-password-udp-off = SOCKS5가 tailnet에 열려 있고 UDP 보호가 꺼져 있습니다. 이 계정 tailnet의 다른 기기가 비밀번호 없이 프록시로 데이터를 보내거나 프로그램의 응답을 받을 수 있습니다. 보호 설정은 “로컬 프록시”에 있습니다.
protection-password-visible = 사용자 본인의 프로그램은 여전히 비밀번호를 읽을 수 있습니다: 실행 중인 tailscaled의 환경과 계정 폴더 안의 파일에서 읽을 수 있습니다.
protection-restarts = 변경할 때마다 계정이 실행 중이면 한 번 다시 시작되며 연결이 끊어집니다.
protection-password-generate = 만들기
protection-password-regenerate = 새로 만들기
protection-password-own = 직접 정한 비밀번호
protection-password-enter = 입력…
protection-password-see = 현재 비밀번호
protection-password-show = 표시
protection-password-hide = 숨기기
protection-password-without = 비밀번호 없이 프록시 사용
protection-password-remove = 제거
protection-user = 사용자 이름
protection-secret = 비밀번호
protection-unclear = 응답에서 비밀번호를 읽을 수 없었습니다.

# On the accounts page
protection-urls = 프록시에는 사용자 이름과 비밀번호가 필요합니다. 이 버튼은 전체 주소를 복사하며 주소에는 비밀번호가 들어 있습니다:
protection-url-socks = 비밀번호가 포함된 SOCKS5 URL 복사
protection-url-http = 비밀번호가 포함된 HTTP URL 복사
protection-url-copied = 비밀번호와 함께 복사됨

# On the devices page
protection-ssh = 복사할 SSH 명령이 없습니다: 이 프록시에는 비밀번호가 필요합니다. nc는 비밀번호를 보낼 수 없고 tailsocks 프로그램이 없습니다.

# The kill switch
protection-kill-switch = 킬 스위치
protection-kill-hint = exit node가 선택되었지만 그것을 거치는 경로가 없는 동안 이 계정의 프록시를 통한 연결과 이름 조회가 거부됩니다. 그렇지 않으면 직접 나가게 됩니다.
protection-kill-limits = 이 프록시를 쓰지 않는 프로그램은 보호하지 않습니다. 이 계정의 tailscaled가 중지된 뒤에도 아무것도 보호되지 않습니다: 그때는 프록시가 닫혀 있고 프로그램이 그렇게 설정되어 있으면 직접 연결할 수 있습니다.
protection-around = exit node 우회 허용
protection-around-on = exit node를 우회할 수 있음
protection-needs = 먼저 킬 스위치를 켜세요
protection-kill-dns = exit node가 찾지 못하는 공개 이름
protection-kill-dns-hint = 공개 이름은 exit node를 거치는 모든 방법이 실패한 뒤에만 직접 조회합니다. 그러면 로컬 네트워크, 그 DNS 서버, 공개 DNS 서버가 이름과 이 컴퓨터의 주소를 볼 수 있습니다. 연결은 계속 차단됩니다.
protection-kill-cgnat = 100.64.0.0/10의 다른 네트워크
protection-kill-cgnat-hint = Tailscale과 같은 주소를 쓰는 네트워크(예: 인터넷 제공업체의 네트워크)용입니다. 이 범위의 주소 중 tailnet의 어떤 기기도 갖지 않은 주소는 exit node를 우회해 직접 연결됩니다.
protection-kill-search = 이 컴퓨터의 검색 도메인이 붙은 이름
protection-kill-search-hint = 찾지 못한 이름은 뒤에 검색 도메인을 붙여 다시 시도합니다. 예를 들어 nas.office 다음에 nas.office.company.example을 시도합니다. 이렇게 길어진 이름은 다른 네트워크의 것이라도 exit node를 우회해 직접 물을 수 있습니다. 이를 끄면 그런 이름은 전체를 쓰세요. 점이 없는 이름은 전과 같이 작동합니다.

# Its state in a few words, and as a whole
protection-short-off = 킬 스위치가 꺼져 있음
protection-short-ready = 켜짐, exit node가 선택됨
protection-short-no-exit = exit node가 없어 아무것도 보호되지 않음
protection-short-blocking = 차단 중: 경로가 없음
protection-short-direct-dns = 이름을 exit node를 우회해 조회함
protection-short-not-running = 아무것도 보호되지 않음: tailscaled가 실행되지 않음
protection-short-unknown = 작동하는지 알 수 없음
protection-kill-not-running = 이 계정의 tailscaled가 실행되지 않아 킬 스위치가 지금 아무것도 보호하지 않습니다.
protection-kill-unknown = 킬 스위치가 지금 작동하는지 알 수 없습니다.
protection-kill-no-exit = 킬 스위치가 켜져 있지만 exit node가 선택되지 않아 연결이 직접 나갈 수 있습니다.
protection-kill-ready = 선택한 exit node에 대해 킬 스위치가 켜져 있습니다. tailscaled는 지금 무언가를 차단하고 있다고 보고하지 않습니다.
protection-kill-blocking = 킬 스위치가 연결을 차단하고 있습니다: 선택한 exit node를 거치는 경로가 없습니다. 다른 exit node를 선택하거나 킬 스위치를 끄세요.
protection-kill-direct-dns = DNS가 exit node를 통해 작동하지 않습니다. 최근 1분 동안 설정에서 허용한 대로 이름을 직접 조회했습니다.

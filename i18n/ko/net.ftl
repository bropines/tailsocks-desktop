# Messages start with "net-". They are about pings, the network test and DNS.

net-title = 계정의 네트워크
net-now = 방금
net-ago = { $count }{ $unit ->
    [minutes] 분
    [hours] 시간
   *[days] 일
} 전
net-ms = { $ms } ms
net-unknown = 알 수 없음
net-not-understood = 앱이 응답을 이해하지 못합니다
net-stop = 중지
net-stopped = 중지됨
net-again = 다시 측정
net-more = 여기에 표시되지 않음: { $count }
net-cut = 더 있지만 표시되지 않습니다.
net-tun = 프록시 모드의 계정에 관한 것입니다. TUN에는 자체 tailscaled가 있으며 여기서는 TUN에 대해 아무것도 알려주지 않습니다.

# Pings to one device
net-ping-title = Ping
net-ping = 지금 ping
net-ping-again = 다시 ping
net-ping-hint = 계정의 tailscaled가 경로를 찾기 위해 스스로 하는 것처럼 ping을 5번 보냅니다. 기기가 응답하는지와 어떻게 응답하는지 보여줍니다. 프로그램은 다른 경로를 쓸 수 있습니다. “중지”하면 더 보내지 않습니다. 각 ping은 최대 5초 기다립니다. Mullvad의 exit node는 응답할 수 없습니다.
net-ping-try = ping { $count }회 중 { $n }번째
net-ping-none = { $count ->
    [one] ping에 응답이 없습니다
   *[other] ping { $count }회에 응답이 없습니다
}
net-ping-some = 응답: { $count }회 중 { $answered }회
net-ping-silent = 응답 없음
net-ping-impossible = ping에 응답할 수 없습니다
net-ping-failed = 실패: { $reason }
net-way-direct = 직접, { $addr }
net-way-relay = 릴레이 { $addr } 경유
net-way-peer-relay = 피어 릴레이 경유, { $addr }
net-way-unknown = 경로를 알 수 없음

# Pings to all exit nodes
net-all = 지연 시간
net-all-start = 모두 ping
net-all-again = 모두 다시 ping
net-all-hint = 아래에 표시된 exit node 중 최대 50개를 한 번에 4개씩 테스트합니다. 검색이 어느 것을 테스트할지 정합니다. 이 페이지가 열려 있는 동안에만 진행되며 어느 것도 선택하지 않습니다. 온라인인 것만 테스트합니다. Mullvad의 exit node는 ping에 응답할 수 없습니다. “추천”이 이들을 비교합니다. 짧은 시간이 exit node의 인터넷이 빠르다는 뜻은 아닙니다.
net-all-none = 이 중 ping에 응답할 수 있는 것이 없습니다
net-all-tested = 테스트함: { $count }개 중 { $n }개
net-all-fastest = 가장 빠름: { $name }, { $time }
net-all-silent = 응답한 것이 없습니다
net-all-sort = 빠른 순
net-all-this = 가장 빠름
net-all-no-answer = 응답 없음
net-all-failed = 실패

# The network test
net-check = 네트워크 테스트
net-measure = 지금 측정
net-check-hint = 계정의 tailscaled가 가끔 스스로 하는 것처럼 지금 네트워크를 측정합니다. 제어 서버의 릴레이 서버와 공유기에 평소 방식대로 문의합니다: 제어 서버용 프록시와 킬 스위치는 바뀌지 않습니다. 이 문의는 exit node를 거치지 않습니다. 릴레이에는 항상 그렇듯 이 컴퓨터의 주소가 보입니다.
net-measured = 측정: { $ago }
net-no-relays = 제어 서버가 릴레이를 제공하지 않아 측정할 수 없습니다
net-no-report = tailscaled가 제때 보고하지 않았습니다. 네트워크가 있나요?
net-connection = 연결
net-works = 작동함
net-works-not = 작동하지 않음
net-udp = UDP
net-udp-blocked = 차단됨: 기기에는 릴레이를 통해서만 연결됩니다
net-udp-hint = 다른 기기와의 직접 연결에는 UDP가 필요합니다.
net-ipv4 = IPv4
net-ipv6 = IPv6
net-ipv6-off = 시스템에서 꺼져 있음
net-ip-hint = 릴레이에 보이는 이 컴퓨터의 공용 주소입니다. exit node의 주소가 아닙니다.
net-nat = NAT
net-nat-easy = 쉬움: 보통 직접 연결이 가능합니다
net-nat-hard = 어려움: 직접 연결이 자주 불가능합니다
net-nat-hint = NAT가 어려우면 공유기가 목적지마다 다른 포트를 씁니다. 공유기의 포트 매핑이 도움이 될 수 있습니다.
net-mapping = 포트 매핑
net-mapping-none = 공유기가 제공하지 않습니다
net-mapping-hint = 포트 매핑이 있으면 공유기가 다른 기기의 직접 연결을 허용합니다. 이는 공유기가 제공하는 것을 말하며 지금 포트가 열려 있다는 뜻이 아닙니다.
net-mtu = MTU
net-mtu-fine = { $mtu }, { $needed }에 충분합니다
net-mtu-small = { $mtu }은(는) 너무 작습니다. { $needed }이(가) 필요합니다
net-mtu-hint = 인터넷으로 이어지는 인터페이스의 최대 패킷 크기입니다. 너무 작으면 직접 연결에서 큰 패킷이 손실될 수 있습니다: 작은 요청은 작동하지만 큰 응답은 도착하지 않습니다. 릴레이는 영향을 받지 않습니다. 원인은 다른 VPN이나 가상 머신일 수 있습니다.
net-portal = 네트워크 로그인 페이지
net-portal-off = 찾지 않음
net-portal-hint = 호텔과 카페에는 이런 페이지(캡티브 포털)가 있는 경우가 많습니다. 이를 찾으려면 제어 서버용 프록시를 우회해 Tailscale의 서버에 직접 문의해야 합니다. 그래서 TailSocks는 이 기능 없이 빌드됩니다.
net-relays = 릴레이: { $count }
net-relay-home = 홈
net-relay-unmeasured = 이번에는 측정되지 않음
net-relays-hint = tailscaled는 모든 릴레이를 5분마다만 측정합니다.

# DNS
net-dns = DNS
net-dns-network = 100.100.100.100에 문의하는 프로그램용
net-dns-state = 네트워크의 DNS
net-dns-settings = DNS 설정
net-dns-on = 켜짐
net-dns-none = 없음
net-dns-off = 여기서는 사용 안 함
net-dns-off-line = 네트워크의 DNS를 껐습니다
net-dns-off-hint = 100.100.100.100만 영향을 받습니다. 프록시가 조회하는 이름은 이와 무관합니다. 이 카드의 나머지는 제어 서버가 보낸 내용입니다.
net-dns-magic = MagicDNS
net-dns-magic-off = 이 네트워크에서 꺼짐
net-dns-magic-hint = tailscaled가 기기 이름을 스스로 알고 있어 서버에 묻지 않습니다.
net-dns-servers = DNS 서버
net-dns-servers-hint = 그 밖의 모든 이름용입니다. exit node를 쓰면 보통 그 노드에 대신 묻습니다.
net-dns-with-exit = { $addr }(exit node 사용 시에도)
net-dns-search = 검색 도메인
net-dns-records = 서버의 추가 이름
net-dns-routes = 도메인별 자체 서버
net-dns-routes-hint = 이 도메인의 이름은 이 서버들에 문의합니다. exit node를 쓰면 보통 사용되지 않습니다.
net-dns-route-none = tailscaled가 아는 이름만
net-dns-proxies = 계정의 프록시
net-dns-proxies-row = 네트워크 밖의 이름
net-dns-proxies-hint = SOCKS5와 HTTP 프록시는 기기 이름과 제어 서버가 준 추가 이름을 압니다. 나머지는 여기 표시된 대로 조회하며 이 컴퓨터의 DNS는 쓰지 않습니다. 프로그램이 프록시를 쓰기 전에 스스로 이름을 조회하면 이것은 적용되지 않습니다.
net-dns-proxies-tailscaled = 위와 같은 Tailscale DNS: 분할 DNS, exit node의 DNS 또는 위의 서버, 없으면 { $servers }. 이 컴퓨터의 DNS는 절대 사용하지 않습니다.
net-dns-proxies-doh = DNS-over-HTTPS 서버 { $server }, exit node가 있으면 그것을 거칩니다. 네트워크의 이름은 계속 Tailscale DNS가 조회합니다.
net-dns-proxies-system = 이 컴퓨터 자체의 DNS
net-dns-proxies-exit = exit node, 또는 그것을 통한 { $servers }. 킬 스위치는 설정에서 더 많이 허용할 수 있습니다.
net-dns-proxies-either = exit node, 또는 제공하지 않으면 이 컴퓨터 자체의 DNS
net-dns-lookup = 이름 조회
net-dns-name = 이름
net-dns-kind = 유형
net-dns-result = 결과
net-dns-look-up = 조회
net-dns-lookup-hint = 100.100.100.100에 묻는 프로그램처럼 tailscaled의 리졸버에 문의합니다. 같은 서버, 백업, 킬 스위치가 적용됩니다. 계정의 프록시는 다른 방식으로 이름을 조회하므로 다른 결과가 나올 수 있습니다. 보호된 exit node 밖의 DNS 서버가 이름을 볼 수 있으면 먼저 묻습니다.
net-dns-empty = 이 유형의 레코드가 없습니다
net-dns-found = 레코드: { $count }
net-dns-no-name = 그런 이름이 없습니다
net-dns-error = 응답이 오류입니다: { $code }
net-dns-answer = 응답
net-dns-ttl = { $seconds }초 동안 유효
net-dns-asked = 이 이름의 서버
net-dns-asked-hint = tailscaled는 그중 어느 것이 응답했는지 알려주지 않습니다. 이름을 스스로 알고 있거나 백업 DNS에 물었을 수 있습니다.
net-dns-question = 이 이름을 조회할까요?
net-dns-question-text = 아직 아무것도 보내지 않았습니다. 이름 “{ $name }”을(를) 보호된 exit node 밖의 DNS 서버가 볼 수 있습니다:
net-dns-question-long = 해당 서버와 경로상의 네트워크가 이름과 이 컴퓨터의 주소를 볼 수 있습니다. 이 페이지를 떠나거나 계정의 exit node 또는 보호가 바뀔 때까지 같은 이유로는 다시 묻지 않습니다.
net-dns-question-yes = 조회
net-dns-question-no = 취소
net-dns-leaves-no_exit_node = exit node가 선택되지 않아 네트워크의 DNS 서버나 백업에 직접 물을 수 있습니다.
net-dns-leaves-no_kill_switch = 킬 스위치가 꺼져 있어 이름이 exit node를 우회할 수 있습니다.
net-dns-leaves-direct_dns = exit node가 찾지 못하면 킬 스위치가 공개 이름을 직접 조회할 수 있습니다. 그러면 백업 DNS 서버에 묻습니다.
net-dns-leaves-networks = 킬 스위치가 일부 네트워크가 exit node를 우회하도록 허용합니다. 그곳의 DNS 서버에 직접 물을 수 있습니다.
net-dns-leaves-other = 다른 이유: { $reason }

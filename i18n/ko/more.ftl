# Messages start with "more-".
more-search = 설정 검색
more-search-none = 찾은 항목이 없습니다
more-search-none-line = 영어나 한국어로 다른 단어를 입력해 보세요.
more-unknown = 계정을 시작하고 로그인하세요
more-old-layer = 백그라운드 프로그램이 너무 오래되었습니다. 교체하세요

# With the kill switch
more-lan = exit node가 실패하면 로컬 네트워크 허용
more-lan-hint = exit node를 거치는 경로가 없는 동안 프록시를 쓰는 프로그램이 프린터 같은 로컬 주소에 우회해서 접근할 수 있습니다. 이때 네트워크의 기기는 이러한 연결과 이 컴퓨터의 주소를 볼 수 있습니다. exit node가 작동하는 동안에는 이런 주소도 exit node를 거칩니다. 다시 시작하지 않아도 즉시 적용됩니다.
more-lan-needs = 킬 스위치가 없으면 아무것도 바뀌지 않습니다
more-exit-auto = exit node가 없는 동안 직접 연결
more-exit-auto-hint = 선택한 exit node를 20초 동안 사용할 수 없으면 TailSocks가 exit node를 선택 해제하여 프록시를 쓰는 프로그램이 직접 연결되고 이 컴퓨터의 주소가 보입니다. 노드가 돌아오면 자동으로 다시 선택됩니다. 직접 exit node를 선택하거나 계정을 중지하면 대기가 끝납니다. 킬 스위치가 꺼져 있을 때만 사용합니다.
more-exit-auto-kill = 킬 스위치가 켜져 있으면 작동하지 않습니다
more-exit-auto-unknown = 킬 스위치가 꺼져 있는지 알 수 없습니다

# The proxies
more-tailnet-title = tailnet에서의 접근
more-open-socks = SOCKS5를 tailnet에 열기
more-open-http = HTTP 프록시를 tailnet에 열기
more-open-hint = 네트워크 규칙이 허용하면 이 계정의 tailnet 기기가 이 컴퓨터를 프록시로 사용할 수 있습니다. 킬 스위치를 포함해 같은 규칙이 적용되며, 마치 이 컴퓨터인 것처럼 인터넷, 로컬 네트워크, tailnet에 접근합니다. 다른 계정의 프록시는 닫힌 채로 유지됩니다.
more-open-effect = 프록시가 열려 있는 동안에는 이 컴퓨터 자체(localhost)에 연결하지 않으며, 이 컴퓨터의 프로그램도 마찬가지입니다. 변경은 약 1초 후에 적용됩니다. 프록시를 닫으면 다른 기기의 연결이 끝납니다.
more-open-udp = 다른 기기에는 이 컴퓨터의 임의 포트로 UDP를 허용하는 네트워크 규칙이 필요합니다. 다른 포트가 닫혀 있는 동안에는 작동하지 않습니다(아래 참조). SOCKS5를 닫은 뒤 1분 동안 이 컴퓨터로의 UDP가 거부될 수 있습니다.
more-open-no-password = 비밀번호 없이 열기
more-open-password = 비밀번호 사용
more-udp = tailnet으로부터 SOCKS5의 UDP 보호
more-udp-hint = SOCKS5는 프로그램이 연결할 때 비밀번호를 요구하지만 그 뒤의 UDP에는 요구하지 않습니다. 이 설정을 켜면 프로그램이 실행 중인 기기에서만 UDP를 받습니다. SOCKS5가 tailnet에 열려 있을 때만 의미가 있습니다. 다른 기기에서 UDP가 작동하지 않는 경우가 아니라면 켜 두세요.
more-udp-off = 이 보호가 꺼져 있습니다
more-udp-off-hint = SOCKS5가 tailnet에 열려 있는 동안 tailnet의 다른 기기가 비밀번호 없이 프록시로 데이터를 보내거나 프로그램을 가장해 그 응답을 받을 수 있습니다. 다른 기기의 프로그램에 대해 이 컴퓨터의 프로그램도 같은 일을 할 수 있습니다. 다른 계정은 계속 보호됩니다.
more-ports-title = 이 컴퓨터의 다른 포트
more-strict = 다른 포트를 tailnet에 대해 닫기
more-strict-hint = 보통은 네트워크 규칙이 허용하면 tailnet의 기기가 이 컴퓨터의 다른 프로그램에 연결할 수 있습니다. 이 설정을 켜면 아래의 열린 포트와 직접 연 프록시에만 접근할 수 있습니다.
more-ports = 열린 포트
more-ports-hint = 다른 포트가 닫혀 있을 때만 의미가 있습니다. 쉼표로 구분해 숫자를 입력하고 UDP는 udp:를 붙이세요. 예: 5555, udp:1234. 프록시 포트에는 별도의 설정이 있습니다.
more-stop = 닫기가 확인되지 않으면 중지
more-stop-hint = 디스크가 가득 찼다는 등의 이유로 TailSocks가 tailnet에 대해 무언가를 닫지 못하면 경고하고 계속 시도합니다. 이 설정을 켜면 1분, 길어도 1분 30초 후에 이 계정도 중지합니다. 모든 연결이 끊어지며 직접 다시 시작해야 합니다. 켜지 않으면 닫기가 성공하거나 계정을 중지할 때까지 접근 가능한 상태로 남을 수 있습니다. 직접 연 것 때문에 계정이 중지되는 일은 없습니다.

# Others
more-dns = tailnet의 DNS(MagicDNS)
more-dns-hint = 프로그램이 프록시를 통해 묻는 100.100.100.100의 응답만 바꿉니다. 끄면 tailnet의 DNS 서버와 개별 도메인 규칙을 사용하지 않습니다. 프록시가 스스로 조회하는 이름은 이 설정과 무관합니다. 다시 시작하지 않아도 즉시 적용됩니다.
more-port = 포트 443 우선
more-port-hint = 일부 네트워크는 포트 80으로의 제어 서버 연결을 끊습니다. 네트워크에서 포트 443이 작동하지 않으면 끄세요. 그러면 포트 80을 먼저 시도합니다.
more-port-http = 서버 주소가 http://입니다
more-watch-title = 파일 받기
more-watch = 보내는 쪽이 사라진 것을 더 빨리 알아차리기
more-watch-hint = Taildrop 파일을 보내는 도중 기기가 고장 나면 파일 이름이 2시간 넘게 사용 중인 상태로 남을 수 있습니다. 이 설정을 켜면 최대 75초 후에 풀립니다. 느린 기기도 전송을 마칠 수 있지만, 기기에 1분 정도 네트워크가 없으면 파일이 중단될 수도 있습니다.
more-restarts = 실패 후 연속 재시작 횟수
more-restarts-hint = tailscaled를 다시 시작하는 횟수입니다. 0에서 99까지이며 기본값은 5입니다. 0은 제한 없음을 뜻합니다. 1분 넘게 실행되면 횟수가 다시 시작됩니다. 직접 중지한 계정은 저절로 시작되지 않습니다.
more-restarts-wrong = 0에서 99 사이의 숫자를 입력하세요.

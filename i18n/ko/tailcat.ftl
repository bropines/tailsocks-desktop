# Messages start with "tailcat-". Ports are text, so that no language writes
# them like an amount.
tailcat-title = TailCat
tailcat-about = TailCat은 계정 없이 두 컴퓨터를 연결합니다. 클라이언트는 TailCat 서버의 포트를 여기서 사용할 수 있게 하거나 SOCKS5 프록시로 서버를 통과합니다. 서버의 주소는 비밀입니다. 서버가 누구나 접속하게 허용하면 주소를 가진 사람은 누구나 서버를 사용할 수 있으며, 서버가 새 주소를 받을 때까지 계속됩니다. 이 트래픽은 모든 계정, 출구 노드, 킬 스위치를 거치지 않습니다. 릴레이에는 시스템 프록시를 사용할 수 있지만 직접 연결에는 절대 사용하지 않습니다. UDP는 지원되지 않으며 TailCat은 TUN과 함께 시작되지 않습니다.
tailcat-row = 켜짐: { $count }개 중 { $on }개
tailcat-row-none = 터널 없음
tailcat-tunnels = 터널
tailcat-none = 아직 터널이 없습니다
tailcat-none-line = 다른 컴퓨터에서 TailCat 서버를 시작한 뒤 여기에 서버 주소를 추가하세요.
tailcat-add = 터널 추가
tailcat-gone = 이 터널은 더 이상 존재하지 않습니다.
tailcat-unknown = 백그라운드 프로그램이 TailCat을 쓰기에는 너무 오래되었습니다.

# The state
tailcat-state = 상태
tailcat-state-offline = 지금은 알 수 없음
tailcat-state-stopped = 중지됨
tailcat-state-starting = 연결 중…
tailcat-state-silent = 실행 중이지만 상태를 알리지 않음
tailcat-state-connected = 연결됨
tailcat-state-direct = 직접 연결됨, { $ms } ms
tailcat-state-relay = 릴레이를 통해 연결됨, { $ms } ms
tailcat-state-no-answer = 응답 없음. 서버가 꺼져 있거나 이 키를 모를 수 있습니다
tailcat-state-waiting = 종료됨, 다시 시작하는 중
tailcat-state-ask = 실행 중이 아님, 응답을 기다림
tailcat-state-failed = 실패
tailcat-state-other = 알 수 없는 상태: { $state }
tailcat-start = 시작…
tailcat-stop = 중지
tailcat-give-up = 나중에도 시작하지 않기
tailcat-give-up-line = 아직 켜져 있습니다
tailcat-stop-first = 먼저 중지하세요

# One tunnel
tailcat-here = 이 컴퓨터에서
tailcat-to = 서버의 { $to }(으)로
tailcat-socks = SOCKS5 프록시
tailcat-socks-info = 프록시 주소가 사용자 이름과 비밀번호와 함께 복사됩니다. 호스트가 “server.tailcat”이면 서버 자체입니다. 다른 주소는 출구 노드인 서버가 필요합니다. 이 컴퓨터가 터널을 거치지 않고 그 이름을 조회합니다. UDP는 지원되지 않습니다.
tailcat-server = 서버
tailcat-address = 서버 주소
tailcat-address-info = 주소는 “tc”로 시작합니다. 비밀이므로 절대 표시되지 않습니다. TailSocks는 본인만 읽을 수 있는 파일에 보관합니다.
tailcat-key = 이 클라이언트의 키
tailcat-key-info = 이 공개 키를 서버의 허용된 클라이언트 목록에 추가하세요. 그러면 주소를 가진 다른 사람은 접속할 수 없습니다. 터널마다 자체 키가 있습니다.
tailcat-relay = 릴레이
tailcat-relay-forget = 잊기
tailcat-change = 설정
tailcat-change-do = 변경…
tailcat-remove = 터널 제거
tailcat-remove-do = 제거…

# The form
tailcat-form-title = 터널
tailcat-form-name = 이름
tailcat-form-keep = 비워 두면 이전 값을 유지합니다
tailcat-form-forwards = 포트
tailcat-form-forwards-info = “8080”은 서버의 8080 포트를 여기서 127.0.0.1:8080으로 사용할 수 있게 합니다. “18080:80”은 서버의 80 포트에 여기의 18080 포트를 사용합니다. “3001:192.168.1.5:3001”은 출구 노드인 서버가 필요합니다. 여러 개는 쉼표로 구분하세요. 이 컴퓨터의 모든 프로그램과 모든 사용자가 비밀번호 없이 이 포트를 사용할 수 있습니다. 포트는 저절로 바뀌지 않으며 tailnet의 기기에는 닫혀 있습니다.
tailcat-form-socks = SOCKS5 포트
tailcat-form-socks-info = 선택 사항입니다. 서버를 거치는 127.0.0.1의 프록시입니다. TailSocks는 항상 사용자 이름과 비밀번호를 부여합니다.
tailcat-form-port = SOCKS5 포트는 1에서 65535 사이의 숫자입니다
tailcat-form-no-name = 이름을 입력하세요
tailcat-form-no-address = 서버 주소를 입력하세요
tailcat-form-no-ports = 포트 또는 SOCKS5 포트를 입력하세요
tailcat-form-save-title = 저장해도 시작되지 않습니다
tailcat-form-save = 저장

# Questions
tailcat-ask-start = “{ $name }”을(를) 시작할까요?
tailcat-start-yes = 시작
tailcat-plan-forward = 이 컴퓨터의 { $from }이(가) 서버의 { $to }(으)로 연결됩니다.
tailcat-plan-users = 이 컴퓨터의 모든 프로그램과 모든 사용자가 비밀번호 없이 이 포트를 사용할 수 있습니다.
tailcat-plan-socks = SOCKS5 프록시 { $address }이(가) 서버로 연결됩니다. 서버가 출구 노드라면 프록시는 그 뒤의 모든 것에도 접근합니다. 비밀번호가 필요합니다. 이 컴퓨터가 터널을 거치지 않고 사이트 이름을 조회합니다.
tailcat-plan-outside = 이 트래픽은 모든 계정, 출구 노드, 킬 스위치를 거치지 않습니다.
tailcat-plan-protected = 이 계정들의 킬 스위치가 켜져 있거나 켜져 있는지 알 수 없습니다: { $names }. 킬 스위치는 이 터널을 보호하지 않습니다.
tailcat-plan-site = 릴레이를 아직 알 수 없습니다. TailSocks가 먼저 https://{ $site }에 문의합니다. 해당 사이트는 이 컴퓨터의 실제 주소를 볼 수 있습니다. 그 후에는 릴레이를 알게 됩니다.
tailcat-plan-relay = 릴레이: { $relays }
tailcat-plan-sees = 릴레이는 이 컴퓨터의 실제 주소를 보고 트래픽을 전달할 수 있지만 읽을 수는 없습니다. 직접 연결에서는 상대 컴퓨터도 실제 주소를 봅니다.
tailcat-plan-insecure = TLS가 이 릴레이가 누구인지 확인하지 않으므로 중간에서 누군가 대신할 수 있습니다. 본인의 릴레이일 때만 사용하세요.
tailcat-plan-proxy = 시스템 프록시 { $proxy }은(는) 릴레이와 그 조회에 사용될 수 있지만 직접 연결에는 절대 사용되지 않습니다.
tailcat-ask-remove = 이 터널을 제거할까요?
tailcat-ask-remove-text = 주소, 키, 비밀번호가 이 컴퓨터에서 삭제됩니다. 되돌릴 수 없습니다.
tailcat-remove-yes = 제거

# A server
tailcat-form-kind = 이 컴퓨터는
tailcat-form-client = 클라이언트
tailcat-form-server = 서버
tailcat-form-targets = 공유할 포트
tailcat-form-targets-info = 클라이언트는 이 컴퓨터의 127.0.0.1 TCP 포트 중 이것들에만 접근합니다. 예: “22, 8080”. TailSocks의 프록시와 터널은 공유할 수 없습니다. 클라이언트가 출구 노드를 포함해 사용자의 네트워크에 들어올 수 있기 때문입니다.
tailcat-form-no-targets = 포트를 하나 이상 입력하세요
tailcat-form-access = 접속 허용 대상
tailcat-form-access-info = 키를 지정하면 주소만으로는 충분하지 않습니다. 목록이 비어 있으면 아무도 접속할 수 없으며 서버가 시작되지 않습니다.
tailcat-form-listed = 지정한 키
tailcat-form-anyone = 누구나
tailcat-form-keys = 클라이언트 키
tailcat-form-keys-info = 공개 키는 “nodekey:”로 시작합니다. TailSocks가 각 클라이언트 터널 페이지에 표시합니다. 여러 개는 쉼표로 구분하세요.
tailcat-for-clients = 클라이언트용
tailcat-targets = 공유 포트
tailcat-who = 접속 허용 대상
tailcat-who-listed = 지정한 키를 가진 클라이언트만. 키: { $count }
tailcat-who-anyone = 주소를 가진 누구나
tailcat-own-address = 클라이언트용 주소
tailcat-own-address-info = 주소는 비밀이므로 절대 표시되지 않습니다. 접속해야 하는 사람에게만 주세요. 다른 주소를 만들 때까지 유효합니다.
tailcat-no-address = 아직 주소 없음
tailcat-new-address = 다른 주소
tailcat-create = 만들기…
tailcat-create-yes = 주소 만들기
tailcat-state-no-client = 실행 중, 아직 연결 없음
tailcat-state-serving = 실행 중, 열린 연결: { $count }
tailcat-plan-targets = 인터넷의 다른 컴퓨터가 이 컴퓨터의 이 포트에만 접근하며 그 외에는 접근하지 못합니다: { $targets }
tailcat-ask-create = 주소를 만들까요?
tailcat-ask-create-site = TailSocks가 https://tailcat.dev에 릴레이 목록을 요청한 뒤 각 릴레이에 응답 시간을 문의합니다. 모두 이 컴퓨터의 실제 주소를 볼 수 있습니다. 가장 빠른 릴레이가 이 서버의 릴레이가 됩니다. 일부에는 시스템 프록시가 사용될 수 있습니다.
tailcat-ask-create-old = 서버에 이미 주소가 있으면 그 주소는 작동하지 않게 되며, 지정한 키를 가진 클라이언트도 마찬가지입니다. 서버를 시작할 때까지 아무것도 공유되지 않습니다.
tailcat-ask-anyone = 주소를 가진 누구나 접속하게 할까요?
tailcat-ask-anyone-text = 주소를 얻은 모든 사람이 이 컴퓨터의 이 포트를 사용할 수 있습니다: { $ports }. 다른 사람이 주소를 전달한 사람도 포함됩니다. 다른 주소를 만들 때까지 주소는 유효합니다.
tailcat-anyone-yes = 누구나 접속 허용

# On the other pages
tailcat-waits = TailCat: “{ $name }”이(가) 응답을 기다립니다
tailcat-waits-text = 이 터널이 실행 중이 아닙니다. 허용한 이후 킬 스위치나 릴레이 등이 바뀌었습니다. 지금 시작하면 어떻게 되는지 확인하세요.
tailcat-waits-show = 터널 열기
tailcat-to-udp = UDP, 서버의 { $to }(으)로
tailcat-form-udp-forwards = UDP 포트
tailcat-form-udp-forwards-info = 선택 사항. 위의 포트와 같은 방식으로 쓰되 UDP용입니다. 예: DNS에는 “5353:53”. UDP 포트는 TCP 포트와 같은 번호여도 됩니다. 서버가 공유하는지는 여기서 알 수 없습니다. 공유하지 않으면 아무것도 돌아오지 않습니다.
tailcat-plan-forward-udp = UDP: 이 컴퓨터의 { $from }이(가) 서버의 { $to }(으)로 연결됩니다.
tailcat-form-udp-targets = 공유할 UDP 포트
tailcat-form-udp-targets-info = 선택 사항. 이 컴퓨터의 127.0.0.1 UDP 포트입니다. 예: “53, 51820”. TCP 포트와 같은 규칙이 적용됩니다.
tailcat-udp-targets = 공유 중인 UDP 포트
tailcat-plan-udp-targets = 인터넷의 다른 컴퓨터가 이 컴퓨터의 다음 UDP 포트에 접근할 수 있게 됩니다: { $targets }

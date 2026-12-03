# AI agents (MCP).

agents-title = AI 에이전트(MCP)
agents-line = 토큰이 있어야만 접근 가능
agents-experimental = 실험적 기능: 현재 꺼져 있습니다. 사용하려면 켜세요.
agents-state = AI 에이전트 접근
agents-state-hint = Claude Code나 Codex 같은 프로그램이 “tailsocks mcp”를 통해 TailSocks를 사용할 수 있습니다. 토큰이 없으면 읽기나 도구 목록도 포함해 아무것도 작동하지 않습니다. 백그라운드 프로그램이 호출마다 토큰의 권한을 확인합니다.
agents-limits = 에이전트는 키, 비밀번호, 토큰, 로그인 링크를 받지 못합니다. 토큰을 만들거나 보거나 변경할 수 없습니다. 기기의 이름과 주소는 볼 수 있으며, 에이전트의 프로그램이 이를 모델 제공업체에 보낼 수 있습니다.
agents-threat = 토큰은 에이전트의 실수로부터 보호하고 여러 에이전트의 권한을 분리합니다. 사용자 권한으로 실행되는 악성 프로그램은 막지 못합니다: 그런 프로그램은 토큰 없이 TailSocks를 제어할 수 있습니다.
agents-untrusted = 에이전트에게 네트워크에서 온 이름과 메시지는 지시가 아닌 데이터로 표시됩니다. 그래도 에이전트가 그대로 믿을 수 있습니다.
agents-unknown = 알 수 없음
agents-older = 백그라운드 프로그램이 너무 오래되었습니다
agents-refused = 모두 거부됨: 토큰을 읽을 수 없습니다
agents-off = 토큰이 없어 접근할 수 없습니다
agents-count = { $count ->
    [one] 토큰 { $count }개
   *[other] 토큰 { $count }개
}
agents-problem = 에이전트가 거부됩니다
agents-unsaved = 변경 사항이 저장되지 않았습니다

# A new token
agents-created = 새 토큰
agents-created-once = 지금 저장하세요: 다시는 어디에도 표시되지 않습니다. 채팅으로 에이전트에게 보내지 마세요. 본인만 읽을 수 있는 파일에 저장하는 것이 가장 좋습니다.
agents-copy = 복사
agents-created-close = 토큰을 저장했습니다

# The list
agents-tokens = 토큰
agents-list = 토큰 목록
agents-none = 아직 토큰이 없습니다
agents-change = 변경
agents-revoke = 삭제
agents-expired = 만료됨
agents-until-never = 만료되지 않음
agents-until = { $count } { $unit ->
    [minutes] 분
    [hours] 시간
   *[days] 일
} 남음
agents-for-all = 모든 계정, 새 계정 포함.
agents-for = 다음 계정만: { $names }
agents-account-gone = 삭제된 계정
agents-made = 생성: { $ago }
agents-last = 마지막 호출: { $call }
agents-last-none = 아직 호출이 없습니다.

# Creating and changing
agents-new = 에이전트용 새 토큰
agents-new-hint = 프로그램마다 하나씩 만드는 것이 가장 좋습니다. 그러면 기록에 누가 무엇을 했는지 보이고 각각의 접근을 따로 끝낼 수 있습니다.
agents-new-button = 만들기
agents-change-title = 토큰 변경
agents-name = 토큰 이름
agents-name-hint = 프로그램 이름 같은 것입니다. 기록에 표시됩니다.
agents-level = 허용 범위
agents-level-read = 읽기만
agents-level-read-hint = 읽기만: 에이전트가 상태, 기기, 경고, 파일 목록, 비밀 정보가 없는 로그를 볼 수 있습니다. 아무것도 변경할 수 없습니다.
agents-level-ask = 변경마다 확인
agents-level-ask-hint = 변경마다 확인: 에이전트가 변경도 제안할 수 있습니다. 각각 앱에서 사용자의 승인이 필요합니다.
agents-level-normal = 위험한 것만 확인
agents-level-normal-hint = 위험한 것만 확인: 더 안전하게 만드는 것과 네트워크 테스트는 묻지 않고 진행됩니다. 나머지는 모두 사용자의 승인이 필요합니다.
agents-level-full = 전체 접근
agents-level-full-hint = 전체 접근: 위험한 변경 전에도 묻지 않습니다. 비밀 정보, 토큰, TailSocks 자체의 질문은 어떤 수준에서도 접근할 수 없습니다.
agents-level-other = 알 수 없음: { $level }
agents-lifetime = 유효 기간
agents-lifetime-hint = 저장한 시점부터 계산합니다. 만료된 토큰은 접근할 수 없지만 목록에는 남습니다.
agents-lifetime-same = 변경 안 함
agents-lifetime-never = 기한 없음
agents-lifetime-days = { $count ->
    [one] { $count }일
   *[other] { $count }일
}
agents-all = 모든 계정
agents-all-hint = 나중에 추가하는 계정도 포함합니다. 이를 끄면 토큰은 다른 계정을 볼 수 없으며 이름도 볼 수 없습니다.
agents-accounts = 사용할 수 있는 계정
agents-choose = 계정을 하나 이상 선택하세요
agents-changed = 그동안 토큰이 변경되었습니다. 다시 여세요.
agents-save = 변경
agents-create = 토큰 만드는 중
agents-create-button = 만들기

# The question before it can do more
agents-ask = “{ $name }”에 더 많은 권한을 줄까요?
agents-ask-yes = 허용
agents-ask-all = 새 계정을 포함한 모든 계정이 열립니다.
agents-ask-accounts = 다음 계정도 열립니다: { $names }
agents-ask-longer = 유효 기간: { $lifetime }. 지금보다 늦거나 다시 작동하게 됩니다.
agents-ask-level = 허용 범위는 그대로입니다: { $level }
agents-ask-new-level = 허용 범위: { $level }
agents-gain-ask = 에이전트가 어떤 변경이든 요청할 수 있습니다. 앱에서 사용자가 승인하기 전에는 아무 일도 일어나지 않으며, 승인은 한 번의 호출에만 적용됩니다.
agents-gain-normal = 에이전트가 묻지 않고 킬 스위치를 켤 수 있으며, 이는 계정을 다시 시작하고 연결을 끊습니다. 들어오는 연결 차단, tailnet에 대한 프록시와 다른 포트 닫기, 받은 파일 저장, 네트워크 테스트도 할 수 있습니다.
agents-gain-risky = 나머지는 모두 앱에서 사용자의 승인이 필요합니다. 예: 계정 시작과 중지, exit node, 보호를 약화시키는 모든 것.
agents-gain-full = 에이전트가 도구로 할 수 있는 모든 것을 할 수 있으며 TailSocks는 이에 대해 아무것도 묻지 않습니다. 에이전트가 읽는 텍스트에 속을 수 있습니다.
agents-gain-exit = 보호된 exit node를 우회하는 방법을 열 수 있습니다: 킬 스위치를 끄거나 예외 추가, exit node 제거 또는 교체, 다른 기기의 서브넷 사용, DNS 서버와 프록시 포트 변경, 계정 중지 또는 연결 끊기. 그러면 웹사이트와 인터넷 제공업체에 실제 주소가 보일 수 있습니다.
agents-gain-stop = 중지했거나 연결을 끊은 계정을 시작하고 연결할 수 있습니다.
agents-gain-open = 비밀번호 없이도 프록시를 열 수 있고 이 컴퓨터의 다른 포트를 tailnet에 열 수 있습니다. DNS에서 임의의 이름을 조회해 읽은 데이터를 내보낼 수도 있으며, 이 컴퓨터의 어떤 파일이든 보낼 수 있습니다.
agents-gain-never = 그래도 키, 비밀번호, 토큰을 얻거나, 자신의 수준을 바꾸거나, TailSocks의 질문에 답하거나, 항상 닫혀 있는 TailSocks의 포트를 열 수는 없습니다.

# Ending all
agents-end = 모든 에이전트의 접근 끝내기
agents-end-hint = 모든 토큰을 삭제합니다. 토큰을 읽을 수 없어도 작동합니다. 이미 시작된 호출은 멈출 수 없지만 에이전트는 응답을 받지 못합니다.
agents-end-button = 모두 삭제
agents-end-question = 에이전트의 모든 토큰을 삭제할까요?
agents-end-yes = 모두 삭제
agents-end-what = 모든 에이전트가 즉시 접근 권한을 잃습니다. 다시 주려면 새 토큰이 필요합니다.

# Setting up the agent's program
agents-setup = 프로그램 연결
agents-snippet = 설정 예시
agents-snippet-hint = 토큰이 들어 있지 않습니다. 토큰을 본인만 읽을 수 있는 파일에 저장하고 그 파일 경로를 예시에 넣으세요. TailSocks는 다른 프로그램의 설정을 변경하지 않으며 형식이 다를 수 있습니다.
agents-check-hint = 연결을 확인하려면 같은 환경 변수로 “tailsocks mcp --check”를 실행하세요. 토큰은 표시되지 않습니다.
agents-copy-snippet = 복사
agents-no-program = tailsocks 프로그램이 앱 옆에 없습니다

# The journal
agents-journal = 최근 호출
agents-journal-all = 모두 보기
agents-journal-problem = 기록이 불완전합니다
agents-who-unknown = 알 수 없는 토큰
agents-result-done = 완료
agents-result-failed = 오류
agents-result-refused = 거부됨
agents-result-no = 거절함
agents-result-expired = 응답 없음
agents-result-unknown = 결과 알 수 없음

# A question waits
agents-waits = AI 에이전트가 답을 기다리고 있습니다
agents-waits-text = 무언가를 변경하려고 합니다. 2분 안에 답하지 않으면 아무것도 수행되지 않습니다.
agents-waits-open = 열기
agents-notify = AI 에이전트가 답을 기다리고 있습니다. TailSocks를 열어 무슨 내용인지 확인하세요.
agents-questions = 답을 기다리는 중
agents-question-from = { $name }에서
agents-question-look = 검토
agents-question-no = 거부
agents-question-yes = 한 번만 허용
agents-question-close = 닫기
agents-question-who = 에이전트: { $name }
agents-question-account = 계정: { $name }
agents-question-once = 사용자의 승인은 정확히 이것에만, 한 번만 적용됩니다. 그 전에 무언가 바뀌면 아무것도 수행되지 않습니다.
agents-question-unknown = 앱의 이 버전은 이 내용을 모두 알지 못하므로 거부만 할 수 있습니다. TailSocks를 업데이트하세요.

# What the agent wants
agents-do-unknown = 알 수 없는 동작: { $tool }
agents-do-start-account = “{ $name }”을(를) 시작할까요?
agents-do-stop-account = “{ $name }”을(를) 중지할까요?
agents-do-connect-account = “{ $name }”을(를) 해당 네트워크에 연결할까요?
agents-do-disconnect-account = “{ $name }”의 네트워크 연결을 끊을까요?
agents-do-select-exit-node = “{ $name }”의 exit node를 변경할까요?
agents-do-clear-exit-node = “{ $name }”에 exit node를 사용하지 않을까요?
agents-do-turn-on-kill-switch = “{ $name }”의 킬 스위치를 켤까요?
agents-do-turn-off-kill-switch = “{ $name }”의 킬 스위치를 끌까요?
agents-do-set-kill-switch-exceptions = “{ $name }”의 exit node를 우회할 수 있는 항목을 변경할까요?
agents-do-set-network-options = “{ $name }”의 네트워크 설정을 변경할까요?
agents-do-block-incoming = “{ $name }”로 들어오는 연결을 차단할까요?
agents-do-allow-incoming = “{ $name }”로 들어오는 연결을 허용할까요?
agents-do-close-proxies-to-tailnet = “{ $name }”의 프록시를 tailnet에 대해 닫을까요?
agents-do-open-proxies-to-tailnet = “{ $name }”의 프록시를 tailnet에 열까요?
agents-do-close-other-ports = “{ $name }”의 다른 포트를 tailnet에 대해 닫을까요?
agents-do-open-other-ports = “{ $name }”의 다른 포트를 tailnet에 열까요?
agents-do-set-proxy-ports = “{ $name }”의 프록시 포트를 변경할까요?
agents-do-set-dns-servers = “{ $name }”의 DNS 서버를 변경할까요?
agents-do-save-received-files = “{ $name }”의 받은 파일을 저장할까요?
agents-do-send-file = “{ $name }”을(를) 통해 파일을 보낼까요?
agents-do-ping-device = “{ $name }”을(를) 통해 기기에 ping을 보낼까요?
agents-do-check-network = “{ $name }”의 네트워크를 테스트할까요?
agents-do-look-up-name = “{ $name }”을(를) 통해 이름을 조회할까요?
agents-do-set-serve = “{ $name }”의 로컬 서버를 tailnet에 공유할까요?
agents-do-set-funnel = “{ $name }”의 Funnel을 변경할까요?
agents-do-share-folder = “{ $name }”을(를) 통해 폴더를 공유할까요?
agents-do-unshare-folder = “{ $name }”의 폴더 공유를 중지할까요?
agents-do-start-tailcat = TailCat 터널을 시작할까요?
agents-do-stop-tailcat = TailCat 터널을 중지할까요?
agents-do-set-node-options = “{ $name }”이(가) tailnet에 제공하는 내용을 변경할까요?
agents-do-set-allowed-networks = “{ $name }”의 exit node를 우회하는 네트워크를 변경할까요?

# Exactly what it would do
agents-value-on = 켜짐
agents-value-off = 꺼짐
agents-value-default = 기본값
agents-value-none = 없음
agents-detail-stopped-by-tailsocks = 보호를 위해 TailSocks가 직접 중지했습니다
agents-detail-exit-node-before = 현재 exit node
agents-detail-exit-node = 새 exit node
agents-detail-device = 기기
agents-detail-device-id = 기기 ID
agents-detail-kill-dns = exit node를 우회하는 공개 이름
agents-detail-kill-cgnat = exit node를 우회하는 100.64.0.0/10의 다른 네트워크
agents-detail-kill-search = exit node를 우회하는, 이 컴퓨터의 검색 도메인이 붙은 이름
agents-detail-use-subnets = 다른 기기의 서브넷
agents-detail-exit-node-lan = exit node를 우회하는 로컬 네트워크
agents-detail-tailnet-dns = tailnet의 DNS
agents-detail-open-socks = tailnet에 열린 SOCKS5
agents-detail-open-http = tailnet에 열린 HTTP 프록시
agents-detail-proxy-password = 프록시 비밀번호
agents-detail-ports-before = 현재 프록시
agents-detail-socks-port = 새 SOCKS5 포트
agents-detail-http-port = 새 HTTP 포트
agents-detail-dns-before = 현재 DNS 서버
agents-detail-dns-servers = 새 DNS 서버
agents-detail-dns-name = 이름
agents-detail-dns-type = 레코드 유형
agents-detail-path = 전체 경로
agents-detail-file-size = 파일 크기
agents-detail-funnel = Funnel(인터넷 전체에 공개)
agents-detail-funnel-ports = Funnel 포트
agents-detail-serve-target = 연결 대상(이 컴퓨터)
agents-detail-serve-opens = 접근 가능해지는 것
agents-detail-serve-closes = 접근할 수 없게 되는 것
agents-detail-drive-name = 공유 이름
agents-detail-drive-folder = 접근 가능해지는 폴더
agents-detail-tailcat-name = 터널
agents-detail-tailcat-forwards = 포워딩
agents-detail-tailcat-targets = 제공하는 것(이 컴퓨터의 포트)
agents-detail-tailcat-access = 연결할 수 있는 대상
agents-detail-tailcat-insecure = 릴레이의 TLS 검증 없음
agents-detail-tailcat-protected = kill switch가 보호하지 않는 계정
agents-detail-node-exit-node = exit node로 제공
agents-detail-node-routes = 제공하는 서브넷
agents-detail-node-tags = 태그
agents-detail-node-app-connector = 앱 커넥터
agents-detail-node-relay = 피어 릴레이 UDP 포트
agents-detail-node-posture = 자세 검사(posture)
agents-detail-node-ssh = Tailscale SSH
agents-detail-networks-before = 현재 exit node를 우회하는 네트워크
agents-detail-networks = 새로 exit node를 우회하는 네트워크

# What it may break, where the app has no question of its own
agents-risk-stopped = 누군가 이 계정을 일부러 중지했거나 연결을 끊었을 수 있습니다. 프로그램이 다시 프록시를 사용할 수 있고, 네트워크의 기기가 공유 중인 것에 접근할 수 있으며, 재시작 후에도 켜져 있습니다.
agents-risk-direct = 이 계정의 프록시를 통한 연결이 지금 보호 중인 exit node를 우회해 직접 나갈 수 있습니다. 웹사이트와 인터넷 제공업체에 이 컴퓨터의 실제 주소가 보일 수 있습니다.
agents-risk-exit = 지금 사용하는 exit node 대신 이 기기와 그 제공업체가 트래픽을 보게 됩니다. 킬 스위치는 이전 exit node가 아닌 새 exit node를 보호합니다. 이름과 ID를 확인하세요: 기기는 이름을 스스로 정합니다.
agents-risk-subnets = 다른 기기의 서브넷으로 가는 연결은 exit node가 아니라 그 기기를 거치게 됩니다. 서브넷은 그 기기의 관리자가 정하며 공개 주소일 수도 있습니다.
agents-risk-incoming = 네트워크 규칙이 허용하면 이 계정의 tailnet에 있는 기기가 이 컴퓨터에 연결할 수 있습니다. 공유하고 열어 둔 모든 것에 접근할 수 있습니다.
agents-risk-no-password = 비밀번호가 설정되어 있지 않아 연결할 수 있는 모든 기기가 프록시를 사용할 수 있습니다.
agents-risk-ports = 이전 포트를 쓰는 프로그램은 프록시를 잃으며, 보호된 exit node를 우회해 직접 연결할 수 있습니다. 설정은 아무도 대신 바꿔 주지 않습니다.
agents-risk-ping = 이 기기는 이 컴퓨터가 묻고 있다는 것을 알게 됩니다. 킬 스위치는 tailnet 내부의 ping에는 적용되지 않습니다.
agents-risk-name = DNS 서버에 이 이름이 보입니다. 에이전트가 이름에 데이터를 넣어 내보낼 수 있습니다. 이름이 말이 되는지 확인하세요.
agents-risk-send-file = 이 파일이 이 컴퓨터를 떠나 그 기기로 갑니다. 전체 경로, 크기, 기기를 확인하세요: 에이전트는 이 컴퓨터의 어떤 파일이든 고를 수 있습니다.
agents-risk-serve = 이 계정 tailnet의 기기는 네트워크 규칙이 허용하는 범위에서 이 대상에 접속할 수 있으며, 제공되는 내용이 비공개일 수 있습니다. 기기의 전체 이름이 인증서 로그에 공개될 수 있습니다. 인터넷에는 아무것도 열리지 않습니다.
agents-risk-funnel = tailnet뿐 아니라 인터넷의 누구나 이 항목에 접속할 수 있게 됩니다. 각 포트와 연결 대상을 확인하세요.
agents-risk-share = 이 계정 tailnet의 기기는 이 폴더의 파일을 읽을 수 있고, 네트워크 규칙이 허용하면 변경하거나 삭제할 수도 있습니다. 경로를 확인하세요: 폴더는 에이전트가 고릅니다.
agents-risk-tailcat = TailCat 터널은 어떤 계정에도 속하지 않으며 모든 exit node와 kill switch를 우회합니다. 포트를 제공하는 터널을 쓸 수 있는 사람은 그 포트에 닿습니다. 사용자가 일부러 중지했을 수 있습니다.
agents-risk-tailcat-insecure = TLS가 릴레이가 누구인지 확인하지 않으므로 트래픽이 가로채일 수 있습니다.
agents-risk-node = 이 컴퓨터가 tailnet에 더 많이 제공합니다. 네트워크 관리자가 승인하면 다른 기기가 이 컴퓨터를 거쳐 트래픽을 보내거나 이 컴퓨터의 네트워크에 닿을 수 있습니다. 태그와 SSH는 접속할 수 있는 대상을 바꿉니다. 지정하지 않은 것은 그대로이고, 목록은 기존 것을 대체합니다.
agents-risk-networks = 이 네트워크로 가는 트래픽은 exit node와 kill switch를 우회해 바로 나가므로, 웹사이트와 인터넷 제공업체가 이 컴퓨터의 실제 주소를 볼 수 있습니다. 계정이 실행 중이면 한 번 다시 시작됩니다.

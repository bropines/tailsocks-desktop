# Messages start with "nodes-". They are about details of devices, and the
# suggested exit node.

# Rows and details
nodes-seen = { $count }{ $unit ->
    [minutes] 분
    [hours] 시간
   *[days] 일
} 전에 확인됨
nodes-size = { $amount } { $unit ->
    [b] B
    [kb] kB
    [mb] MB
    [gb] GB
   *[tb] TB
}
nodes-expired = 키 만료됨
nodes-shared-in = 나와 공유됨
nodes-shared-out = 내 기기에만 연결할 수 있음
nodes-way-direct = 직접
nodes-way-relay = 릴레이
nodes-way-peer-relay = 피어 릴레이
nodes-way-idle = 유휴
nodes-way-unknown = 알 수 없음

# Details
nodes-group-way = 연결
nodes-group-addresses = 이름과 주소
nodes-group-owner = 소유자와 접근
nodes-group-system = 기기 정보
nodes-gone = 이 기기는 더 이상 네트워크에 없습니다.
nodes-not-known = 알 수 없음
nodes-name = 전체 이름
nodes-state = 상태
nodes-way = 현재 연결
nodes-received = 받음
nodes-sent = 보냄
nodes-addresses = 주소
nodes-owner = 소유자
nodes-tags = 태그
nodes-shared = 공유
nodes-key = 키
nodes-key-never = 만료되지 않음
nodes-key-over = 기한이 지났음
nodes-key-in = { $count }{ $unit ->
    [minutes] 분
    [hours] 시간
   *[days] 일
} 후 만료
nodes-system = 시스템
nodes-model = 모델
nodes-program = 프로그램
nodes-version = Tailscale 버전
nodes-exit-node = exit node
nodes-exit-node-offered = 제공 중
nodes-id = ID
nodes-way-problem = 현재 연결을 알 수 없습니다: { $reason }
nodes-more-problem = 시스템에 대한 추가 정보를 알 수 없습니다: { $reason }

# Copy as…
nodes-copy-http = HTTP 주소
nodes-copy-https = HTTPS 주소
nodes-copy-ssh-cmd = 명령 프롬프트용 SSH 명령
nodes-copy-ssh-powershell = PowerShell용 SSH 명령
nodes-url-note = 이 계정의 프록시를 사용하는 프로그램에서만 작동합니다: SOCKS5 { $proxy }.
nodes-ssh-note = 이 계정의 프록시를 통해서만 연결합니다. TailSocks가 켜져 있어야 합니다.
nodes-ssh-windows-note = Windows에 포함된 OpenSSH용입니다. 이 계정의 프록시를 통해서만 연결합니다. TailSocks가 켜져 있어야 합니다.
nodes-ssh-missing = 앱 옆에 “tailsocks” 프로그램이 없거나 그 경로를 사용할 수 없어서 다른 명령입니다.

# The suggested exit node
nodes-suggest = 추천 exit node
nodes-suggest-ask = 추천
nodes-suggest-hint = 좋은 exit node를 문의하지만 선택하지는 않습니다.
nodes-suggest-asking = 문의하는 중…
nodes-suggest-long = 평소보다 오래 걸립니다…
nodes-suggest-found = 추천: { $name }
nodes-suggest-nearest = tailscaled는 이유를 알려주지 않습니다. 보통 가장 가까운 릴레이나 가장 가까운 위치의 exit node를 고릅니다. 여러 개가 같으면 그중 아무거나 고릅니다.
nodes-suggest-priority = tailscaled는 이유를 알려주지 않습니다. 이 네트워크에서는 제어 서버의 우선순위에 따라 고릅니다.
nodes-suggest-no-reason = tailscaled는 이유를 알려주지 않습니다.
nodes-suggest-use = 사용
nodes-suggest-selected = { $name }이(가) 이미 선택되어 있습니다
nodes-suggest-changed = { $name }은(는) 더 이상 사용할 수 없습니다
nodes-suggest-none = 서버가 추천하는 것이 없습니다
nodes-suggest-none-info = 제어 서버가 지금 접근할 수 있는 exit node를 추천하지 않습니다. 모든 제어 서버가 exit node를 추천하는 것은 아닙니다. 아래에서 직접 선택할 수 있습니다.
nodes-suggest-not-ready = 아직 측정되지 않았습니다. 몇 초 후에 다시 시도하세요
nodes-suggest-not-ready-info = tailscaled가 아직 연결을 측정하지 않았습니다.
nodes-suggest-unavailable = 이 tailscaled는 exit node를 추천할 수 없습니다
nodes-suggest-unknown = 앱이 응답을 이해하지 못합니다
nodes-suggest-unknown-info = TailSocks를 업데이트하세요.
nodes-suggest-failed = 추천 없음: { $reason }
nodes-suggest-again = 다시 문의

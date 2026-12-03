# Messages start with "speed-".
speed-title = 속도와 기록
speed-line = 현재 트래픽과 연결 상태
speed-tab = 속도
speed-history = 기록

# The speed
speed-rx = 수신
speed-tx = 송신
speed-about = tailscaled가 집계하는, exit node를 포함한 다른 기기와의 암호화된 트래픽입니다. WireGuard 자체 데이터도 포함됩니다. tailnet을 우회하는 트래픽, 킬 스위치가 차단하는 트래픽, 기기로 가는 경로 탐색, UDP·IP·릴레이의 헤더는 포함되지 않습니다.
    직접 그리고 릴레이를 통해 모두 보낸 것은 두 번 집계됩니다. 시스템이 보내지 못한 패킷도 송신으로 집계됩니다. tailscaled의 UDP 포트에 도달하는 것은 무엇이든 수신으로 집계될 수 있습니다. 이 페이지가 열려 있거나 홈 화면의 타일이 보이는 동안에만 측정합니다.
speed-exact = { $seconds }초 평균. 측정 시점 때문에 최대 { $percent }% 정도 차이가 날 수 있습니다.
speed-first = 측정이 두 번 필요합니다
speed-tile = 수신 { $rx }, 송신 { $tx }
speed-tile-time = { $seconds }초 평균
speed-unavailable = 이 tailscaled는 트래픽을 집계하지 않습니다
speed-minute = 최근 1분
speed-graph = 최근 1분. 최대 수신: { $rx }, 최대 송신: { $tx }
speed-missing = 측정하지 않음: { $seconds }초
speed-top = 최고: { $speed }
speed-legend = 채움: 수신. 선: 송신. 빗금: 측정하지 않음.
speed-last-gap = 마지막 공백: { $reason }

speed-gap-missed = 너무 오래 측정하지 못함
speed-gap-failed = 측정에 실패함
speed-gap-connection = 연결이 없었음
speed-gap-layer = 백그라운드 프로그램이 연결되어 있지 않았음
speed-gap-restarted = tailscaled가 다시 시작되었거나 상태가 바뀜
speed-gap-clock = 컴퓨터가 절전 상태였거나 시계가 바뀜
speed-gap-inexact = 응답이 너무 오래 걸려 정확하지 않음
speed-gap-reset = tailscaled가 다시 집계하기 시작함

speed-ways = 최근 1분의 경로
speed-ways-about = 측정한 시간 동안의 수신과 송신 합계입니다. WireGuard의 핸드셰이크와 다른 작은 메시지도 포함됩니다. 띠는 이 경로가 사용된 시점을 보여 줍니다.
speed-way-direct = 직접
speed-way-relay = 릴레이 경유
speed-way-peer = 다른 기기 경유
speed-way-other = 다른 경로
speed-way-unused = 사용 안 함

# The history
speed-hours = { $count }시간
speed-sum = 이 기간 동안
speed-connected = 켜져 있던 시간의 { $percent }% 동안 연결됨
speed-no-breaks = 끊김 없음
speed-breaks = { $count ->
    [one] 끊김 { $count }회
   *[other] 끊김 { $count }회
}
speed-off = 꺼져 있었음
speed-nothing = 아직 관찰한 것이 없습니다
speed-since = 관찰 시작
speed-watched = 처음 본 시점: { $ago }
speed-gaps = 알 수 없음
speed-unwatched = { $count }{ $unit ->
    [minutes] 분
    [hours] 시간
   *[days] 일
} 동안 아무도 관찰하지 않음
speed-history-about = 최근 25시간의 기록이며 변경은 최대 500건입니다. 메모리에만 있으며 백그라운드 프로그램과 함께 새로 시작하거나 시계가 거꾸로 가면 새로 시작합니다. 그 이전 시간, 절전, tailscaled의 소식이 없던 순간에 대해서는 아무것도 알 수 없습니다. 그런 시간은 끊김으로 집계되지 않습니다.
    “또는 그 이전”은 관찰을 시작했을 때 이미 그 상태였다는 뜻입니다. 막대가 높을수록 연결이 좋았습니다. 빗금 친 시간은 관찰하지 않았습니다. 트래픽이 어느 경로를 거쳤는지는 “속도” 탭에서만 측정합니다.
speed-changes = 변경
speed-more = 더 보기
speed-seen = 또는 그 이전
speed-exit = Exit node: { $name }
speed-exit-none = exit node 없음
speed-exit-gone = 사라진 기기

speed-kind-connected = 연결됨
speed-kind-blocked = 킬 스위치가 차단함
speed-kind-trouble = 연결됨, 문제 있음
speed-kind-network = 네트워크 없음
speed-kind-connecting = 연결 중
speed-kind-you = 로그인 또는 승인이 필요했음
speed-kind-disconnected = 연결 해제됨
speed-kind-stopped = 꺼짐
speed-kind-failed = 오류
speed-kind-unknown = 관찰하지 않음

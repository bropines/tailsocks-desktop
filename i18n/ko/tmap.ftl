# Messages start with "tmap-". They are about the map of the tailnet.

tmap-open = Tailnet 지도
tmap-open-line = 연결 방식과 역할별 기기
tmap-title = Tailnet 지도
tmap-info = 이 기기가 가운데에 있습니다. 고리는 각 기기로의 트래픽 경로를 보여 줍니다: 직접, 릴레이 경유, 온라인이지만 경로 미확인, 오프라인.
    표시: 작고 흐린 점은 오프라인, 꽉 찬 회색 점은 경로를 아직 확인하지 않은 온라인, 초록 점은 직접, 고리가 있는 파란 점은 릴레이 경유(포인터를 올리면 릴레이가 보입니다), 강조색 고리가 있는 점은 이 기기입니다. 점 옆의 작은 사각형은 사용 중인 출구 노드, 작은 마름모는 서브넷 라우터입니다.
    직접인지 릴레이 경유인지는 기기로 트래픽이 흐른 뒤에야 알 수 있습니다. “경로 확인”은 ping을 몇 번 보내고, 표시는 tailscaled가 알려 주는 대로 바뀝니다.
    선이 넓을수록 트래픽이 빠릅니다. 속도는 두 응답 사이의 평균입니다. 점선이면 알 수 없는 것으로, 예를 들어 새 WireGuard 핸드셰이크 후에는 바이트가 새로 집계되었을 수 있습니다. 이런 기기도 “지금 트래픽 있음”에 남아 있습니다.
    지도를 끌어서 옮기세요. 휠, Ctrl과 휠, 핀치, 버튼으로 확대/축소합니다. 키보드: 화살표로 이동, 더하기와 빼기로 확대/축소, 0으로 전체 보기.
    “+N”은 자리가 없는 기기입니다. 클릭하여 목록을 보거나 확대하세요.
    목록에는 서브넷 라우터와 그 경로를 포함해 같은 기기가 있습니다.

tmap-view-map = 지도
tmap-view-list = 목록
tmap-view-routes = 경로
tmap-group-route = 경로
tmap-hub-derp = DERP 릴레이 { $name }
tmap-hub-peer = 다른 기기의 릴레이, { $name }
tmap-hub-others = 다른 릴레이 경유
tmap-hub-heard = { $title }, { $count ->
    [one] 기기 { $count }대
   *[other] 기기 { $count }대
}. 릴레이별 기기 목록을 엽니다.
tmap-zoom-in = 확대
tmap-zoom-out = 축소
tmap-zoom-home = 전체 보기

tmap-online-only = 온라인만
tmap-owner-all = 모든 소유자
tmap-owner-mine = 내 기기
tmap-owner-name = 소유자: { $owner }
tmap-tag-all = 모든 태그
tmap-tag-name = 태그: { $tag }
tmap-ring-only = { $ring }만: 모두 표시
tmap-showing = 기기 { $of }대 중 { $count }대 표시
tmap-group-by = 그룹 기준: { $by }
tmap-group-way = 연결
tmap-group-role = 역할
tmap-group-owner = 소유자
tmap-group-system = 시스템
tmap-group-state = 상태
tmap-state-used = 경로가 선택됨
tmap-search = 이름, 주소 또는 시스템
tmap-more = 필터 더 보기
tmap-more-count = 필터: { $count }
tmap-more-path = 경로
tmap-busy = 지금 트래픽 있음
tmap-speed-unknown = 지금은 속도를 알 수 없습니다
tmap-speed-none = 트래픽 없음
tmap-path-relay = DERP 경유
tmap-path-peer = 다른 기기 경유
tmap-os-other = 기타 또는 알 수 없음

tmap-ring-direct = 직접
tmap-ring-relay = 릴레이
tmap-ring-unknown = 온라인, 경로 미확인
tmap-ring-offline = 오프라인
tmap-ring-stale = 알 수 없음
tmap-legend = { $ring }: { $count }
tmap-map-name = 이 기기를 포함해 기기 { $count }대가 있는 Tailnet 지도. { $summary }. 화살표 키로 이동, 더하기와 빼기로 확대/축소, 0으로 전체 보기. 목록에는 같은 기기가 있습니다.

tmap-this = 이 기기
tmap-node-name = { $name }, { $ring }
tmap-group-more = +{ $count }
tmap-group-name = 기기 { $count }대 더, { $ring }. 목록을 엽니다.

tmap-role-routers = 서브넷 라우터
tmap-role-exits = Exit node
tmap-role-others = 다른 기기
tmap-role-router = 서브넷 라우터
tmap-role-exit = exit node
tmap-routes-line = 경로: { $routes }
tmap-routes-unknown = 어떤 기기가 서브넷 라우터인지 지금은 알 수 없어서 별도의 그룹에 넣지 않았습니다.

tmap-expanded = 열림
tmap-collapsed = 닫힘
tmap-group-heard = { $title }, 기기 { $count }대, { $state }

tmap-places-failed = 경로와 위치를 요청할 수 없었습니다: { $reason }
tmap-retry = 다시 시도

tmap-empty = 일치하는 기기가 없습니다
tmap-empty-line = 필터 때문에 남은 기기가 없습니다.
tmap-clear = 필터 지우기

tmap-check = 경로 확인
tmap-check-stop = 중지
tmap-check-progress = 확인 중: { $n } / { $count }
tmap-check-done = 기기 { $count }대 중 { $n }대가 응답했습니다. 표시는 tailscaled의 상태를 따르며 몇 초마다 다시 읽습니다.
tmap-check-blocked = 이 기기에 tailnet의 최신 정보가 있을 때만 경로를 확인할 수 있습니다.
tmap-check-info = tailscaled는 기기에 직접 연결되는지 릴레이를 거치는지를 트래픽이 흐른 뒤에야 압니다. 이 기능은 온라인인 기기에 ping을 몇 개씩 나누어 보냅니다. 그다음 표시는 tailscaled가 알려 주는 내용을 보여 줍니다. 응답하지 않는 기기는 “미확인”으로 남으며, 추측하지 않습니다.
tmap-badge-exit-used = 사용 중인 출구 노드
tmap-card-ips = 주소: { $value }
tmap-card-os = 시스템: { $value }
tmap-card-path = 경로: { $value }
tmap-card-seen = 마지막 접속: { $value }
tmap-card-role = 역할: { $value }
tmap-card-ping-result = Ping: { $value }
tmap-card-copy = IP 복사
tmap-card-ping = Ping
tmap-card-open = 기기 페이지 열기
tmap-card-close = 닫기
tmap-card-empty = 기기를 클릭하면 카드가 표시됩니다.

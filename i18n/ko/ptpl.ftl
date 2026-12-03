# Messages start with "ptpl-". They are about the templates of the policy. Their own texts come from the layer.
ptpl-title = 템플릿
ptpl-intro = 템플릿은 내 텍스트에 추가하기만 합니다. 그런 다음 변경 사항을 점검하고 평소처럼 저장하세요.
ptpl-added = 내 텍스트에 추가되었습니다. 아직 저장되지 않았습니다.
ptpl-back = 모든 템플릿
ptpl-missing = 이 버전의 백그라운드 프로그램에는 이 템플릿이 없습니다
ptpl-unusable = Headscale에서 사용할 수 없는 템플릿: { $count }
ptpl-partial = Headscale은 이 중 일부만 지원합니다
ptpl-partial-line = 빠진 항목 읽기
ptpl-required = 필수
ptpl-optional = 선택
ptpl-add-value = 추가
ptpl-remove = 제거
ptpl-plan = 추가될 내용 표시
ptpl-planning = 계산하는 중…
ptpl-noted = 이미 텍스트에 있음
ptpl-broad = 이 항목은 너무 많은 기기를 가리킵니다: { $names }
ptpl-kept = 이미 있음: { $count }
ptpl-existing = 텍스트에 { $value }이(가) 있음
ptpl-add-info = 내 텍스트만 변경합니다. 아무것도 전송되거나 저장되지 않습니다.
ptpl-add = 내 텍스트에 추가

ptpl-category-access = 접근
ptpl-category-baseline = 기본
ptpl-category-dns = DNS
ptpl-category-exit-nodes = 출구 노드
ptpl-category-funnel = Funnel
ptpl-category-guests = 게스트
ptpl-category-k8s = Kubernetes
ptpl-category-relays = 피어 릴레이
ptpl-category-remote-management = 원격 관리
ptpl-category-ssh = SSH
ptpl-category-subnets = 서브넷
ptpl-category-taildrive = Taildrive

ptpl-problem-missing = 값이 없습니다
ptpl-problem-bad-value = 이 값이 맞지 않습니다
ptpl-problem-self-without-owner = “자기 기기”에는 사람이 필요하며, 태그가 있는 기기에는 소유자가 없습니다
ptpl-problem-not-on-headscale = Headscale에는 없습니다
ptpl-problem-conflict = 이 이름에 이미 다른 주소가 있습니다
ptpl-problem-unwritable = 이 텍스트에 추가할 수 없습니다
ptpl-problem-unreadable = 먼저 텍스트를 수정하세요. 지금은 정책이 아닙니다
ptpl-problem-nothing-to-add = 추가할 것이 없습니다
ptpl-problem-empty = 빈 값
ptpl-problem-not-allowed-here = 여기서는 허용되지 않음
ptpl-problem-undefined = 아직 텍스트에 없음
ptpl-problem-bad-ports = 잘못된 포트
ptpl-problem-needs-one-port = 정확히 하나의 포트가 필요합니다
ptpl-problem-unknown-form = 알 수 없는 종류의 값
ptpl-problem-unknown-autogroup = 알 수 없는 autogroup, 새로운 것일 수 있습니다

ptpl-relay-cannot-relay = 휴대폰과 TV는 릴레이가 될 수 없습니다
ptpl-relay-too-old = Tailscale 1.86 이상이 필요합니다
ptpl-relay-shared = 다른 tailnet의 것입니다

ptpl-here = 이 컴퓨터에서
ptpl-here-tailsocks-remote = 휴대폰과 TV 관리 및 이 컴퓨터용
ptpl-here-tailsocks-remote-info = 관리 대상 기기의 TCP 포트 28115를 엽니다. 해당 기기에서 원격 관리가 켜져 있어야 하며 각각 페어링이 필요합니다. 이 컴퓨터는 설정에서 계정에 대해 켠 경우에만 관리할 수 있습니다.

ptpl-download = 최신 템플릿 다운로드
ptpl-download-info = 클릭할 때만 수행합니다. 템플릿은 { $url }에서 이 프로필 자체의 연결(계정 또는 프록시)을 통해 받습니다. 데이터일 뿐이며 안에 있는 것은 실행되지 않고, 템플릿이 만드는 텍스트는 저장하기 전에 확인하도록 표시됩니다. 다운로드가 실패해도 내장 템플릿은 계속 작동합니다.
ptpl-downloading = 다운로드하는 중…
ptpl-download-failed = 다운로드하지 못함: { $error }
ptpl-download-when = { $ago } 다운로드됨, 사용 중: { $count }
ptpl-download-done = 다운로드됨. 새 항목: { $added }, 내장보다 최신: { $newer }
ptpl-download-not-kept = 프로그램이 끝날 때까지는 작동하지만 저장할 수 없었습니다: { $error }
ptpl-download-skipped = 사용 안 함: { $file }. { $reason }
ptpl-downloaded = 다운로드됨, 버전 { $version }

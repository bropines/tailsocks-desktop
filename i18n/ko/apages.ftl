# The admin console: what waits, the logs and the services of a tailnet
apages-span = { $count } { $unit ->
    [minutes] 분
    [hours] 시간
   *[days] 일
}
apages-read = 읽기

apages-attention = 확인 필요
apages-attention-read = 모두 읽기
apages-attention-line = 기기, 사용자, 키
apages-attention-info = 새로 고치기 전까지 이 페이지는 TailSocks가 이미 읽은 목록만 사용합니다. 15분이 넘은 목록에 대해서는 아무것도 말하지 않습니다. 키와 로그인은 만료 7일 전부터 7일 후까지 표시됩니다.
apages-not-all = 모든 것을 알 수는 없어서 더 많은 항목이 대기 중일 수 있습니다.
apages-nothing = 대기 중인 항목이 없습니다
apages-parts = 근거가 되는 정보
apages-known = 확인됨

admin-part-devices = 기기
admin-part-users = 사용자
admin-part-keys = 키
admin-part-credential = 이 프로필의 토큰 또는 키
admin-part-server-keys = 서버의 API 키

admin-unsure-missing = 아직 읽지 않았습니다
admin-unsure-old = 너무 오래되어 지금 무엇이 대기 중인지 알 수 없습니다
admin-unsure-partial = 이 목록에 누락된 항목이 있습니다
admin-unsure-failed = 지난번에 읽을 수 없었습니다
admin-unsure-approval = 일부 항목은 승인되었는지 알 수 없습니다
admin-unsure-routes = 일부 기기의 경로를 알 수 없습니다
admin-unsure-server = 이 서버는 이 정보를 전부 제공하지 않습니다
admin-unsure-own-key = 이 프로필이 어떤 키를 쓰는지 알 수 없습니다
admin-unsure-expiry = 서버가 키의 만료 시점을 알려주지 않습니다

admin-wait-device-approval = 기기 승인이 필요합니다
admin-wait-user-approval = 사용자 승인이 필요합니다
admin-wait-credential-refused = 서버가 이 프로필의 토큰 또는 키를 거부합니다. 새로 입력하세요
admin-wait-credential-expiry = 이 프로필의 토큰 또는 키
admin-wait-server-key-expiry = 서버의 API 키
admin-wait-device-expiry = 기기의 로그인
admin-wait-key-expiry = 인증 키
admin-wait-lock-error = Tailnet Lock이 이 기기를 차단합니다
admin-wait-copied = 여러 컴퓨터가 이 기기의 키를 사용합니다
admin-wait-routes = 승인을 기다리는 경로
admin-wait-update = 더 새로운 버전이 있습니다

apages-logs = 로그
apages-audit = 변경 사항
apages-flows = 연결
apages-log-period = 기간
apages-log-read = 로그 읽기
apages-log-info = TailSocks는 클릭할 때만 로그를 읽으며 디스크에 저장하지 않습니다. 한 번에 최대 1000개 항목을 최신순으로 표시합니다. 로그를 읽을 수 있는지는 Tailscale의 요금제와 토큰의 권한에 따라 결정됩니다. 연결 로그는 tailnet 설정에서 켜야 합니다. 주소는 호스트와 함께만 표시되며 키와 비밀번호는 숨겨집니다.
apages-log-range = 읽은 범위: { $from }부터 { $until }까지
apages-log-rest = 기간의 일부만 읽었습니다.
apages-log-older = 이전 항목
apages-log-other = 이 로그는 다른 필터로 읽었습니다.
apages-log-actor = 수행자
apages-log-actor-info = 로그인이나 이름의 일부, 또는 ID.
apages-log-target = 변경된 대상
apages-log-target-info = 이름이나 ID의 일부.
apages-log-event = 이벤트
apages-log-event-info = 예: NODE.UPDATE 또는 NODE.UPDATE.MACHINE_NAME.
apages-log-time = 시간
apages-log-property = 속성
apages-log-origin = 발생 위치
apages-log-details = 자세히
apages-log-changes = 변경된 내용
apages-audit-empty = 이 기간에 변경 사항이 없습니다
apages-flows-empty = 이 기간에 연결이 없습니다
apages-flows-none = 항목이 없지만 트래픽이 없었다는 뜻은 아닙니다.
apages-flows-off = Tailscale의 연결 로그가 지금 꺼져 있습니다. 항목은 켜져 있던 때의 것입니다.
apages-flows-unknown = TailSocks는 Tailscale의 연결 로그가 켜져 있는지 알 수 없습니다.
apages-flow-from = 출발
apages-flow-to = 도착
apages-flow-device = 기기
apages-flow-kind = 경로
apages-flow-protocol = 프로토콜
apages-flow-traffic = 보냄 및 받음

admin-flow-virtual = tailnet 내부
admin-flow-subnet = 서브넷 라우터
admin-flow-exit = exit node
admin-flow-physical = 암호화된 패킷

admin-action-login = 로그인함
admin-action-logout = 로그아웃함
admin-action-create = 생성함
admin-action-update = 변경함
admin-action-delete = 삭제함
admin-action-cancel = 취소함
admin-action-revoke = 무효화함
admin-action-approve = 승인함
admin-action-suspend = 일시 중단함
admin-action-restore = 복원함
admin-action-enable = 켬
admin-action-disable = 끔
admin-action-accept = 수락함
admin-action-expired = 만료됨
admin-action-verify = 확인함
admin-action-invite = 초대함
admin-action-join = 참여함
admin-action-leave = 나감
admin-action-resend = 다시 보냄

admin-target-tailnet = Tailnet
admin-target-user = 사용자
admin-target-group = 그룹
admin-target-node = 기기
admin-target-api-key = 키
admin-target-invite = 초대
admin-target-share = 공유된 기기
admin-target-billing = 결제
admin-target-admin-console = 관리 콘솔
admin-target-webhook-endpoint = Webhook
admin-target-failed-request = 실패한 요청

admin-actor-user = 사용자
admin-actor-node = 기기
admin-actor-oauth-client = OAuth 클라이언트
admin-actor-automated-worker = 자동
admin-actor-logstream = 로그 스트림
admin-actor-scim = SCIM

admin-origin-admin-console = 관리 콘솔
admin-origin-config-api = API
admin-origin-control = 제어 서버
admin-origin-identity-provider = ID 공급자
admin-origin-node = 기기
admin-origin-support-request = 지원 요청

admin-property-acl = 접근 정책
admin-property-acl-tags = 태그
admin-property-address = 주소
admin-property-allowed-ips = 경로
admin-property-auto-approved-routes = 자동 승인된 경로
admin-property-attributes = 속성
admin-property-dns-config = DNS
admin-property-email = 이메일
admin-property-exit-node = exit node
admin-property-feature = 기능
admin-property-file-sharing = Taildrop
admin-property-https = HTTPS
admin-property-key-expiry = 키 만료
admin-property-key-expiry-time = 키 만료
admin-property-magic-dns = MagicDNS
admin-property-machine-approval-needed = 기기 승인
admin-property-machine-auth-needed = 기기 승인
admin-property-user-approval-required = 사용자 승인
admin-property-machine-name = 이름
admin-property-max-key-duration = 키 유효 기간
admin-property-network-flow-logging = 연결 로그
admin-property-node-share = 공유된 기기
admin-property-tailnet-invite = 초대
admin-property-posture-integration = 기기 점검
admin-property-user-role = 역할
admin-property-subscribed-events = Webhook 이벤트
admin-property-secret = 시크릿
admin-property-tka = Tailnet Lock

apages-users-all = 전체
apages-ipv4 = IPv4 주소
apages-ipv4-info = 100.64.0.0/10에서 다른 것이 쓰지 않는 주소 하나입니다. Tailscale이 일부는 자체적으로 보유합니다.
apages-reset-name = 이름 초기화
apages-reset-name-info = 그러면 기기 이름이 다시 자체 호스트 이름을 따릅니다.
admin-do-device-ipv4 = 기기의 IPv4 주소 변경
admin-do-device-reset-name = 기기 이름 초기화
admin-effect-device-ipv4 = 이 기기로의 연결이 끊어집니다. 다른 기기는 새 주소로만 접근할 수 있고, 접근 정책에서 이전 주소를 쓰는 규칙은 더 이상 적용되지 않습니다. 일부 프로그램은 한동안 이전 주소를 계속 쓸 수 있습니다.
admin-effect-device-reset-name = 기기가 호스트 이름으로 만든 이름을 다시 갖게 됩니다. 이미 다른 기기가 그 이름을 쓰고 있으면 Tailscale이 숫자를 붙입니다. 이전 이름을 쓰는 링크와 설정은 작동하지 않게 됩니다.

apages-services = Services
apages-svc-width = tcp:60000-65535 +99
apages-svc-new = 새 service
apages-svc-new-info = service는 tailnet에서 자체 이름과 주소를 가지며 하나 이상의 기기가 제공할 수 있습니다. 접근 정책이 누가 접근할 수 있는지 결정합니다. 이 컴퓨터에서 제공하려면 공유된 service 페이지를 사용하세요.
apages-svc-name = 이름
apages-svc-name-info = 영문 소문자, 숫자, -. "web"은 "svc:web"이 됩니다.
apages-svc-ports = 포트
apages-svc-ports-info = 쉼표로 구분하세요. 예: 443 또는 tcp:8000-8010. do-not-validate를 쓰면 기기가 어떤 포트든 제공할 수 있습니다.
apages-svc-tags-info = 쉼표로 구분하세요. 접근 정책의 규칙이 이 태그를 사용할 수 있습니다.
apages-svc-display = 표시 이름
apages-svc-display-info = 최대 64자. 비워 둘 수 있습니다.
apages-svc-comment = 설명
apages-svc-comment-info = 최대 200자. 비워 둘 수 있습니다.
apages-svc-ip = IPv4 주소
apages-svc-ip-info = 비워 두면 Tailscale이 선택합니다. 나중에 여기서 변경할 수 없습니다.
apages-svc-ips = 주소
apages-svc-hosts = service를 제공하는 기기
apages-svc-no-hosts = 이 service를 제공하는 기기가 없습니다.
apages-svc-approved = 승인됨
apages-svc-approve = 승인
apages-svc-unapprove = 승인 해제
apages-svc-rename = service 이름
apages-svc-rename-info = 이전 이름은 모든 사용자에게 즉시 작동하지 않게 됩니다.
apages-svc-delete = service 삭제
apages-svc-delete-info = 더 이상 아무도 접근할 수 없습니다.

admin-do-service-create = service 만들기
admin-do-service-edit = service 변경
admin-do-service-rename = service 이름 변경
admin-do-service-delete = service 삭제
admin-do-service-approve = service에 기기 승인
admin-do-service-unapprove = service에 대한 기기의 승인 해제

admin-effect-service-create = service는 tailnet에서 자체 이름과 주소를 갖게 됩니다. 기기가 제공하기 시작하면 접근 정책이 누가 접근할 수 있는지 결정합니다.
admin-effect-service-edit = 이를 제공하는 모든 기기에 적용됩니다. 포트가 바뀌면 해당 기기들이 새 포트를 제공해야 합니다. 태그를 쓰는 접근 정책의 규칙이 다르게 적용될 수 있습니다.
admin-effect-service-rename = 이전 이름은 모든 사용자에게 즉시 작동하지 않게 됩니다. 이를 제공하는 기기와 이전 이름을 쓰는 접근 정책의 규칙도 변경해야 합니다.
admin-effect-service-delete = 이름과 주소가 모든 사용자에게 작동하지 않게 됩니다. 되돌릴 수 없으며 새 service는 다른 주소를 받을 수 있습니다.
admin-effect-service-approve = 그러면 이 기기가 service에 접근할 수 있는 모든 사람의 트래픽을 받을 수 있습니다.
admin-effect-service-unapprove = 이 기기는 더 이상 service의 트래픽을 받지 않습니다.

admin-warn-any-port = 기기가 나열된 포트뿐 아니라 어떤 포트든 제공할 수 있습니다.
admin-warn-hosts = 승인되었거나 승인되었을 수 있는 기기: { $count }
admin-warn-hosts-unsure = 어떤 기기가 제공하는지 알 수 없습니다.
admin-warn-last-host = 승인된 유일한 기기입니다. 아무도 service를 사용할 수 없게 됩니다.

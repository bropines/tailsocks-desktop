# Managing this computer from a phone. "Tailnet" is the account's network.

managed-title = 이 컴퓨터 관리
managed-line = 페어링된 기기에서
managed-on = 페어링된 기기가 이 컴퓨터를 관리하도록 허용
managed-on-hint = 코드로 페어링한 이 계정의 tailnet 기기가 여기서 이 계정을 관리할 수 있습니다. 계정마다 직접 켜기 전까지는 꺼져 있습니다.
managed-older = 백그라운드 프로그램이 너무 오래되어 사용할 수 없습니다
managed-from = { $count ->
    [one] { $count }개 기기에서 관리할 수 있음
   *[other] { $count }개 기기에서 관리할 수 있음
}

# States
managed-state-unknown = 알 수 없음
managed-state-off = 꺼짐
managed-state-off-unsaved = 꺼짐, 하지만 다시 시작하면 돌아올 수 있음
managed-state-unsaved = 꺼짐, 하지만 페어링이 저장되지 않음
managed-state-no-incoming = 켜짐, 하지만 들어오는 연결이 차단됨
managed-state-open = tailnet에 열림: 포트 28115
managed-state-waiting = 켜짐, 계정이 실행될 때까지 대기 중
managed-state-starting = 켜는 중
managed-state-failed = 켜져 있지만 작동하지 않음
managed-turning-on = 확인하고 켜는 중…
managed-needs-account = 먼저 계정을 연결하세요
managed-problem = 관리: 무엇이 잘못되었나
managed-unsaved = 페어링이 저장되지 않았습니다
managed-unsaved-hint = 다시 시도합니다. 그때까지는 제거한 기기가 TailSocks를 다시 시작한 뒤 다시 들어올 수 있습니다.
managed-unreachable = 어떤 기기도 접근할 수 없습니다
managed-off = 끄기
managed-off-hint = 켜는 중에도 작동합니다. 이전에 기록할 수 없었다면 다시 시도합니다.
managed-off-button = 끄기

# The question before it is on
managed-on-question = 페어링된 기기가 “{ $name }”을(를) 관리하도록 허용할까요?
managed-on-who = 이 계정의 tailnet 규칙이 허용하는 모든 기기가 이 컴퓨터의 포트 28115에 접근할 수 있게 됩니다. 페어링 코드가 표시되는 동안에는 코드를 입력해 볼 수도 있습니다.
managed-on-again = { $count ->
    [one] 이전에 페어링한 기기 { $count }개가 아직 남아 있습니다. 즉시 이 컴퓨터를 다시 관리할 수 있습니다.
   *[other] 이전에 페어링한 기기 { $count }개가 아직 남아 있습니다. 즉시 이 컴퓨터를 다시 관리할 수 있습니다.
}
managed-on-port = 켜져 있는 동안에는 tailnet이 이곳의 포트 28115로 다른 프로그램에 접근할 수 없습니다.
managed-on-tun = 프록시 모드에서만 사용합니다. TUN 모드에서는 아무것도 하지 않고 아무것도 열지 않습니다.
managed-on-yes = 켜기
managed-unknown-rights = 페어링된 기기가 할 수 있는 일을 아직 알 수 없습니다. 잠시 기다려 주세요.
managed-rights-owner = 내 기기는 소유자가 됩니다. 소유자는 다음을 할 수 있습니다: { $all }.
managed-rights-guest = 다른 사람의 기기와 태그가 있는 기기는 손님이 됩니다. 손님은 다음을 할 수 있습니다: { $all }.
managed-can-status = 이 계정의 상태, exit node, 경고, 그리고 이 컴퓨터의 이름, 시스템, 버전 보기
managed-can-unpair = 자신의 페어링 끝내기
managed-can-identify = 여기에 자신의 이름 표시하기
managed-can-exit-nodes = 이 계정이 사용할 수 있는 exit node 보기
managed-can-exit-node-set = 이 계정의 exit node를 선택하여 트래픽이 그 기기를 거치게 하기
managed-can-exit-node-clear = 킬 스위치가 확실히 꺼져 있을 때 exit node 끄기. 그러면 이 계정의 트래픽이 직접 나갑니다
managed-can-settings = 이 계정의 DNS, 서브넷, 로컬 네트워크 설정과 이 컴퓨터가 tailnet에 제공하는 것 보기
managed-can-settings-accept-dns = tailnet의 DNS 켜기/끄기
managed-can-settings-accept-routes = 다른 기기의 서브넷 켜기/끄기
managed-can-settings-exit-node-lan-access-off = exit node 옆의 로컬 네트워크 접근 끄기
managed-can-settings-advertise-exit-node-off = 이 컴퓨터를 exit node로 제공하는 것 중단
managed-can-settings-advertise-routes-off = 서브넷 제공 중단
managed-can-settings-full-control-off = 전체 제어 끄기
managed-can-settings-advertise-exit-node = 다른 기기가 이 컴퓨터의 인터넷 연결을 쓸 수 있도록 exit node로 제공하기
managed-can-settings-advertise-routes = 다른 기기가 이 컴퓨터 네트워크의 기기에 접근할 수 있도록 서브넷 제공하기
managed-can-action-reconnect-relays = 릴레이에 다시 연결
managed-can-confirm = 자신의 변경 확인하기
managed-changes-undone = 기기의 연결을 끊을 수 있거나 무언가를 여는 변경은 같은 기기가 확인하지 않으면 60초 후에 취소됩니다. 여기서 직접 바꾼 것은 절대 취소되지 않습니다. 킬 스위치가 켜져 있으면 기기는 다른 exit node를 선택할 수는 있지만 끌 수 없고, tailnet의 DNS를 바꾸거나 서브넷을 켤 수도 없습니다. 백그라운드 프로그램이 실행 중이 아니면 아무것도 취소되지 않습니다.
managed-rights-paired = 이미 페어링된 기기에도 적용됩니다.

# What they may do
managed-access = 페어링된 기기가 할 수 있는 일
managed-more = 이 버전은 더 많은 일을 할 수 있습니다
managed-more-line = 페어링된 기기는 아직 할 수 없습니다
managed-more-hint = 업데이트가 페어링된 기기에 저절로 더 많은 권한을 주는 일은 없습니다. 새로운 내용을 보고 허용할 수 있습니다.
managed-more-button = 보기…
managed-agree-question = “{ $name }”의 페어링된 기기에 더 많은 권한을 허용할까요?
managed-agree-yes = 허용
managed-guests = 손님이 exit node를 선택할 수 있음
managed-guests-hint = 손님은 다른 사람의 기기와 태그가 있는 기기입니다. 끄면 손님이 진행 중인 변경은 취소됩니다.
managed-guests-question = 손님이 “{ $name }”의 exit node를 선택하도록 허용할까요?
managed-guests-opens = 그러면 손님이 이 계정의 트래픽을 계정이 쓸 수 있는 어떤 exit node로든, 손님 자신의 기기로도 보낼 수 있습니다. 그 기기는 트래픽이 어디로 가는지 볼 수 있고, 암호화되지 않은 내용을 읽고 바꿀 수 있습니다. 킬 스위치가 켜져 있어도 마찬가지입니다.
managed-guests-yes = 손님에게 허용
managed-full = 소유자에게 전체 제어 허용
managed-full-hint = 소유자는 이 컴퓨터와 그 네트워크도 exit node로 제공할 수 있습니다. 여기서만 켤 수 있습니다. 페어링된 소유자가 끌 수 있으며, 그러면 이 권한이 필요했던 진행 중인 변경은 취소됩니다.
managed-full-question = “{ $name }”의 전체 제어를 소유자에게 줄까요?
managed-full-opens = 그러면 소유자의 기기가 다른 기기에 이 컴퓨터의 주소로 인터넷 연결을 쓰게 하거나, 로컬 네트워크의 기기에 접근하게 할 수 있습니다. tailnet이 승인하면 작동하며, 자동으로 승인될 수도 있습니다. 도난당한 휴대폰도 같은 일을 할 수 있습니다. 손님에게는 추가 권한이 없습니다.
managed-full-yes = 전체 제어 허용

# An open change
managed-change = 기기의 변경
managed-change-open = 아직 확인되지 않음
managed-change-hint = 같은 기기가 제때 확인하지 않으면 취소됩니다. 지금 직접 결정할 수도 있습니다. 같은 설정을 직접 바꾸면 그대로 유지됩니다. 이전 값이 이제 덜 안전할 수 있다면 저절로 취소되지 않으며 직접 결정합니다.
managed-change-left = { $seconds }초 후 취소됨
managed-change-undoing = 취소하는 중
managed-change-waits = 계정이 실행되고 연결될 때까지 대기 중
managed-change-again = 다시 시도합니다
managed-change-failed = 취소할 수 없었습니다
managed-change-failed-hint = 그래서 지금은 그대로 유지됩니다. 유지하거나 직접 설정을 바꿀 수 있습니다.
managed-change-undo = 지금 취소
managed-change-keep = 유지
managed-change-lost = 변경 기록이 올바르지 않습니다
managed-change-lost-hint = 기기의 변경이 취소되지 않았거나, 이미 끝났는데 취소되었을 수 있습니다. exit node와 다른 설정을 확인하세요. 확인할 때까지 기기는 아무것도 바꿀 수 없습니다.
managed-change-checked = 확인했습니다
managed-key-exit-node = exit node
managed-key-accept-dns = tailnet의 DNS
managed-key-accept-routes = 다른 기기의 서브넷
managed-key-exit-node-lan-access = exit node 옆의 로컬 네트워크
managed-key-advertise-exit-node = exit node로 제공
managed-key-advertise-routes = 제공하는 서브넷
managed-key-full-control = 전체 제어
managed-action-reconnect-relays = 릴레이에 다시 연결
managed-value-none = 없음
managed-none-exit = exit node 없음
managed-value-on = 켜짐
managed-value-off = 꺼짐
managed-value-auto = 자동 선택

# Pairing
managed-pair = 기기 페어링
managed-pair-hint = 다른 기기의 TailSocks용 코드를 표시합니다. 그 기기에서 이 컴퓨터를 열고 코드를 입력하거나 스캔하세요.
managed-pair-button = 코드 표시…
managed-pair-not-open = 먼저 열어야 합니다
managed-code-question = “{ $name }”의 페어링 코드를 표시할까요?
managed-code-who = 10분 동안 tailnet 규칙이 허용하는 모든 기기가 코드를 입력해 볼 수 있습니다. 잘못된 코드가 모두 5번이 되면 끝납니다. 올바른 코드를 입력한 첫 번째 기기가 페어링됩니다.
managed-code-class = 그러니 다른 사람에게는 보여 주지 마세요. 소유자는 직접 제거할 때까지, 손님은 24시간 동안 페어링 상태로 남습니다. 이 페이지를 떠나면 코드가 끝납니다.
managed-code-yes = 코드 표시
managed-code-enter = 다른 기기의 TailSocks에서 입력하거나 스캔하세요
managed-code-left = { $time} 후 종료
managed-code-wrong = { $name }이(가) 잘못된 코드를 입력했습니다. 남은 횟수: { $count }
managed-code-hide = 코드 종료
managed-code-no-qr = 이 컴퓨터의 이름이 너무 길어 QR 코드로 만들 수 없습니다. 숫자를 입력하세요.
managed-last-code = 마지막 코드
managed-ended-paired = 페어링됨: { $name }({ $class })
managed-ended-locked = 잘못된 코드가 너무 많아 종료됨, 마지막은 { $name }에서
managed-ended-expired = 시간이 끝났습니다
managed-ended-other = 종료되었으며 이유는 알 수 없습니다

# Devices
managed-devices = 페어링된 기기
managed-paired = 페어링
managed-none = 페어링된 기기 없음
managed-until-removed = 제거할 때까지
managed-left = { $count }{ $unit ->
    [minutes] 분
    [hours] 시간
   *[days] 일
} 동안
managed-paired-at = 페어링: { $ago }
managed-used-at = 마지막 요청: { $ago }
managed-remove = 제거

# What has happened
managed-seen = 확인했습니다
managed-journal = 기록
managed-journal-all = 모두 표시
managed-event-paired = 페어링됨
managed-event-pair-failed = 잘못된 코드
managed-event-pair-locked = 잘못된 코드가 너무 많아 코드가 종료됨
managed-event-unpaired = 페어링을 끝냈습니다
managed-event-revoked = 여기서 제거됨
managed-event-revoked-all = 모든 페어링이 여기서 삭제됨
managed-event-expired = 시간이 끝났습니다
managed-event-reset = 페어링이 삭제되었습니다
managed-event-identify = 여기에 표시해 달라고 요청함
managed-event-denied = 거부됨
managed-event-exit-node = 선택함
managed-event-setting = 변경함
managed-event-action = 이 작업을 수행함
managed-event-unsure = 작동하지 않았을 수 있습니다
managed-event-confirmed = 자신의 변경을 확인함
managed-event-kept = 변경이 여기서 유지됨
managed-event-taken = 여기서 바뀌었으므로 변경이 취소되지 않음
managed-event-gone = 로그인과 함께 변경이 사라짐
managed-event-reverted = 변경이 취소되었습니다
managed-event-not-reverted = 변경을 취소할 수 없었습니다
managed-why-not-confirmed = 확인되지 않음
managed-why-restarted = 백그라운드 프로그램이 다시 시작됨
managed-why-turned-off = 꺼졌거나 로그인이 바뀜
managed-why-pairing-ended = 페어링이 끝남
managed-why-right-ended = 더 이상 할 수 없음
managed-why-undone-here = 여기서 취소됨
managed-why-other-value = 기기가 요청한 것과 다른 값이 설정됨
managed-why-op-not-agreed = 아직 허용하지 않았습니다
managed-why-op-guest-exit-off = 손님은 exit node를 선택할 수 없습니다
managed-why-op-old-version = 해당 TailSocks가 변경을 확인할 수 없습니다
managed-why-op-needs-full = 전체 제어가 꺼져 있습니다
managed-why-setting-unknown = 기기가 바꿀 수 있는 설정이 아닙니다
managed-why-setting-only-at-device = 여기서만 가능합니다
managed-why-action-unknown = 컴퓨터는 기기를 위해 이 작업을 하지 않습니다
managed-why-kill-switch = 킬 스위치가 켜져 있거나 알 수 없습니다
managed-why-wrong-token = 잘못된 키
managed-why-user-changed = 이제 다른 사람의 것입니다
managed-why-class-lost = 더 이상 소유자의 기기가 아닙니다
managed-why-op-never = 절대 불가능합니다
managed-why-op-not-allowed = 할 수 없습니다
managed-why-unreadable = 파일이 손상되었습니다
managed-why-not-writable = 파일에 쓸 수 없습니다
managed-why-missing = 파일이 없어서 관리가 꺼져 있습니다
managed-why-another-node = 이 컴퓨터가 다른 기기로 로그인했습니다
managed-why-logged-out = 계정이 로그아웃되었습니다

# End all
managed-end = 모든 원격 관리 종료
managed-end-hint = 모든 계정에 적용됩니다. 끄고, 모든 연결을 끊고, 코드와 페어링을 삭제합니다. 저장할 수 없어도 작동하지만, 그 경우 오류로 알려 드립니다.
managed-end-button = 모두 종료…
managed-end-question = 모든 원격 관리를 종료할까요?
managed-end-all = 모든 계정에서 한꺼번에 꺼집니다. 모든 계정의 코드와 페어링이 삭제됩니다.
managed-end-again = 이 컴퓨터를 다시 관리하려면 켜고 각 기기를 새로 페어링해야 합니다.
managed-end-yes = 모두 종료

# In "What is reachable"
managed-fact = 이 컴퓨터 관리
managed-fact-hint = 켜져 있는 동안 tailnet 규칙이 허용하는 기기가 포트 28115에 접근할 수 있습니다. 페어링된 기기만 무언가를 할 수 있으며, 해당 페이지에 적힌 것만 할 수 있습니다.
managed-port = 관리가 켜져 있는 동안 포트 28115 닫기
managed-port-hint = 끄면 이 포트에는 일반 tailnet 접근 규칙이 적용됩니다. 관리가 멈추면 이 컴퓨터의 다른 사용자가 페어링된 기기의 토큰을 받을 수 있습니다.

# 게스트에게 일정 시간 소유자 권한 (F115)
managed-can-elevate-request = 일정 시간 소유자 권한 요청하기. 결정은 사용자가 하고, 본인인지는 시스템이 확인합니다
managed-elevate = 소유자 권한 요청
managed-elevate-for = { $count }{ $unit ->
    [minutes] 분
    [hours] 시간
   *[days] 일
} 동안 소유자 권한을 요청합니다
managed-elevate-until-pairing = 페어링이 끝날 때까지 소유자 권한을 요청합니다(최대 24시간)
managed-elevate-hint = 권한이 유지되는 동안 이 기기는 소유자가 할 수 있는 일을 할 수 있지만, 소유자에게 허용한 범위를 넘지 않습니다. 시스템이 확인을 요청합니다(Touch ID, Windows Hello 또는 이 컴퓨터의 비밀번호). 권한은 시간이 끝나거나, 사용자가 끝내거나, 페어링이 끝나거나, TailSocks를 다시 시작하면 저절로 끝납니다.
managed-elevate-allow = 허용…
managed-elevate-refuse = 거부
managed-elevated = 일정 시간 소유자 권한
managed-elevated-left = { $count }{ $unit ->
    [minutes] 분
    [hours] 시간
   *[days] 일
} 남음
managed-elevated-end = 지금 끝내기
managed-event-elevate-asked = 소유자 권한을 요청합니다
managed-event-elevated = 소유자 권한을 받았습니다
managed-event-elevate-refused = 소유자 권한 요청을 거부했습니다
managed-event-elevate-ended = 소유자 권한이 끝났습니다
managed-why-time = 시간이 끝났습니다
managed-why-user = 사용자가 결정했습니다
managed-why-pairing = 페어링이 끝났습니다
managed-why-off = 관리가 꺼졌습니다
managed-why-cancelled = 확인이 취소되었습니다
managed-why-failed = 시스템이 본인을 확인하지 않았습니다
managed-reason-protected = 킬 스위치가 켜져 있거나 상태를 알 수 없어 되돌리면 exit node를 우회할 수 있습니다.
managed-reason-exit_changed = exit node가 바뀌었을 수 있습니다. 변경을 유지하거나 설정을 직접 선택하세요.
managed-reason-around_changed = 이전 exit node 사용 이후 로컬 네트워크, 서브넷 또는 DNS가 바뀌었을 수 있습니다. 변경을 유지하거나 exit node를 직접 선택하세요.
managed-reason-protection_changed = 킬 스위치 설정이 바뀌어 이전 값의 보호가 약해질 수 있습니다. 변경을 유지하거나 설정을 직접 선택하세요.
managed-reason-incoming = 이전에 들어오는 연결이 차단됐을 수 있는 제공 항목에 이제 접근할 수 있습니다. 변경을 유지하거나 제공할 항목을 직접 선택하세요.
managed-reason-connector = 이 컴퓨터가 이전과 같은 app connector인지 알 수 없습니다. 제공 중인 주소를 확인하고 변경을 유지하세요.
managed-reason-still_offered = 기기가 추가한 주소가 아직 제공 중입니다. 확인한 후 변경을 유지하세요.
managed-reason-not_asked = 설정이 이전 값도 요청한 값도 아니며 누가 설정했는지 알 수 없습니다. 확인한 후 변경을 유지하세요.
managed-reason-other_id = 같은 기기로 로그인한 상태인지 알 수 없습니다. 변경을 유지하거나 설정을 직접 선택하세요.
managed-reason-not_known = 기기의 식별 정보를 아직 알 수 없습니다. 계정이 연결되면 변경을 되돌립니다.
managed-reason-other_profile = 다른 프로필을 사용 중입니다. 이전 프로필로 돌아오면 변경을 되돌립니다.
managed-reason-gone = 로그인이 사라져 되돌릴 항목이 없습니다.
managed-reason-unchecked = 되돌리기를 기록하던 중이었으나 무엇을 어느 로그인에 변경했는지 확인할 수 없습니다. 설정을 확인하세요.
managed-reason-whose = 이전 값이 설정돼 있지만 누가 설정했는지 알 수 없습니다. 아무것도 변경하지 않았습니다.
managed-reason-whose_ip = 이전 exit node는 IP로 선택했으며 현재 ID와 같은지 알 수 없습니다. 확인하세요.
managed-reason-keep_unknown = 되돌리기 기록 후 현재 값을 확인할 수 없습니다. 그래도 끝내려면 유지를 다시 선택하세요.
managed-reason-keep_value = 현재 값은 기기가 요청한 값이 아닙니다. 아래 값을 확인하고 유지하려면 유지를 다시 선택하세요.

# Messages start with "lock-". They are about Tailnet Lock.

lock-title = Tailnet Lock
lock-line = 기기의 서명
lock-state = 서명 확인
lock-state-hint = Tailnet Lock을 쓰면 신뢰하는 키를 가진 기기가 서명한 기기만 다른 기기에 연결할 수 있습니다. 제어 서버만으로는 기기를 추가할 수 없습니다. 이 기기가 아는 내용입니다.
lock-again = 다시 확인
lock-connect = 계정이 연결되어 있을 때만 알 수 있습니다
lock-on = 켜짐
lock-off = 이 기기에서는 꺼짐
lock-off-hint = 이 기기는 서명을 확인하지 않습니다. tailnet에서 잠금이 켜져 있지만 데이터를 불러오지 못한 경우에도 tailscaled가 이렇게 알립니다.
lock-unavailable = 이 서버에서는 제공하지 않음
lock-unavailable-hint = 제어 서버가 이 기기에 Tailnet Lock을 제공하지 않으므로 서명을 확인하지 않습니다. Headscale에는 잠금이 없습니다. Tailscale은 요금제에 따라 다릅니다.
lock-unclear = 앱이 응답을 이해하지 못합니다

# This device
lock-device = 이 기기
lock-self = 서명
lock-can-sign = 서명됨, 다른 기기에 서명 가능
lock-is-signed = 서명됨
lock-locked-out = 서명되지 않음: 다른 기기에 접근할 수 없습니다
lock-key = 서명용 키
lock-key-hint = 이 키는 공개 키입니다. 이 기기가 다른 기기에 서명할 수 있게 하려면 신뢰하는 키에 추가해 줄 사람에게 전달하세요.
lock-no-key = 아직 없음
lock-sign-me = 신뢰하는 기기용 명령
lock-sign-me-hint = 이 기기에 서명합니다. 신뢰하는 키가 있는 기기에서 실행하세요.

# The trusted keys
lock-keys = 신뢰하는 키
lock-keys-title = 키 { $count }
lock-keys-own = 이 기기의 것
lock-keys-auth = 인증 키의 것
lock-keys-device = 다른 기기의 것
lock-keys-votes = 표: { $count }

# Devices that are not let in
lock-waiting = 서명 대기 중
lock-waiting-none = 대기 중인 기기 없음
lock-not-signer = 이 기기는 서명할 수 없습니다
lock-not-signer-hint = 이 기기의 키는 신뢰할 수 없습니다. “복사”는 기기에 서명하는 명령을 복사합니다. 신뢰하는 키가 있는 기기에서 실행하세요.
lock-ask = 서명…
lock-sign = 서명
lock-signing = 서명하는 중…
lock-signed = “{ $name }”의 서명이 수락되었습니다
lock-signed-line = tailscaled가 알게 되면 목록이 바뀝니다
lock-refused = 서명이 있는데도 차단됨
lock-refused-why = 여기서는 서명할 수 없습니다
lock-refused-hint = 이 기기들의 서명이 수락되지 않습니다. 서명한 키가 더 이상 신뢰되지 않거나, 기기에 더 새로운 키가 있거나, 누군가 키를 복사했을 수 있습니다. tailscaled는 이 중 무엇인지 알려 주지 않으므로 먼저 확인하세요. “복사”는 기기의 키를 복사합니다.
lock-more = 표시되지 않은 기기: { $count }

# The question
lock-question = “{ $name }”에 서명할까요?
lock-question-changed = 이 기기는 더 이상 이 키로 대기하지 않습니다. 이 창을 닫고 목록을 다시 확인하세요.
lock-question-means = 서명하면 이 기기가 tailnet에 들어옵니다. 그러면 tailnet의 규칙이 허용하는 범위에서 내 기기와 다른 사람의 기기에 연결할 수 있습니다. 여기서는 간단히 되돌릴 수 없습니다.
lock-question-check = 이름은 조작될 수 있습니다. 전체 키를 기기 자체에 있는 키와 비교하세요.

# What is only possible with commands
lock-commands = 다른 변경
lock-commands-where = Tailscale의 자체 명령으로만 가능
lock-commands-hint = TailSocks는 잠금을 켜거나 끄지 않으며 신뢰하는 키도 바꾸지 않습니다. 공식 Tailscale 프로그램을 사용하세요. 신뢰하는 키가 있거나 곧 갖게 될 기기에서 하세요. 잠금을 켜려면 신뢰하는 키를 전달하세요. 그러면 잠금을 끄기 위한 시크릿이 한 번만 표시됩니다. 안전한 곳에 보관하세요. TailSocks에는 필요하지 않으므로 여기에 절대 입력하지 마세요.
lock-init = 잠금 켜기
lock-add = 다른 키 신뢰
lock-remove = 키 신뢰 중단
lock-disable = 모두에 대해 잠금 끄기

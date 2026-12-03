# Messages start with "aserver-". They are about what only a Headscale has.
aserver-title = 서버
aserver-register = 대기 중인 기기
aserver-link = 링크 또는 키
aserver-link-info =
    기기가 대기하는 동안(예: "tailscale up" 후) 이를 표시합니다. Headscale의 해당 명령도 사용할 수 있습니다.
    QR 코드는 이를 읽는 페이지를 이용해 링크를 복사한 다음 여기에 붙여 넣으세요. TailSocks는 링크를 절대 열지 않습니다. 기기 자체에서 방금 본 링크만 사용하세요.
aserver-owner-info = 기기는 이 사용자에게 속하게 됩니다.
aserver-let-in = 들여보내기
aserver-let-in-info = 먼저 어떻게 되는지 보여줍니다.
aserver-refuse = 거부
aserver-refuse-info = 기기는 이 키로 tailnet에 참여할 수 없습니다. 다른 키로 다시 요청할 수 있습니다.
aserver-needs-029 = Headscale 0.29 이상이 필요합니다. 승인하지 않으면 어차피 기기는 들어오지 못합니다.
aserver-asks-server = 서버: { $value }
aserver-asks-link = 링크의 서버: { $value }
aserver-asks-user = 사용자: { $value }
aserver-asks-key = 키의 끝부분: { $value }
aserver-device = 기기: { $value }
aserver-understood = 이 링크가 이 서버용인지 확인했습니다
aserver-keys = API 키
aserver-no-keys = 서버에 표시되는 키가 없습니다
aserver-key-no-end = 서버가 만료 시점을 알려주지 않습니다
aserver-key-unsure = TailSocks는 이 프로필이 어떤 키를 쓰는지 알 수 없어 여기서는 어떤 키도 종료할 수 없습니다
aserver-key-create = 새 API 키
aserver-key-create-info = 서버를 관리하는 프로그램용입니다. 키는 한 번만 표시됩니다.
aserver-key-days-info = 이 기간이 지나면 키가 작동하지 않습니다.
aserver-key-valid = { $days }일 동안 유효
aserver-key-understood = 이 키로 서버에서 모든 것을 할 수 있다는 것을 이해합니다
aserver-key-new = 새 API 키
aserver-key-lost = 창이 숨겨져 TailSocks가 새 키를 잊어버렸습니다. 목록에 있으면 종료하고 새로 만드세요.

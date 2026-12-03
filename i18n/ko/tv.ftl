# Messages start with "tv-". They are about sending a login key to a TV.
tv-title = TV에서 로그인
tv-line = TV 화면의 코드로 로그인 키 보내기
tv-line-runs = 키를 보내는 중이거나 TV가 결정을 기다리는 중입니다
tv-info = Android TV의 TailSocks가 로그인용 QR 코드를 표시합니다. 이 컴퓨터는 휴대폰처럼 암호화된 로그인 키를 보냅니다. TV에서 누군가 확인하기 전에는 TV에서 아무것도 바뀌지 않습니다. 무언가를 보내기 전에 정확히 무슨 일이 일어나는지 보여 드립니다.

# The code
tv-code = 코드
tv-code-info = QR 코드에는 이 텍스트가 들어 있습니다. 직접 입력하거나 붙여넣을 수도 있습니다. 10분 동안 유효합니다. 반드시 내 TV 화면에 표시된 코드만 사용하세요. 코드를 만든 사람이 키를 받습니다.
tv-check = 코드 확인
tv-check-do = 확인
tv-code-other = TV 로그인 코드가 아닙니다
tv-code-newer = 이 코드는 더 새로운 버전의 TailSocks에서 만든 것입니다. 이 컴퓨터의 TailSocks를 업데이트하세요
tv-code-damaged = 코드가 손상되었거나 로컬 네트워크로 이어지지 않습니다. 다시 읽어 주세요

# Where it leads
tv-found = TV
tv-id = 세션 이름
tv-id-info = TV가 코드 옆에 같은 이름을 표시합니다. 다르다면 내 TV의 코드가 아니므로 아무것도 보내지 마세요.
tv-lan = 로컬 네트워크에서
tv-way = 보내는 방법
tv-way-info = 먼저 이 컴퓨터가 로컬 네트워크를 시도합니다. TV가 거기서 응답하지 않으면 릴레이를 사용합니다. “로컬 네트워크만”은 릴레이를 절대 사용하지 않습니다.
tv-way-both = 네트워크, 릴레이
tv-way-lan = 네트워크만
tv-relay = 릴레이
tv-relay-info = 코드에는 릴레이 번호만 들어 있습니다. 릴레이 목록은 tailcat.dev에 있습니다. 릴레이를 조회하면 이 사이트가 내 IP 주소를 알게 됩니다. 사이트와 릴레이는 시스템 프록시를 통해 접속할 수 있지만, 계정의 프록시를 거치거나 질문에 대한 답을 건너뛰고 접속하는 일은 없습니다. 어떤 릴레이도 키를 읽을 수 없습니다. TUN이 켜져 있는 동안에는 릴레이를 사용할 수 없습니다.
tv-relay-number = { $number }번. 이름을 알아내려면 tailcat.dev에 묻습니다
tv-relay-lookup = 조회
tv-looking-up = tailcat.dev에 릴레이를 묻는 중…

# The key
tv-key-group = 키
tv-key = 로그인 키
tv-key-info = 내 네트워크의 인증 키나 Headscale의 사전 인증 키를 사용하세요. 하루 동안 유효한 일회용 키가 가장 안전합니다. “계정”, “관리 콘솔”, “키”에서 만들 수 있습니다. 키는 표시되거나 저장되지 않습니다. 보낸 뒤에는 입력란이 비워지므로 다시 시도하려면 키를 다시 입력해야 합니다. TailSocks는 키를 폐기할 수 없습니다.
tv-key-empty = 일회용 키가 가장 안전합니다
tv-key-known = 로그인 키가 입력됨
tv-key-other = 알 수 없는 종류의 키입니다. 그대로 전송됩니다
tv-key-api = API 토큰입니다. TV에는 인증 키가 필요합니다
tv-key-bad = 키에는 영문자, 숫자, 기호만 있으며 공백은 없습니다
tv-key-long = 키로 쓰기에는 너무 깁니다
tv-server = 제어 서버
tv-server-line = 비워 두면 TV 자체의 서버를 유지합니다
tv-server-info = Headscale 같은 자체 서버의 키일 때만 사용합니다. TV는 누군가 확인하기 전에 주소를 표시합니다. 이 컴퓨터는 해당 서버에 연결하지 않습니다.
tv-server-bad = 주소는 https://example.com 형태입니다

# Sending
tv-send = 키 보내기
tv-send-line = 먼저 확인 질문이 있습니다
tv-send-incomplete = 키를 입력하고 서버를 확인하세요
tv-send-relay-first = 먼저 릴레이를 조회하거나 “네트워크만”을 선택하세요
tv-send-do = 보내기…
tv-ask = TV { $id }에 키를 보낼까요?
tv-ask-yes = 키 보내기
tv-plan-receiver = 키는 이 코드를 만든 사람에게 전달됩니다. TailSocks는 누구의 화면에 있던 코드인지 확인할 수 없습니다. TV에 같은 세션 이름이 표시될 때만 보내세요: { $id }.
tv-plan-lan = 로컬 네트워크에서: 프록시 없이 { $addresses }(으)로 직접 보냅니다.
tv-plan-relay = 릴레이를 통해 어떤 네트워크에서든: { $relays }.
tv-plan-relay-after = 거기서 응답이 없으면 릴레이를 통해: { $relays }.
tv-plan-sees = 릴레이와 코드를 만든 사람은 이 컴퓨터의 IP 주소를 알게 됩니다. 릴레이는 키를 읽을 수 없습니다. TV와 이 컴퓨터가 서로 직접 연결될 수도 있습니다.
tv-plan-insecure = TLS가 이 릴레이의 정체를 확인하지 않습니다. 키는 여전히 암호화됩니다.
tv-plan-proxy = 릴레이는 시스템 프록시를 통해 접속할 수 있습니다: { $proxy }. 직접 연결은 이를 사용하지 않습니다.
tv-plan-no-proxy = 이 컴퓨터의 환경에는 릴레이용 프록시가 설정되어 있지 않습니다. Windows에서는 시스템의 자동 프록시 설정이 여전히 사용될 수 있습니다.
tv-plan-outside = 이 연결은 exit node가 보호되고 있더라도 모든 계정의 프록시와 킬 스위치를 거치지 않습니다.
tv-plan-protected = 다음 계정의 킬 스위치가 켜져 있거나 켜져 있을 수 있습니다: { $names }. 이 연결은 보호하지 않습니다.
tv-plan-key-tailscale = 인증 키: 만들 때 선택한 권한으로 내 네트워크에 기기를 추가합니다. 재사용 가능하다면 키를 얻은 사람은 만료될 때까지 더 많은 기기를 추가할 수 있습니다. TailSocks는 키의 설정을 알지 못합니다.
tv-plan-key-client = OAuth 클라이언트 시크릿: 기기 추가보다 훨씬 많은 일을 할 수 있고 만료되지 않는 경우가 많습니다. 시크릿을 얻은 사람은 그 모든 권한을 사용할 수 있습니다. 일회용 인증 키가 훨씬 안전합니다.
tv-plan-key-headscale = Headscale 키: 내 네트워크에 기기를 추가합니다. 재사용 가능하다면 키를 얻은 사람은 만료될 때까지 더 많은 기기를 추가할 수 있습니다. TailSocks는 키의 설정을 알지 못합니다.
tv-plan-key-other = 알 수 없는 종류의 키: TailSocks는 이 키가 무엇을 허용하는지 알 수 없습니다. 키를 얻은 사람은 허용되는 모든 것을 할 수 있습니다.
tv-plan-server = TV는 제어 서버도 받습니다: { $server }.
tv-plan-no-server = TV는 자체 제어 서버를 유지합니다.
tv-plan-name = TV에서 이 컴퓨터는 { $name }(이)라는 이름으로 표시됩니다.
tv-plan-once = 키는 한 번만 전송됩니다. 3분 안에 누군가 TV에서 확인해야 합니다. TV가 키를 받은 뒤에는 여기서 취소할 수 없습니다.
tv-sending = 키를 보내는 중…
tv-sending-lan = 로컬 네트워크에서 키를 보내는 중…
tv-sending-relay = 릴레이를 통해 키를 보내는 중. 30초 정도 걸릴 수 있습니다…
tv-stop = 중지
tv-offline = 백그라운드 프로그램과의 연결이 끊어졌습니다. 그 뒤에 어떻게 되었는지는 지금 알 수 없습니다. TV를 확인하세요

# The digits
tv-compare = 숫자를 TV의 숫자와 비교하고 TV에서 확인하세요
tv-compare-never = TV에 다른 숫자가 표시되면 다른 사람의 키를 받은 것입니다. TV에서 거부하세요.
tv-awaiting = TV에서 결정하기를 기다리는 중…
tv-over-lan = { $address }(으)로 보냄
tv-over-relay = 릴레이를 통해 보냄
tv-stop-waiting = 기다리기 중지

# How it ended
tv-accepted = TV에서 수락됨
tv-refused = TV가 키를 받지 않았습니다
tv-not-sent = 키가 전송되지 않았습니다
tv-unknown = 키가 수락되었는지 알 수 없습니다
tv-unknown-do = TV에 키가 있을 수 있습니다. 화면에서 키에 대해 물으면 거기서 거부하세요.
tv-unknown-revoke = 확실하지 않다면 네트워크의 관리 콘솔에서 키를 폐기하세요.
tv-changed = 승인한 뒤 킬 스위치가 바뀌어서 TailSocks가 전송을 중단했습니다.
tv-again = 다른 키 보내기
tv-end-confirmed = TV가 키를 받아 로그인하는 중입니다. 성공했는지는 TV에서 확인할 수 있습니다.
tv-end-rejected = 누군가 TV에서 키를 거부했습니다.
tv-end-expired = 제때 TV에서 확인하지 않아 TV가 키를 삭제했습니다.
tv-end-cancelled = 누군가 결정하기 전에 TV가 로그인을 끝냈고 키를 삭제했습니다.
tv-end-lost = TV가 키를 받았지만 결정이 나기 전에 연결이 끊어졌습니다.
tv-end-taken = TV에 이미 다른 기기의 키가 있습니다. 내 것이 아니라면 TV에서 거부하세요.
tv-end-unsupported = TV가 이 키를 사용할 수 없습니다. 두 기기의 TailSocks를 업데이트하세요.
tv-end-closed = 이 코드는 더 이상 작동하지 않습니다. 이미 사용되었거나, 만료되었거나, 닫혔습니다. TV에서 새 코드를 표시하세요.
tv-end-unreachable = TV가 응답하지 않았습니다. 코드가 아직 화면에 있는지, 두 기기가 모두 연결되어 있는지 확인하세요.
tv-end-wrong-network = 이 컴퓨터는 TV의 어떤 네트워크에도 속해 있지 않습니다.
tv-end-relay-unavailable = 로컬 네트워크에서 TV에 도달하지 못했고 릴레이도 사용할 수 없었습니다.
tv-end-no-answer = 암호화된 키를 보냈거나 보내기 시작했지만 유효한 응답이 없었습니다.
tv-end-invalid-payload = 이 코드에 맞게 키를 암호화할 수 없습니다. TV에서 새 코드를 표시하세요.
tv-end-stopped = 아무것도 전송되기 전에 직접 또는 TailSocks가 중단했습니다.

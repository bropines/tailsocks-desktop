# Messages start with "device-". They are about more details of a device, its
# QR codes, and whose an address is.

# Details
device-ago = { $count }{ $unit ->
    [minutes] 분
    [hours] 시간
   *[days] 일
} 전
device-group-can = 기능
device-relay = 홈 릴레이
device-relay-hint = 기기가 기본으로 사용하는 릴레이의 지역입니다. “현재 연결”에서 실제로 사용하는 것을 볼 수 있습니다.
device-handshake = 마지막 핸드셰이크
device-write = 마지막 송신
device-routes = 서브넷
device-peer-api = PeerAPI
device-peer-api-hint = 기기끼리 Taildrop 등에 사용합니다.
device-services = 서비스
device-services-hint = 웹 페이지가 있을 수 있는 TCP 포트입니다. 기기가 포트와 프로그램 이름을 직접 보고하며, 일부 tailnet만 이를 수집합니다. 포트가 나에게는 닫혀 있을 수 있습니다.
device-user = 사용자
device-created = 추가됨
device-node-key = 공개 키
device-taildrop = Taildrop
device-taildrop-yes = 파일을 받을 수 있음
device-ssh = Tailscale SSH
device-ssh-yes = 실행 중
device-ssh-hint = 기기가 직접 보고하는 내용입니다. 연결할 수 있는지는 tailnet의 규칙에 따라 다릅니다.
device-capabilities = 기능 속성
device-capabilities-hint = 제어 서버가 이 기기에 부여한 것의 이름입니다.
device-grants = 이 기기에 대한 접근 권한
device-grants-hint = tailnet의 규칙이 그 기기가 여기서, 예를 들어 이 컴퓨터의 프로그램에서 할 수 있게 허용하는 것의 이름입니다. 어떤 포트가 열려 있는지는 알려 주지 않습니다.

# QR codes
device-qr = QR 코드
device-qr-service = 포트 { $port }의 서비스
device-qr-where = tailnet에서 이 기기에 접근할 수 있는 기기에서만 작동합니다
device-qr-too-long = 이 텍스트는 여기서 QR 코드로 만들기에는 너무 깁니다. 대신 복사하세요.
device-qr-show = 표시
device-qr-hint = 다른 기기의 카메라용입니다. 코드는 여기서 만들어지며 이 주소만 들어 있습니다.
device-qr-internet = 인터넷의 누구나 이 주소를 열 수 있습니다
device-qr-tailnet = 규칙이 허용하면 tailnet의 기기가 이 주소를 열 수 있습니다

# Whose an address is
device-who = 누구의 주소인가요?
device-who-address = 주소
device-who-address-hint = IP 주소, 또는 127.0.0.1:50123이나 [fd7a::1]:443처럼 연결용 포트가 붙은 주소. 이 컴퓨터의 프로그램은 tailnet에서 오는 연결을 포트가 붙은 127.0.0.1로 봅니다. 이런 연결이 열려 있는 동안에는 해당 기기를 여기서 찾을 수 있습니다.
device-who-result = 기기
device-who-ask = 찾기
device-who-found = 찾음
device-who-nobody = 찾은 기기가 없습니다
device-who-open = 기기 열기

# Messages start with "cat-". They are about more of TailCat: the tailcat
# command, the events, the clients and the QR code. The rest is in tailcat.ftl.
cat-command = tailcat 명령
cat-command-info = 다른 컴퓨터에서는 tailcat 프로그램으로, TailSocks에서는 “붙여넣기”로, 휴대폰에서도 같은 서버에 접속합니다. 명령에는 비밀인 주소가 들어 있습니다. 복사한 내용을 다른 프로그램이 읽을 수 있습니다. 이렇게 시작한 SOCKS5 프록시에는 비밀번호가 없습니다.

# Paste
cat-paste = 주소 또는 tailcat 명령
cat-paste-info = TailSocks는 복사한 텍스트를 데이터로만 읽으며 절대 실행하지 않습니다. TailCat 주소와 “tailcat forward”, “tailcat socks” 명령을 이해하며, 같은 서버에 대한 여러 줄도 이해합니다. 그 외의 것은 거부합니다. 양식을 채워도 저장하거나 시작하지 않습니다. 포트는 항상 127.0.0.1에서만 수신하고 SOCKS5 프록시에는 항상 비밀번호가 부여됩니다.
cat-paste-do = 붙여넣기
cat-paste-done = 입력되었습니다. 저장하기 전에 확인하세요
cat-paste-empty = 클립보드에 텍스트가 없습니다
cat-paste-long = 텍스트가 너무 깁니다
cat-paste-none = TailCat 주소도 TailCat 명령도 아닙니다
cat-paste-other = 여기서는 “tailcat forward”와 “tailcat socks”만 사용할 수 있습니다
cat-paste-option = 명령에 TailSocks가 지원하지 않는 옵션이 있습니다
cat-paste-lan = 명령이 네트워크로 포트를 엽니다. TailSocks는 그렇게 하지 않습니다
cat-paste-program = 명령이 프로그램도 시작합니다. TailSocks는 그렇게 하지 않습니다
cat-paste-ports = 명령의 포트가 없거나 잘못되었습니다
cat-paste-any-port = 포트 0은 사용 가능한 임의의 포트를 뜻합니다. 여기서 하나를 선택하세요
cat-paste-two = 텍스트에 서버가 둘 이상 있습니다
cat-paste-two-proxies = 텍스트에 SOCKS5 포트가 둘 이상 있습니다

# Events
cat-events = 이벤트
cat-events-line = 백그라운드 프로그램이 시작된 이후
cat-events-info = TailSocks가 직접 본 마지막 50개의 변경입니다. 메모리에만 보관됩니다. TailCat 라이브러리의 로그는 주소와 키가 있어서 표시하지 않습니다.
cat-events-show = 표시
cat-events-hide = 숨기기
cat-events-none = 아직 이벤트가 없습니다
cat-events-serving = 실행 중
cat-events-direct = 직접
cat-events-relay = 릴레이 경유

# Clients
cat-state-clients = 실행 중. 열린 연결: { $count }, 연결된 클라이언트: { $clients }

# The QR code
cat-qr = 주소의 QR 코드
cat-qr-info = 휴대폰이나 다른 컴퓨터의 TailSocks가 읽을 수 있습니다. 코드에는 비밀인 주소가 들어 있습니다. 이 페이지를 보는 동안에만 표시되며 저장되지 않습니다.
cat-qr-show = 표시…
cat-qr-ask = 비밀 주소가 담긴 코드를 표시할까요?
cat-qr-ask-anyone = 주소를 얻은 누구나 이 컴퓨터의 이 포트를 사용할 수 있습니다: { $ports }. 코드를 사진으로 찍기만 해도 충분하며 다른 사람에게 전달할 수 있습니다. 다른 주소를 만들 때까지 주소는 유효합니다.
cat-qr-ask-unknown = TailSocks는 해당 서버가 누구를 들여보내는지 알지 못합니다. 누구나 들여보낸다면 이 코드를 사진으로 찍기만 해도 서버를 사용할 수 있습니다. 서버의 소유자만 다른 주소를 만들 수 있습니다.
cat-qr-yes = 코드 표시
cat-qr-title = “{ $name }”의 주소
cat-qr-listed = 이 코드만으로는 충분하지 않습니다. 서버에 클라이언트의 지정된 키도 필요합니다. 그래도 코드는 비밀로 유지하세요. 나중에 누구나 들여보내도록 하면 코드만으로 충분해집니다.
cat-qr-anyone = 이 코드만 있으면 누구나 접속할 수 있습니다. 다른 사람이 화면을 볼 수 없는지 확인하세요.
cat-qr-unknown = 이 코드만 있으면 누구나 접속할 수 있을 수 있습니다. 다른 사람이 화면을 볼 수 없는지 확인하세요.
cat-qr-long = 주소가 너무 길어 QR 코드로 만들 수 없습니다. 복사는 할 수 있습니다.

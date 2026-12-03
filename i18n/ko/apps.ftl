# Messages start with "apps-".
apps-title = 앱
apps-scope = 프록시를 사용하는 앱만 Tailscale을 거칩니다.
apps-scope-tray = Tailscale 경유: 프록시를 사용하는 앱만
apps-proxies = “{ $name }”의 프록시
apps-device = 기기
apps-no-device = 네트워크에 이 용도로 쓸 다른 기기가 없습니다.
apps-connection = 연결
apps-connect-first = 먼저 이 계정을 연결하세요
apps-not-connected = 먼저 이 계정을 연결하세요. 연결되지 않은 동안에는 프록시가 작동하지 않거나 tailnet을 거치지 않고 직접 연결됩니다.
apps-copy = 복사
apps-copied = 복사됨

# The check
apps-check = 확인
apps-check-title = 프록시 확인
apps-check-website = 기기의 웹사이트
apps-check-hint = TailSocks가 브라우저처럼 이 계정의 프록시를 통해 http://device/를 엽니다. 리디렉션은 따라가지 않습니다.
apps-check-running = 확인 중, 최대 15초…
apps-check-failed = 확인할 수 없었습니다.
apps-check-url = 확인한 주소: { $url }
apps-check-answered = 작동합니다. 기기가 HTTP 코드 { $status }(으)로 응답했습니다.
apps-check-redirect = 기기가 이 주소로 리디렉션하며, TailSocks는 열지 않았습니다:
apps-check-refused = 프록시와 네트워크는 작동합니다. 기기에는 도달했지만 연결을 거부했습니다. 웹사이트(포트 80)가 없을 가능성이 높습니다.
apps-check-timeout = 기기가 제때 응답하지 않았습니다. 오프라인이거나 네트워크 규칙 또는 방화벽이 연결을 막고 있을 수 있습니다.
apps-check-not-http = 연결은 되었지만 응답이 웹사이트처럼 보이지 않습니다.
apps-check-unreachable = 프록시는 작동하지만 기기에 연결할 수 없었습니다.
apps-check-no-proxy = 이 계정의 프록시가 작동하지 않습니다.
apps-check-other = 확인이 알 수 없는 결과로 끝났습니다: { $result }

# The browser
apps-browser-title = 프록시를 통한 브라우저
apps-browser-hint = 이 계정의 프록시를 사용하는 별도의 브라우저 프로필을 엽니다. 평소 프로필은 바뀌지 않으며 북마크와 로그인도 여기에는 없습니다. 이 컴퓨터 자체의 주소를 제외한 일반 웹사이트도 프록시를 거칩니다. WebRTC 직접 연결은 꺼져 있어서 일부 통화는 작동하지 않을 수 있습니다. 조직이 브라우저를 관리하면 그 프록시 설정이 우선할 수 있습니다.
apps-browser-supported = Google Chrome, Chromium, Microsoft Edge, Brave, Vivaldi, Firefox에서 작동합니다.
apps-browser-snap = Linux에서는 Snap과 Flatpak 브라우저가 작동하지 않습니다. 프로필 폴더를 사용할 수 없기 때문입니다.
apps-browser-password = 브라우저가 프록시의 사용자 이름과 비밀번호를 물어봅니다. 계정 설정의 “프록시 비밀번호”에서 확인할 수 있습니다.
apps-browser-asks = 프록시 비밀번호를 물어봅니다
apps-browser-finding = 브라우저를 찾는 중…
apps-browser-none = 사용할 수 있는 브라우저를 찾지 못했습니다
apps-browser-open = 열기
apps-browser-opening = 브라우저를 여는 중
apps-browser-failed = 브라우저를 열 수 없었습니다
apps-browser-profiles = 계정을 제거해도 프로필은 여기에 남습니다. 브라우저가 닫혀 있는 동안 이 폴더를 삭제할 수 있습니다: { $folder }

# Settings for other programs
apps-snippets-title = 다른 프로그램용 설정
apps-snippets-hint = 프록시 비밀번호는 들어 있지 않습니다.
apps-ssh = SSH 설정 파일(~/.ssh/config)
apps-ssh-note = 파일 맨 앞에 추가하고, Host 줄의 이름이나 주소로 연결하세요. *는 기기 이름을 나타냅니다. 다른 SSH 연결은 바뀌지 않습니다. 프록시에 비밀번호가 필요하면 tailsocks 프로그램이 알아서 가져옵니다.
apps-ssh-none = 사용할 수 없음
apps-ssh-missing = SSH 설정이 없습니다. 앱 옆에 tailsocks 프로그램이 없거나, 그 경로를 사용할 수 없거나, 기기에 쓸 수 있는 이름이나 주소가 없습니다.
apps-curl = curl
apps-curl-password = curl은 프록시 비밀번호를 스스로 물어봅니다. 계정 설정의 “프록시 비밀번호”에서 확인할 수 있습니다. 기본 사용자 이름은 tailsocks입니다. 다르게 설정했다면 바꿔 넣으세요.
apps-env-sh = 환경 변수: sh, bash, zsh
apps-env-powershell = 환경 변수: PowerShell
apps-env-cmd = 환경 변수: cmd
apps-env-note = 이 터미널 창과 여기서 시작한 프로그램에서만 작동합니다. 모든 프로그램이 사용하는 것은 아닙니다. 일반 웹사이트도 프록시를 거칩니다. 이 창에서 TailSocks를 시작하지 마세요.
apps-env-password = USER와 PASSWORD를 프록시의 사용자 이름과 비밀번호로 바꾸세요. 계정 설정의 “프록시 비밀번호”에서 확인할 수 있습니다. 영문자와 숫자는 그대로 두고 나머지는 코드로 쓰세요. 예를 들어 @는 %40입니다. 터미널이 비밀번호가 포함된 명령을 기록에 저장할 수 있습니다.

# The system's proxy
apps-system-title = 시스템 프록시
apps-system-hint = 기본적으로 TailSocks는 이를 바꾸지 않습니다. 계정에 대해 켜면 시스템 설정을 따르는 모든 앱이 이 계정의 프록시를 사용하기 시작합니다. 한 번에 한 계정에서만 켤 수 있습니다.
apps-system-only-default = 기본 데이터 폴더에서만 작동합니다. 지금은 다른 폴더입니다.
apps-system-turn-on = “{ $name }”에 대해 켜기…
apps-system-restore = 이전 설정 복원
apps-system-forget = 현재 상태 유지
apps-system-forget-hint = “현재 상태 유지”는 시스템에서 아무것도 바꾸지 않습니다. 하지만 TailSocks가 이전 설정을 잊어서 더 이상 복원할 수 없습니다.
apps-system-checking = 시스템 설정을 확인하는 중…
apps-system-changing = 설정을 변경하는 중입니다. 시스템이 권한을 요청할 수 있습니다.
apps-system-on = “{ $name }”의 시스템 프록시가 켜져 있음: { $proxy }
apps-system-partly = “{ $name }”의 시스템 프록시가 일부만 켜져 있습니다({ $proxy }). TailSocks가 바꾼 것은 복원할 수 있습니다.
apps-system-old = 시스템 설정이 이미 이전과 같습니다. “{ $button }”을(를) 클릭하여 마치세요.
apps-system-changed = 그 후 다른 누군가가 이 설정을 바꿨으므로 TailSocks는 건드리지 않습니다. 시스템 설정에서 바꾸거나 현재 상태를 유지하세요. 지금 설정은 다음과 같습니다:
apps-system-missing = 이 네트워크가 지금 없으므로 설정을 복원할 수 없습니다. 다시 나타나면 TailSocks 프록시가 설정되어 있을 것입니다. 그때 제거할 수 있습니다.
apps-system-off-line = 시스템 프록시: “{ $name }”이(가) 연결되어 있지 않음
apps-system-moved-line = 시스템 프록시: “{ $name }”의 포트가 바뀜
apps-system-off-warning = “{ $name }”의 시스템 프록시가 켜져 있지만 이 계정은 연결되어 있지 않습니다. 앱에 인터넷이 안 되거나 직접 연결될 수 있습니다.
apps-system-moved = TailSocks가 “{ $name }”의 시스템 프록시를 { $old }(으)로 켰지만, 이 계정의 HTTP 프록시는 이제 { $new }에 있습니다. 앱에 인터넷이 안 될 수 있습니다. 다른 프로그램이 이전 포트를 차지하면 그 연결을 받게 됩니다. “앱” 페이지에서 “{ $button }”을(를) 클릭하세요. 그런 다음 시스템 프록시를 다시 켤 수 있습니다.
apps-system-show = 프록시 설정 열기
apps-system-quit = 계정이 중지되지 않았습니다. TailSocks의 시스템 프록시가 아직 켜져 있습니다. 계정이 중지되면 앱에 인터넷이 안 될 수 있습니다. 먼저 “앱” 페이지에서 이전 설정을 복원하세요. 그래도 계정을 중지하려면 “모든 계정 중지 후 종료”를 다시 선택하세요.
apps-system-question = “{ $name }”의 시스템 프록시를 켤까요?
apps-system-changes = { $os ->
        [macos] 활성화된 모든 네트워크 서비스(VPN 제외)에서 HTTP와 HTTPS 프록시가 { $proxy }(으)로 바뀝니다. 자동 구성(PAC)과 프록시 자동 검색은 꺼집니다. 예외 목록과 SOCKS 프록시는 그대로 유지됩니다. 나중에 추가되는 서비스는 바뀌지 않습니다. 관리자만 이 설정을 바꿀 수 있습니다.
        [windows] Windows 사용자 설정에서 프록시가 { $proxy }(으)로 바뀝니다. 설정 스크립트(PAC)와 자동 검색은 꺼집니다. 예외 목록은 그대로 유지됩니다. VPN과 전화 접속 연결에는 자체 설정이 있으며 바뀌지 않습니다.
       *[other] GNOME 설정에서 HTTP와 HTTPS 프록시가 { $proxy }(으)로 바뀌고, 모드는 자동(PAC) 등에서 수동으로 바뀝니다. 예외 목록은 그대로 유지됩니다. KDE 앱에는 자체 설정이 있으며 바뀌지 않습니다.
    }
apps-system-saved = TailSocks가 먼저 이전 설정을 저장합니다. 충돌이 발생한 뒤에도 이 페이지에서 복원할 수 있습니다. 나중에 다른 누군가가 바꾸면 TailSocks는 그 변경을 덮어쓰지 않고 보여 줍니다.
apps-system-effects = 일반 웹사이트도 프록시를 거칩니다. 지금 인터넷에 접속하는 데 다른 프록시가 필요하다면 그것을 쓸 수 없게 될 수 있습니다. 계정이 연결 해제되거나 중지된 동안에는 앱에 인터넷이 안 되거나 직접 연결될 수 있습니다. TailSocks를 종료해도 이전 설정이 복원되지 않습니다.
apps-system-may-fail = 다른 VPN이나 이 컴퓨터를 관리하는 조직이 이 설정을 바꿀 수 있습니다. 그러면 시스템 프록시가 작동하지 않습니다. 많은 앱이 시스템 프록시에 비밀번호를 보내지 못합니다.
apps-system-has-password = 이 프록시에는 비밀번호가 있으며 TailSocks는 이를 시스템에 전달하지 않습니다. 일부 앱은 비밀번호를 물어보고, 다른 앱은 연결하지 못하며, 시스템 프록시가 작동하지 않을 수 있습니다.
apps-system-confirm = 켜기
apps-system-not-done = 모든 작업이 완료되지는 않았습니다.
apps-problem-not-first = 같은 데이터 폴더를 쓰는 다른 TailSocks가 실행 중입니다. 그 TailSocks만 설정을 바꿀 수 있습니다.
apps-problem-already-on = 시스템 프록시가 이미 켜져 있습니다. 먼저 이전 설정을 복원하세요.
apps-problem-already-there = 시스템이 이미 이 프록시를 사용 중이지만 TailSocks가 켠 것은 아닙니다. 돌아갈 이전 설정이 없으므로 아무것도 바꾸지 않았습니다.
apps-problem-password = TailSocks는 아무것도 바꾸지 않았습니다. 시스템에 현재 설정된 프록시에 비밀번호가 있는데 TailSocks가 이를 되돌릴 수 없었습니다. 그 프록시가 필요 없다면 먼저 시스템 설정에서 비밀번호를 제거하세요. { $name }
apps-problem-no-network = 설정을 바꿀 수 있는 네트워크가 없습니다.
apps-problem-broken = 시스템 프록시의 이전 설정이 담긴 파일을 읽을 수 없어서 TailSocks는 파일도 설정도 바꾸지 않습니다. 시스템 설정에서 프록시를 확인하고, 이 파일을 치운 다음 TailSocks를 다시 시작하세요.
apps-problem-not-taken = 오류는 보고되지 않았지만 시스템이 변경을 받아들이지 않았습니다. 조직이나 다른 프로그램이 이 설정을 관리하고 있을 수 있습니다.
apps-problem-failed = 설정을 읽거나 바꿀 수 없었습니다.
apps-problem-left-half = 오류가 난 뒤 TailSocks가 이전 설정을 모두 되돌리지 못했습니다. 설정은 저장되어 있으니 다시 복원해 보세요.

# Messages start with "drive-".
drive-title = 공유 폴더
drive-line = 다른 기기가 공유하는 항목(Taildrive)
drive-tab-folders = 폴더
drive-tab-downloads = 다운로드
drive-none-here = 이 계정의 공유 폴더를 알 수 없습니다

# Folders
drive-devices = 기기
drive-unknown = 여기에 무엇이 있는지 알 수 없습니다
drive-asking = 문의하는 중…
drive-refresh = 새로 고침
drive-up = 위로
drive-open = 열기
drive-download = 다운로드
drive-first = 첫 페이지
drive-next = 다음 페이지
drive-no-more = 이 뒤에는 아무것도 없습니다
drive-skipped = 이름을 사용할 수 없어 표시되지 않음: { $count }
drive-empty = 이 폴더는 비어 있습니다
drive-no-devices = 지금 폴더를 공유하는 기기가 없습니다
drive-no-devices-help = 오프라인인 기기는 여기에 표시되지 않습니다.
drive-no-shares = 이 기기는 공유하는 폴더가 없습니다

# Why a folder or a file could not be had. The end is the layer's code.
drive-no-shares-help = 소유자가 아무것도 공유하지 않았거나 네트워크 규칙상 볼 수 없을 수 있습니다.
drive-problem-other = 작동하지 않았습니다
drive-problem-not_connected = 이 계정이 연결되어 있지 않습니다
drive-problem-not_allowed = 네트워크가 이 기기에서 Taildrive를 허용하지 않습니다
drive-help-not_allowed = 관리자에게 접근 규칙에서 허용해 달라고 요청하세요.
drive-problem-denied = 네트워크 규칙상 여기에 들어갈 수 없습니다
drive-help-denied = 관리자에게 이 폴더에 대한 접근을 요청하세요.
drive-problem-not_found = 더 이상 없습니다
drive-help-not_found = 이동되었거나 더 이상 공유되지 않을 수 있습니다.
drive-problem-offline = 기기가 오프라인입니다
drive-help-offline = 기기를 켜고 연결한 다음 다시 시도하세요.
drive-problem-unreachable = 기기가 파일을 제공하지 않습니다
drive-help-unreachable = Windows와 macOS에서는 해당 기기의 Tailscale 앱이 열려 있어야 합니다. 휴대폰은 절전 상태일 수 있습니다.
drive-problem-timeout = 제때 응답이 오지 않았습니다
drive-help-timeout = 기기가 절전 상태이거나 연결이 느릴 수 있습니다.
drive-problem-too_large = 이 폴더에 항목이 너무 많아 표시할 수 없습니다
drive-problem-broken = 연결이 너무 일찍 끊겼습니다
drive-help-broken = 계정과 기기가 연결되어 있는지 확인하고 다시 시도하세요.
drive-problem-not_folder = 폴더가 아니라 파일입니다
drive-help-not_folder = 파일이 들어 있는 폴더를 열어 그곳에서 다운로드하세요.
drive-problem-exists = 이 이름을 가진 항목이 이미 있습니다
drive-help-exists = 다른 이름을 고르세요.
drive-own-server = Headscale 같은 자체 서버에는 Taildrive가 없을 수 있습니다.
drive-rules-info =
    Taildrive에는 네트워크 접근 규칙의 허가가 필요합니다. 관리자만 이를 변경할 수 있습니다.
    이 기기에는 drive:access 속성이, 공유하는 기기에는 drive:share 속성이 필요합니다.
    또한 이 기기에서 공유하는 기기로 향하는 tailscale.com/cap/drive grant가 있어야 합니다. 이는 어떤 폴더를 볼 수 있는지, 변경할 수 있는지를 정합니다.

# Downloads
drive-save-to = 저장 위치
drive-save-info =
    다른 폴더를 선택하기 전까지는 계정의 Taildrop 폴더입니다.
    이미 있는 파일은 절대 덮어쓰지 않습니다. Windows와 macOS에서는 다운로드한 파일이 인터넷에서 받은 파일로 표시됩니다.
    다운로드가 중단되면 처음부터 다시 시작합니다. 계정이 중지되거나 연결이 끊기거나 로그아웃되면 멈춥니다.
drive-taildrop-folder = Taildrop 폴더
drive-use = 사용
drive-no-downloads = 아직 다운로드한 것이 없습니다
drive-queued = 대기 중
drive-loading = 다운로드 중
drive-done = 다운로드됨
drive-failed = 다운로드 안 됨
drive-canceled = 취소됨

# A whole folder
drive-whole = 이 폴더 전체
drive-whole-count = 다운로드…
drive-whole-yes = 폴더 다운로드
drive-whole-info =
    TailSocks는 먼저 폴더 안의 항목을 세고 나서 묻습니다. 시작할 때 더 늘어나 있으면 아무것도 다운로드하지 않습니다.
    모두 새 폴더에 저장되며 아무것도 덮어쓰지 않습니다. 저장된 것은 취소해도 남습니다.
    링크는 다른 기기가 따라가기 때문에 일반 파일과 폴더처럼 보입니다. 링크가 상위 폴더로 되돌아가면 한도를 초과하여 폴더가 다운로드되지 않습니다.
drive-whole-counting = 폴더 안의 항목을 세는 중…
drive-whole-found = 파일 { $files }개, 폴더 { $folders }개, 합계 { $size }
drive-whole-skipped = 이름을 사용할 수 없거나 크기를 알 수 없어 다운로드되지 않음: { $count }
drive-whole-unlisted = 읽을 수 없어 비어 있게 되는 폴더: { $count }
drive-whole-to = 저장 위치: { $folder }
drive-whole-new = 모두 새 폴더에 저장됩니다. 아무것도 덮어쓰지 않습니다.
drive-whole-limits = 한 번에 최대 파일과 폴더 { $entries }개, 폴더 깊이 { $depth }단계, 합계 { $size }
drive-whole-over = 이 폴더는 한 번에 다운로드할 수 있는 양을 초과합니다. 폴더를 열어 그 안의 폴더를 하나씩 다운로드하세요.
drive-whole-nothing = 저장된 것이 없습니다
drive-whole-saved = 저장됨: 파일 { $all-files }개 중 { $files }개, 폴더 { $all-folders }개 중 { $folders }개
drive-whole-left-out = 제외됨(사용할 수 없거나 변경됨): { $count }
drive-whole-failed = 다운로드하지 못한 파일: { $count }
drive-whole-unread = 읽을 수 없었던 빈 폴더: { $count }

# For other programs
drive-tab-proxy = 다른 프로그램
drive-proxy = 다른 프로그램용 WebDAV
drive-proxy-hint = 이 컴퓨터의 다른 프로그램(예: 파일 관리자나 플레이어)이 공유 폴더를 열 수 있습니다. 아래의 주소, 사용자 이름, 비밀번호가 필요합니다.
drive-proxy-only = 프록시는 이 계정의 공유 폴더로만 연결됩니다. 127.0.0.1에서 수신하며 자체 포트가 있습니다. 어떤 tailnet도 이 포트에 접근할 수 없고 어떤 설정으로도 열 수 없습니다.
drive-proxy-closed = 계정이 연결되어 있고 TailSocks가 백그라운드에서 실행 중이면 창이 닫혀 있어도 작동합니다. TUN용은 없습니다.
drive-proxy-read-only = 읽기 전용
drive-proxy-read-only-hint = 그러면 프로그램은 파일을 열고 다운로드만 할 수 있습니다. 네트워크 규칙으로도 변경을 금지할 수 있습니다.
drive-proxy-again = 열 수 없었습니다
drive-proxy-unknown = 상태를 알 수 없습니다
drive-proxy-off = 닫힘
drive-proxy-starting = 어떤 tailnet도 이 포트에 접근할 수 없을 때까지 대기 중
drive-proxy-waits = 열려 있지만 계정이 연결되어 있지 않습니다
drive-proxy-open = 열림, 변경 가능
drive-proxy-open-read = 열림, 읽기 전용
drive-proxy-working = 저장하는 중…

drive-proxy-ask-open = 공유 폴더를 다른 프로그램에 열까요?
drive-proxy-yes-open = 열기
drive-proxy-ask-write = 다른 프로그램이 파일을 변경하도록 허용할까요?
drive-proxy-yes-write = 변경 허용
drive-proxy-can-write = 이 컴퓨터의 프로그램이 이 기기에서 직접 하는 것처럼 다른 기기의 파일을 읽고 변경하고 삭제할 수 있게 됩니다. TailSocks는 매번 묻지 않습니다.
drive-proxy-can-read = 이 컴퓨터의 프로그램이 이 기기와 마찬가지로 다른 기기의 파일을 읽기만 할 수 있게 됩니다. 아무것도 변경할 수 없습니다.
drive-proxy-who = 비밀번호를 아는 모든 프로그램이 할 수 있으며, 이 컴퓨터의 다른 사용자의 프로그램도 가능합니다. 프록시는 127.0.0.1에서만 수신하므로 다른 컴퓨터는 연결할 수 없습니다.
drive-proxy-rules = 네트워크 규칙이 어떤 폴더를 열고 변경할 수 있는지 정합니다. 비밀번호를 줄 프로그램을 신뢰할 때만 켜세요.
drive-proxy-store = TailSocks는 무작위 비밀번호를 만들어 본인만 읽을 수 있는 파일에 보관합니다. 프로그램도 비밀번호를 저장할 수 있습니다.

drive-proxy-address = 주소
drive-proxy-programs = 이 주소는 네트워크로, 그리고 기기와 그 공유 폴더로 연결됩니다. 이를 통해 연 파일은 인터넷에서 받은 파일로 표시되지 않을 수 있으므로 실행하기 전에 확인하세요.
drive-proxy-mac = macOS: Finder에서 이동 → 서버에 연결을 선택하고 이 주소를 입력하세요.
drive-proxy-linux = Linux: 파일 관리자에서 http:// 대신 dav://를 쓴 이 주소를 사용하세요(KDE에서는 webdav://).
drive-proxy-windows = Windows: 탐색기는 이런 주소에 비밀번호를 보내지 않으며, 컴퓨터 전체에 대해 이를 바꾸는 것은 안전하지 않습니다. WinSCP나 rclone처럼 가능한 프로그램을 사용하세요. 또는 아래의 디스크를 WinFsp와 함께 쓰세요.
drive-proxy-user = 사용자 이름
drive-proxy-password = 비밀번호
drive-proxy-copy = 복사
drive-proxy-new-password = 새 비밀번호
drive-proxy-new-port = 새 포트
drive-proxy-replace = 교체…
drive-proxy-ask-password = 비밀번호를 교체할까요?
drive-proxy-ask-port = 포트를 교체할까요?
drive-proxy-yes-new = 교체
drive-proxy-new-password-text = 이전 비밀번호는 즉시 작동하지 않게 됩니다. 프로그램에 새 비밀번호를 입력하세요.
drive-proxy-new-port-text = 주소가 바뀝니다. 프로그램에 새 주소를 입력하세요. 이전 포트는 TailSocks의 어떤 것도 사용하지 않는다는 것이 확실해질 때까지 tailnet에 대해 닫혀 있습니다.
drive-proxy-breaks = 다른 프로그램의 연결이 끊기며 복사 중인 파일이 불완전하게 남을 수 있습니다.

drive-guard = 다른 프로그램용 WebDAV
drive-guard-redirects = 기기의 리디렉션 차단
drive-guard-redirects-hint = 기기가 프로그램을 다른 주소로 보내려 하면 프로그램이 대신 오류를 받습니다. TailSocks 자체는 그런 리디렉션을 절대 따라가지 않습니다.
drive-guard-redirects-off = 꺼짐: 기기가 프로그램을 다른 주소로 보낼 수 있습니다
drive-guard-redirects-ask = 기기의 리디렉션을 허용할까요?
drive-guard-redirects-risk = 변조된 기기가 exit node와 킬 스위치를 우회해 프로그램을 다른 기기나 외부 사이트로 보낼 수 있습니다. 부주의한 프로그램은 WebDAV 비밀번호도 그곳으로 보낼 수 있습니다.
drive-guard-pages = 브라우저에서 연 페이지 보호
drive-guard-pages-hint = 공유 폴더의 페이지는 스크립트를 실행하거나 다른 파일을 불러올 수 없습니다. Tailscale과 같은 규칙을 사용합니다. 다른 프로그램은 이를 무시합니다.
drive-guard-pages-off = 꺼짐: 기기 자체의 페이지 규칙만 적용됩니다
drive-guard-pages-ask = 페이지 보호를 중지할까요?
drive-guard-pages-risk = 브라우저가 WebDAV 비밀번호를 알고 있으면 한 공유 폴더에서 연 페이지가 다른 폴더의 파일을 읽거나 변경할 수 있습니다.
drive-guard-yes = 끄기

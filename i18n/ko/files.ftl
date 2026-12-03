# Messages start with "files-".
files-title = 파일
files-window = 전송용 별도 창 열기
files-window-short = 별도 창
files-window-title = 파일 보내기
files-window-close = 이 창이 없어도 전송은 계속됩니다
files-window-close-info = 이 창을 닫아도 전송은 계속됩니다. TailSocks의 “파일” 페이지에서 확인할 수 있습니다. TailSocks에 다른 창이 없으면 트레이에 남고, 트레이 아이콘이 없으면 닫힙니다. 그래도 전송은 중단되지 않습니다.
files-window-asking = 파일을 전달하는 중…
files-window-asking-info = TailSocks 백그라운드 프로그램이 파일을 받고 있습니다. 응답하는 즉시 이 창이 닫힙니다. 파일을 거부하면 여기에 이유가 표시됩니다.
files-window-close-now = 기다리지 않고 닫기
files-window-main = TailSocks 열기
files-window-no-account = 아직 계정이 없습니다. 먼저 TailSocks에서 계정을 추가하세요.
files-window-notices = TailSocks에서 아직 보지 않은 메시지: { $count }
files-no-window = 이 시스템에서 전송용 별도 창을 열 수 없으므로 여기서 기기를 선택하세요.
files-last-known = 마지막으로 알려진 상태:
files-too-many = 한 번에 전달하기에는 파일이 너무 많습니다: { $count }. 이 창에서 선택하세요.
files-drop = 파일을 놓아 보낼 곳을 선택하세요
files-old = 백그라운드 프로그램이 너무 오래되었습니다
files-no-taildrop = 파일을 보내거나 받을 수 없습니다. 이 창 상단이나 설정에서 교체하세요.
files-tab-send = 보내기
files-tab-received = 받은 파일
files-tab-history = 기록

# Sending
files-send-title = 파일 보내기
files-choose = 파일 선택…
files-choose-hint = { $os ->
        [linux] 또는 데스크톱이 허용하면 파일을 이 창으로 끌어다 놓으세요. “보내기”를 클릭하기 전에는 아무것도 전송되지 않습니다.
       *[other] 또는 파일을 이 창으로 끌어다 놓으세요. “보내기”를 클릭하기 전에는 아무것도 전송되지 않습니다.
    }
files-no-dialog = 시스템 파일 대화상자가 열리지 않았습니다. Linux에서는 xdg-desktop-portal 또는 zenity가 필요합니다. 여기로 파일을 끌어다 놓거나 다음 명령을 사용할 수도 있습니다: tailsocks send
files-remove = 제거
files-remove-all = 모두 제거
files-chosen = 선택됨: { $count }개, { $size }
files-more = 외 { $count }개
files-is-folder = 폴더는 보낼 수 없습니다. 압축 파일을 만들어 보내세요.
files-missing = 그런 파일이 없습니다.
files-not-regular = 일반 파일이 아닙니다.
files-unreadable = 읽을 수 없습니다.
files-device = 어느 기기로 보낼까요?
files-no-files = 파일을 선택하세요.
files-no-device = 기기를 선택하세요.
files-bad-files = 보낼 수 없는 파일을 제거하세요.
files-device-gone = 선택한 기기가 더 이상 목록에 없습니다.
files-outdated = TailSocks 백그라운드 프로그램에 연결되어 있지 않습니다.
files-offline = 오프라인
files-other-user = 다른 사용자의 기기이며 네트워크 규칙이 허용하지 않음
files-not-allowed = 이 네트워크에서는 Taildrop이 꺼져 있습니다
files-no-taildrop-there = 이 기기에는 Taildrop이 없습니다
files-not-ready = 이 계정이 연결되어 있지 않습니다
files-send = 보내기
files-send-to = { $name }(으)로 보내기

# What is or was sent
files-sends-title = 보낸 파일
files-to = { $name }(으)로
files-queued = 대기 중
files-sending = 보내는 중
files-finishing = 기기가 저장하는 중
files-busy = 기기가 사용 중
files-busy-info = 기기가 같은 이름의 파일을 이전에 전송하던 작업을 아직 처리 중입니다. TailSocks가 다시 시도합니다.
files-error-busy = 기기가 거부했습니다: 이전 전송이 열려 있습니다
files-error-busy-info = 기기가 같은 이름의 파일에 대한 이전 전송을 아직 열어 두고 있어서 이번 전송을 거부했습니다. 몇 시간 동안 그럴 수 있습니다. 다른 이름으로 파일을 보내거나 해당 기기에서 Tailscale 또는 TailSocks를 다시 시작한 뒤 다시 시도하세요.
files-error-maybe-there = 이미 있을 수 있습니다. 먼저 기기를 확인하세요.
files-error-maybe-there-info = 기기가 같은 이름의 파일에 대한 이전 전송을 아직 열어 두고 있으며 그 파일 전체를 이미 가지고 있을 수 있습니다. 그래서 이 전송은 자동으로 다시 시도하지 않습니다. 먼저 기기를 확인하세요.
files-done = 전송됨
files-failed = 전송되지 않음
files-canceled = 취소됨
files-unknown = 알 수 없는 상태
files-cancel = 취소
files-retry = 다시 시도
files-progress = { $size } 중 { $done }
files-speed = { $speed }/s

# Receiving
files-problem-line = 받은 파일에 문제가 있습니다: { $reason }
files-folder = 폴더
files-folder-other = 다른 폴더
files-folder-default = 기본 폴더
files-folder-unknown = 알 수 없음
files-folder-change = 변경…
files-folder-own = 기본값 사용
files-folder-open = 폴더 열기
files-waiting = { $count ->
        [one] 파일 { $count }개를 받았지만 아직 폴더에 없습니다. 안전하게 보관되어 있으며 TailSocks가 다시 시도합니다.
       *[other] 파일 { $count }개를 받았지만 아직 폴더에 없습니다. 안전하게 보관되어 있으며 TailSocks가 다시 시도합니다.
    }
files-problem = 받은 파일에 문제가 있습니다. 이미 도착한 파일은 안전합니다.
files-from = { $name }에게서
files-stalled = 도착하는 것이 없음
files-none = 아직 받은 파일이 없습니다
files-not-received = 받지 못함
files-saved-as = { $name }(으)로 저장됨
files-open = 열기
files-show = 폴더에서 보기
files-moved = 파일이 더 이상 없습니다: { $path }
files-no-folder-yet = 폴더가 없습니다. 첫 파일이 도착하면 기본 폴더가 만들어집니다.

# Sizes and times
files-size-b = { $n } B
files-size-kb = { $n } kB
files-size-mb = { $n } MB
files-size-gb = { $n } GB
files-ago-now = 방금
files-ago-minutes = { $n }분 전
files-ago-hours = { $n }시간 전
files-ago-days = { $n ->
        [one] { $n }일 전
       *[other] { $n }일 전
    }
files-settings-taildrop = Taildrop 설정
files-settings-drive = Taildrive 설정

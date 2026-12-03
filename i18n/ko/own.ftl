# Messages start with "own-".
own-title = 내 공유 폴더
own-info = 네트워크의 다른 기기가 이 폴더를 읽을 수 있고, 네트워크 규칙이 허용하면 바꿀 수도 있습니다. 해당 기기에서는 Taildrive에 표시됩니다.
own-info-when = 폴더는 TailSocks와 이 계정이 실행되는 동안에만 사용할 수 있습니다. TailSocks는 창을 닫아도 백그라운드에서 작동합니다. 파일은 이 컴퓨터에서의 내 권한으로 열립니다.
own-none-here = 이 버전의 백그라운드 프로그램은 폴더를 공유할 수 없습니다
own-line-off = 공유 중인 것 없음
own-line-none = 켜져 있지만 지금 공유 중인 폴더가 없음
own-line-on = 폴더가 공유 중입니다
own-line-problem = 지금은 폴더를 공유할 수 없습니다
own-line-unknown = 무엇을 공유해도 되는지 알 수 없어서 아무것도 공유하지 않습니다
own-switch = 폴더 공유
own-add-first = 먼저 폴더를 추가하세요
own-impossible = 지금은 불가능합니다. 이유는 위에 있습니다
own-asking = 확인하는 중…
own-not-known = 폴더를 알 수 없습니다

# Why nothing can be shared. The end is the layer's code.
own-problem = 공유가 작동하지 않습니다
own-problem-other = 지금은 폴더를 공유할 수 없습니다
own-problem-not_connected = 계정이 연결되어 있지 않습니다
own-help-not_connected = 계정을 시작하고 연결하세요. 그러면 폴더가 다시 공유됩니다.
own-problem-share_not_allowed = 네트워크가 이 기기의 공유를 허용하지 않습니다
own-help-share_not_allowed = 네트워크 관리자가 접근 규칙(nodeAttrs)에서 이 기기에 drive:share 속성을 줄 수 있습니다.
own-problem-share_root = TailSocks가 root로 실행 중입니다
own-help-share_root = root만 읽을 수 있는 파일도 공유될 수 있습니다. TailSocks를 일반 사용자로 시작하세요.
own-problem-share_core = 어떤 tailscaled가 실행 중인지 확실하지 않습니다
own-help-share_core = 다른 tailscaled가 sudo와 su를 사용하려 할 수 있습니다. 계정을 중지한 뒤 다시 시작하세요.
own-problem-share_failed = 오류, TailSocks가 다시 시도합니다
own-problem-share_consent = 동의한 내용을 읽을 수 없습니다
own-help-share_consent = 아무것도 공유되지 않습니다. 계속되면 공유를 끄고 처음부터 다시 시작하세요.
own-problem-share_running = 변경이 아직 진행 중일 수 있습니다
own-help-share_running = 접근은 끝났습니다. 하지만 다른 기기가 시작한 복사, 이동, 삭제 등이 아직 끝나지 않았거나 폴더 서버가 아직 닫히지 않았습니다. 드라이브가 응답하지 않는 것일 수 있습니다. 그때까지 아무것도 공유되지 않습니다. 끝나지 않으면 드라이브를 확인하고 컴퓨터를 다시 시작하세요.
own-problem-share_unsaved = 저장할 수 없었습니다
own-help-share_unsaved = 접근은 끝났지만, 다음에 TailSocks를 시작할 때 다시 공유될 수 있습니다. 디스크에 여유 공간이 있는지 확인한 다음 공유를 끄세요.

# If what was agreed to cannot be read
own-reset = 끄고 처음부터 다시 시작
own-reset-info = 문제가 저절로 사라지지 않을 때 사용하세요.
own-reset-button = 끄기…
own-reset-ask = 공유를 끄고 처음부터 다시 시작할까요?
own-reset-ask-yes = 끄고 잊기
own-reset-ask-lost = TailSocks가 어떤 폴더에 동의했는지, 목록의 이름이 어떤 폴더인지 잊습니다.
own-reset-ask-again = 다시 공유하려면 목록에서 각 이름을 제거하고 해당 폴더를 다시 추가하세요. 폴더와 그 안의 파일은 그대로 남습니다.
own-reset-ask-file = 읽을 수 없는 파일도 이 계정의 데이터 폴더에 drive-shares.damaged.json으로 남습니다. 같은 이름의 이전 파일은 교체됩니다.

own-shields = 들어오는 연결이 차단됨
own-shields-line = 아무도 폴더에 접근할 수 없습니다
own-shields-info = 계정이 들어오는 연결을 차단하고 있어서 지금은 아무도 폴더에 접근할 수 없습니다. 이러한 연결을 허용하면 바로 접근할 수 있게 됩니다.

# The folders
own-folders = 폴더
own-empty = 폴더
own-empty-line = 아직 없습니다
own-served = 공유 중
own-off = 지금은 공유하지 않음
own-new = 공유 안 함: 다른 프로그램이 추가하거나 변경함
own-gone = 폴더가 없습니다
own-denied = 폴더를 읽을 수 없습니다
own-ours = 공유 안 함: TailSocks의 폴더입니다
own-silent = 폴더가 응답하지 않습니다
own-unknown = 알 수 없음
own-agree = 새 폴더가 있습니다
own-agree-line = 다른 프로그램이 추가하거나 변경했습니다
own-agree-info = TailSocks는 동의한 폴더만 공유합니다. 다른 프로그램이 이 폴더를 추가했거나 연결 위치를 바꿨습니다. 목록의 모든 폴더에 동의하거나 필요 없는 폴더를 제거할 수 있습니다.
own-agree-button = 확인하고 동의…
own-again = 목록과 접근 권한
own-again-info = 누군가 네트워크나 폴더의 규칙을 바꾸면 목록을 새로 고쳐 확인하세요.
own-removed = 이 폴더는 더 이상 목록에 없습니다

# A new folder
own-add = 폴더 추가
own-add-line = 먼저 누가 접근할 수 있는지 확인합니다
own-add-info = 존재하는 폴더를 선택하세요. 동의하기 전에는 아무것도 공유되지 않습니다. 공유가 꺼져 있었다면 이전에 공유하던 폴더도 다시 공유됩니다.
own-folder = 폴더
own-folder-none = 선택한 폴더 없음
own-bad-path = 이 폴더는 사용할 수 없는 이름을 가지고 있습니다
own-name = 다른 사람에게 보일 이름
own-name-info = 다른 사람은 이 이름으로 폴더를 봅니다. 영문자, 숫자, 공백, _, 괄호를 쓸 수 있습니다. 대문자는 소문자가 됩니다. 네트워크 규칙은 바로 이 이름에 적용될 수 있습니다.
own-name-missing = 이름을 입력하세요
own-ready = 이 폴더 공유
own-ready-line = 먼저 확인 질문이 있습니다
own-ready-button = 계속…

# One folder
own-share = 공유 폴더
own-real = 링크입니다. 폴더 위치: { $path }
own-rename = 새 이름
own-rename-info = 새 이름에는 네트워크의 다른 규칙이 적용될 수 있습니다. 그래서 TailSocks가 먼저 누가 접근할 수 있는지 보여 줍니다. 이전 이름은 작동하지 않게 됩니다.
own-rename-button = 이름 바꾸기…
own-remove = 목록에서 제거
own-remove-line = 폴더 자체는 그대로 남습니다
own-remove-info = 파일을 복사하는 중인 사람을 포함해 접근이 즉시 끝납니다. 모든 공유 폴더의 연결이 잠시 끊어집니다.
own-remove-button = 제거
own-warning = 확인하세요
own-warn-home = 홈 폴더가 포함되어 있습니다
own-warn-home-info = 홈 폴더이거나 홈 폴더 안에 있는 폴더입니다. 다른 프로그램의 키, 비밀번호, 설정이 들어 있습니다. 거기에 있는 파일을 바꿀 수 있는 사람은 내 프로그램이 무언가를 실행하게 만들 수도 있습니다.
own-warn-system = 시스템 폴더가 포함됩니다
own-warn-system-info = 이 폴더는 시스템의 것이거나 안에 시스템 폴더가 있습니다.
own-warn-data = TailSocks의 데이터 폴더가 포함되어 있습니다
own-warn-data-info = 이 폴더 안에 키와 비밀번호가 들어 있는 TailSocks의 데이터 폴더가 있습니다. 링크가 그곳으로 이어져도 TailSocks는 이를 제외하고 나머지를 모두 공유합니다. 다른 곳에 있는 그 폴더의 복사본은 알아보지 못합니다.
own-warn-read-only = 이 폴더를 바꿀 수 없습니다
own-warn-read-only-info = 내 권한으로는 폴더 자체를 바꿀 수 없지만, 그 안의 파일과 폴더는 여전히 바뀔 수 있습니다.

# Who has access
own-access = 지금 접근할 수 있는 사람
own-access-info = 지금 알려진 기기에 대해 네트워크 규칙이 말하는 내용입니다. 규칙은 언제든 바뀔 수 있고 새 기기가 나타날 수 있습니다. 네트워크 관리자만 규칙을 바꿀 수 있습니다.
own-access-unknown = 지금 누가 접근할 수 있는지 알 수 없음: { $reason }
own-access-not-asked = 지금 누가 접근할 수 있는지 알 수 없습니다
own-access-none = 지금 접근할 수 있는 알려진 기기가 없습니다
own-access-some = 변경할 수 있는 기기: { $write }, 읽기만 가능: { $read }
own-access-part = 변경 가능: { $write }, 읽기만 가능: { $read }, 확인 안 됨: { $unchecked }
own-device-write = { $name }: 읽기, 변경, 삭제 가능
own-device-read = { $name }: 읽기만 가능
own-device-more = 그 외: { $count }

# The question
own-ask = 네트워크에 공유할까요?
own-ask-yes = 공유
own-ask-again = 지난번 질문 이후 무언가 바뀌었습니다. 다시 확인하세요.
own-ask-folder = “{ $name }”은(는) { $path } 폴더입니다
own-ask-gone = 지금은 폴더가 없습니다. 돌아오면 바로 공유됩니다.
own-ask-denied = 지금은 폴더를 읽을 수 없습니다: { $reason }. 읽을 수 있게 되면 바로 공유됩니다.
own-ask-silent = 지금은 폴더가 응답하지 않아서 홈 폴더가 들어 있는지 등 다른 것은 알 수 없습니다. 응답하면 바로 공유됩니다.
own-ask-change = 쓰기 권한이 있는 사람은 누구나 내 파일을 바꾸거나 삭제할 수 있습니다. 되돌릴 방법이 없을 수 있습니다.
own-ask-rules = 누가 읽고 누가 쓸 수 있는지는 네트워크 규칙만이 정합니다: tailscale.com/cap/drive 권한 부여. 규칙은 언제든 바뀔 수 있고 새 기기가 나타날 수 있습니다. 이 컴퓨터의 Taildrive에는 “읽기 전용”이 없습니다.
own-ask-links = 폴더 안의 링크는 폴더 밖으로 이어져도 작동합니다. 그러면 링크가 가리키는 것도 공유되지만, TailSocks의 데이터 폴더는 절대 공유되지 않습니다.

# On the page of what is reachable
own-fact = 공유 폴더(Taildrive)
own-fact-hint = 네트워크 규칙이 허용하는 기기가 이 폴더를 읽을 수 있고, 어쩌면 바꿀 수도 있습니다. “파일” 페이지에서 확인하고 접근을 끝낼 수 있습니다.
own-fact-on = 폴더: { $count }개, 접근은 규칙이 결정
own-read-only = 읽기 전용
own-read-only-hint = 기기는 이 폴더를 읽을 수 있지만 파일을 변경하거나 삭제할 수는 없습니다.

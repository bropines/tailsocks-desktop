# Messages start with "xfer-". They are about transferring files: typed paths, several downloads and their folder, the file manager, and notifications.

# A typed path
xfer-path = 이 공유 폴더 안의 경로
xfer-path-go = 이동
xfer-path-info =
    열려 있는 공유 폴더에서 시작하며 이름 사이에 “/”를 씁니다(예: 2026/photos). 비워 두면 공유 폴더 자체가 열립니다.
    다른 기기, 다른 공유 폴더, 이 컴퓨터로 이어지는 경로는 쓸 수 없습니다.
xfer-path-local = 공유 폴더가 아니라 이 컴퓨터의 경로입니다.
xfer-path-url = 주소입니다. 폴더 이름만 입력하세요.
xfer-path-up = 경로는 위로 올라갈 수 없습니다. “.”와 “..” 없이 공유 폴더에서부터 입력하세요.
xfer-path-name = 경로의 이름 중 사용할 수 없는 것이 있습니다.

# Several downloads
xfer-choose = 여러 개 선택
xfer-choose-one = 선택: { $name }
xfer-choose-page = 이 페이지 선택
xfer-choose-info =
    “선택 항목 다운로드”를 클릭하기 전에는 아무것도 다운로드되지 않습니다. 선택은 이 폴더의 모든 페이지에 유지됩니다.
    폴더는 먼저 항목 수를 센 다음 TailSocks가 묻습니다. 파일만 있으면 즉시 시작합니다.
xfer-download-chosen = 선택 항목 다운로드: { $count }
xfer-chosen = 선택한 항목 다운로드
xfer-chosen-files = 선택한 파일: { $count }
xfer-chosen-without = 다운로드할 수 없는 폴더: { $count }
xfer-chosen-new = 각 폴더는 새 폴더에 저장됩니다. 아무것도 덮어쓰지 않습니다. 하나가 실패해도 나머지는 계속됩니다.
xfer-not-begun = 다운로드에 추가되지 않음: { $count }
xfer-at-once = 동시 다운로드
xfer-at-once-info = 개별로 다운로드하는 파일은 각각 하나로 세며, 폴더 전체도 하나로 셉니다: 그 파일들은 차례로 다운로드됩니다. 숫자를 줄여도 이미 실행 중인 다운로드는 계속됩니다.

# Where they are saved
xfer-folder-kept = TailSocks가 이 계정에 대해 이 폴더를 기억합니다.
xfer-folder-old = 백그라운드 프로그램이 너무 오래되어 이 폴더를 기억할 수 없으므로 창을 닫으면 잊어버립니다.
xfer-folder-refused = 다운로드된 것이 없습니다: 이 폴더에는 파일을 저장할 수 없습니다
xfer-folder-choose = 폴더를 선택하고 다운로드…

# Notifications. The lock screen shows them, so they have only numbers.
xfer-sent-done = 보낸 파일: { $count }개.
xfer-sent-failed = 보내지 못한 파일: { $count }개.
xfer-sent-unsure = 도착했는지 알 수 없는 파일: { $count }개.
xfer-loaded-done = 완료된 다운로드: { $count }개.
xfer-loaded-failed = 실패한 다운로드: { $count }개.
xfer-loaded-unsure = 일부가 빠진 다운로드: { $count }개.

# The template for Taildrive in the admin console
xfer-policy = 규칙 템플릿…
xfer-policy-info = 이 버튼은 관리 콘솔에서 “개인 기기 간 Taildrive” 템플릿을 엽니다. 자체적으로는 아무것도 변경하지 않습니다: 그곳에서 추가되는 내용을 확인하고 다른 정책 변경과 똑같이 저장합니다.
xfer-policy-server = 관리 콘솔에 Taildrive용 템플릿이 있지만 Tailscale 자체 서버의 네트워크에서만 사용할 수 있습니다.
xfer-policy-hidden = 관리 콘솔에 이 규칙용 템플릿이 있습니다. 보려면 설정 → { $category }에서 “{ $switch }”를 켜세요.
xfer-policy-none = “{ $name }” 네트워크의 규칙을 변경할 수 있는 프로필이 없습니다
xfer-policy-how = 토큰이나 클라이언트 시크릿이 있는 Tailscale용 프로필이 필요합니다. 해당 프로필에서 “변경 허용”을 켜세요. 여기에 추가하거나 기존 프로필을 변경한 다음 이 메시지에서 선택하세요.
xfer-policy-which = 어떤 프로필이 “{ $name }” 네트워크에 속합니까?
xfer-policy-check = 프로필 “{ $profile }”이(가) “{ $name }” 네트워크에 속하는지 확인하세요. 아직 아무것도 변경되지 않았습니다.
xfer-policy-missing = 이 버전의 백그라운드 프로그램에는 Taildrive 템플릿이 없습니다

# The WebDAV proxy in the file manager
xfer-dav = 파일 관리자에서 열기
xfer-dav-open = 연결…
xfer-dav-info = Finder나 데스크톱의 파일 관리자가 위의 주소를 엽니다. 시스템은 그곳에서 연결을 끊을 때까지 공유 폴더를 서버로 표시합니다.
xfer-dav-password = 시스템이 사용자 이름과 비밀번호를 묻습니다. 위의 이름을 입력하고 여기서 복사한 비밀번호를 붙여 넣으세요. TailSocks는 어떤 프로그램에도 비밀번호를 주지 않습니다. 시스템이 저장을 제안할 수 있습니다.
xfer-dav-asked = 시스템의 질문에 답하세요
xfer-dav-closed = 먼저 위의 프록시를 여세요
xfer-dav-address = 이 주소는 이 컴퓨터의 주소가 아닙니다
xfer-dav-windows = 탐색기는 이런 주소에 비밀번호를 보내지 않습니다
xfer-dav-no-webdav = 파일 관리자에 WebDAV가 없습니다: gvfs-backends 또는 gvfs가 없습니다
xfer-dav-unknown = 이 데스크톱의 파일 관리자를 알 수 없습니다. 위의 주소를 사용하세요.

# Messages start with "ports-". Ports are text, so that no language writes
# them like an amount.
ports-title = 프록시 포트
ports-hint = 계정마다 127.0.0.1에 자체 SOCKS5와 HTTP 포트가 있습니다. 저절로 바뀌지 않습니다. 다른 것이 사용하지 않는 1024에서 65535 사이의 숫자를 입력하거나 TailSocks가 빈 포트를 선택하게 하세요. 한 번 선택하면 그대로 유지됩니다.
ports-now = SOCKS5 { $socks }, HTTP { $http }
ports-unknown = 포트를 알 수 없습니다
ports-save = 저장…
ports-free = 빈 포트 선택…
ports-wrong = 포트는 1024에서 65535 사이의 숫자여야 합니다.
ports-same = SOCKS5와 HTTP는 같은 포트 { $port }을(를) 사용할 수 없습니다.
ports-used = 포트 { $port }은(는) 계정 “{ $name }”의 것이며, 해당 계정이 중지된 동안에도 마찬가지입니다.
ports-changing = 포트를 변경하는 중입니다. 계정이 실행 중이면 다시 시작됩니다. 몇 초 걸립니다.
ports-question = “{ $name }”의 포트를 변경할까요?
ports-change = { $proxy }: { $old }, 변경 후 포트 { $port }
ports-change-free = { $proxy }: { $old }, 변경 후 TailSocks가 선택하는 다른 빈 포트
ports-restart = 계정이 한 번 다시 시작되며 프록시를 통한 모든 연결이 끊어집니다. 시작할 수 없으면 중지된 상태로 남고 이유를 알려 줍니다. 새 포트는 저장된 상태로 유지되며 다시 변경할 수 있습니다.
ports-stopped = 계정이 중지되어 있으며 시작되지 않습니다.
ports-programs = 이전 포트로 설정한 프로그램은 자동으로 따라가지 않습니다. 해당 프로그램에 새 포트를 입력하세요. 복사한 주소와 명령, 포트가 있는 SSH 설정, HTTP_PROXY 같은 변수도 포함됩니다. 다른 프로그램이 이전 포트를 받으면 그 연결을 받게 됩니다.
ports-system = 이 계정에 시스템 프록시가 켜져 있으면 이전 HTTP 포트를 유지합니다. “앱” 페이지에서 이전 설정을 되돌릴 때까지 TailSocks가 경고합니다. 그 후 새 포트로 다시 켤 수 있습니다.
ports-browser = TailSocks가 이 계정용으로 연 브라우저 창을 닫은 뒤 다시 여세요.
ports-control = 계정이 이 계정을 통해 제어 서버에 접속한다면 그곳과 저장된 프록시에서도 포트를 변경하세요.
ports-confirm = 변경

# 계정의 HTTP 프록시는 끌 수 있습니다. SOCKS5는 항상 켜져 있습니다.
http-title = HTTP 프록시
http-use = HTTP 프록시
http-use-hint = SOCKS5는 항상 켜져 있으며 기본 방법입니다. 브라우저, 시스템, 프로그램, 점검이 먼저 이것을 사용합니다. HTTP 프록시는 SOCKS5를 쓸 수 없는 프로그램(예: 프록시에 비밀번호가 있을 때의 브라우저)만을 위한 것입니다. 끄면 tailscaled는 이것 없이 시작합니다. 포트는 이 계정에 예약된 채로 남아 있다가, 다시 켜면 그대로 돌아옵니다.
http-line-on = 켜짐, 포트 { $port }
http-line-off = 꺼짐, 포트 { $port } 유지
http-line-off-new = 꺼짐
apps-http-off = 꺼짐
apps-http-off-hint = 이 계정의 HTTP 프록시가 꺼져 있습니다. SOCKS5는 항상 켜져 있습니다. 프로그램에 필요하면 설정의 '로컬 프록시'에서 HTTP 프록시를 켜세요.
apps-env-all = ALL_PROXY는 SOCKS5를 사용하며 이름도 프록시를 통해 조회합니다. 이를 무시하는 프로그램도 있습니다.
apps-env-no-http = HTTP 프록시가 꺼져 있어 HTTP_PROXY와 HTTPS_PROXY가 없습니다. 이것만 아는 프로그램에는 HTTP 프록시가 필요합니다. 설정의 '로컬 프록시'에서 켜세요.
apps-needs-http-button = HTTP 프록시 켜기
apps-browser-needs-http = 프록시에 비밀번호가 있습니다. 이 브라우저는 SOCKS5에 로그인할 수 없어 HTTP 프록시가 필요한데, 꺼져 있습니다.
apps-system-needs-http = 프록시에 비밀번호가 있습니다. 시스템에는 SOCKS5 로그인이 없어 시스템 프록시에는 계정의 HTTP 프록시가 필요한데, 꺼져 있습니다.
home-proxy-socks = SOCKS5:{ " " }{ $name }
backup-risk-http = HTTP 프록시가 켜집니다. 이 컴퓨터의 다른 포트에서 두 번째 프록시 프로토콜이 동작하며, 이를 찾은 프로그램이 사용할 수 있습니다.
apps-system-socks-note = 시스템에는 SOCKS5 프록시가 설정됩니다. 시스템의 SOCKS 설정을 무시하고 직접 연결하는 프로그램도 있습니다. 그런 프로그램에는 브라우저 프로필이나 터미널 설정을 사용하세요.
more-open-http-off = 이 계정의 HTTP 프록시가 꺼져 있어 열 것이 없습니다. 위에서 켜세요.

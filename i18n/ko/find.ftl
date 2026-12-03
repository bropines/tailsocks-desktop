# Messages start with "find-".
find-read-as = “{ $query }” 검색 결과
find-closest = 정확히 일치하는 항목이 없습니다. 가장 비슷한 항목:

# What people type to find a setting: "find-" and then the message of its
# title, or of the title of its category. Other names, short forms, the problem
# it solves, typical values. It is a list with commas, and an entry can have
# several words. The words of the title need not be repeated. The lists of all
# languages are always searched.

# Without these little words, "how do I change the port" is "port".
find-little-words = 어떻게, 어떡해, 하는, 하려면, 방법, 바꾸기, 바꾸려면, 변경, 설정, 설정하기, 켜기, 끄기, 사용, 사용하기, 찾기, 원해요, 필요, 제발, 옵션, 항목, 을, 를, 은, 는, 이, 가, 의, 에, 에서, 도, 와, 과, 좀

find-settings-look = 모양, 디자인, 스타일, 화면, 꾸미기, 외관, 개인화
find-home-view = 대시보드, 레이아웃, 타일, 휴대폰 보기, 클래식, 메인 화면
find-home-edit-title = 메인 화면, 홈 화면, 숨기기, 표시, 블록, 카드, 타일, 배치, 열, 꾸미기, 되돌리기, 복원
find-home-mac-style = macOS 모양, 애플 스타일, 기본 모양, 모서리
find-home-transparency = 반투명, 흐림, 블러, 유리, 투명, 아크릴
find-home-back = 마이카, 아크릴, 배경, 블러, 투명 창, 불투명
find-home-tint = 불투명도, 패널 투명도, 레이어, 농도, 어둡게
find-home-titlebar = 캡션, 창 테두리, 스냅 레이아웃, 최소화, 최대화, 닫기 단추, 장식
find-general-language = 언어, 로캘, 한국어, 영어, 번역, 언어 바꾸기, language
find-general-theme = 다크 모드, 라이트 모드, 야간 모드, 어두운 테마, 밝은 테마, 시스템 테마, 낮, 밤
find-general-scale = 글꼴 크기, 글자 크기, 확대, 크게, 작게, 큰 글씨, 밀도, 화면 크기
find-look-icon = 로고, 아이콘 변경, 독 아이콘, 작업 표시줄 아이콘, 프로그램 아이콘

find-settings-account = 프로필, 로그인, 노드, 계정 설정
find-settings-name = 계정 이름 변경, 프로필 이름, 라벨
find-settings-hostname = 호스트 이름, 이름 변경, 컴퓨터 이름, 노드 이름, 기기 이름
find-settings-logout-title = 로그아웃, 초기화, 잊기, 노드 키 삭제, 다시 로그인
find-console-title = cli, 명령줄, 콘솔, 셸, tailscale status, 소켓, 터미널 명령

find-settings-connection = 네트워크, 연결
find-settings-routes = 서브넷, 경로 수락, 서브넷 라우터, 노드 뒤의 LAN 접근, 경로
find-settings-shields = shields up, 방화벽, 인바운드, 들어오는 연결, 개인정보 보호
find-more-watch = taildrop, 파일 전송, 이름 충돌, 전송 중단, 보낸 기기 오프라인
find-networks = 허용 네트워크, 예외, 출구 노드 우회, 분할, 로컬 네트워크, 서브넷, cidr, 다른 VPN, netbird, 킬 스위치 예외

find-offers-title = 공유, 광고, 제공, tailnet에 제공
find-offers-exit = 출구 노드 되기, 인터넷 공유, 출구 노드 광고, VPN 서버로 쓰기, 출구 노드 역할
find-offers-routes = 서브넷 라우터, LAN 공유, 서브넷 공개, cidr, 192.168, 경로 광고
find-offers-connector = 커넥터, saas, 도메인 라우팅
find-offers-ssh = ssh, 셸, 터미널, 원격 셸, sftp, scp, 명령줄
find-offers-tags = 태그, ACL 태그, tag:, 태그 광고, 접근 제어
find-offers-posture = 자세, 컴플라이언스, 일련번호, 시리얼 번호, 조직 점검, 기기 점검, mac 주소
find-offers-relay = 피어 릴레이, 릴레이 서버, udp 릴레이, 릴레이 포트, 포트 포워딩, derp 대안

find-settings-protection = 보안, 개인정보 보호, 누출 방지
find-protection-kill-switch = 킬스위치, 누출, IP 누출, DNS 누출, 실제 주소, 트래픽 차단, 출구 노드 보호, 실패 시 차단
find-protection-kill-dns = DNS 대체, 직접 DNS, DNS 누출, 출구 노드 DNS, DNS 안 됨, 킬 스위치 DNS
find-protection-kill-cgnat = cgnat, 100.64, 통신사, 다른 네트워크, 킬 스위치 예외
find-protection-kill-search = 검색 도메인, 접미사, 짧은 이름, 회사 도메인, DNS 누출
find-more-lan = lan, 프린터, nas, 공유기, 크롬캐스트, 출구 노드 사용 시 로컬 기기
find-more-exit-auto = 출구 노드 오프라인, 대체, 직접 연결, 출구 노드 우회, 자동
find-protection-password = 암호, 비밀번호, 프록시 인증, 인증, 비밀, 로그인, 사용자, 사용자 이름, 자격 증명
find-drive-guard-redirects = webdav, taildrive, 리디렉션, 위치, 302, 공유 폴더 프록시
find-drive-guard-pages = webdav, taildrive, csp, 콘텐츠 보안 정책, html, 스크립트, javascript, 공유 폴더

find-settings-proxies = 프록시, socks, socks5, http 프록시, 리스너, 127.0.0.1, localhost, 루프백, nekobox, v2ray, sing-box, 앱용 프록시
find-ports-title = 포트, socks 포트, http 포트, 수신 주소, 바인드, 127.0.0.1, 포트 변경, 프록시 주소, 포트 사용 중
find-lan-title = lan, 집 네트워크, 와이파이, tv, 휴대폰, 집의 다른 기기, 네트워크용 프록시, 모든 인터페이스에서 수신, 바인드 주소
find-lan-auth-delay = 비밀번호 지연, 무차별 대입, 속도 제한, 잘못된 비밀번호, lan 프록시 비밀번호
find-more-open-socks = 프록시 공유, 다른 기기용 socks5, 공개, 프록시 원격 접근
find-more-open-http = 프록시 공유, https 프록시, 다른 기기용 http, 공개, tv용 프록시
find-more-udp = udp associate, udp 비밀번호
find-more-strict = 엄격 모드, 방화벽, 포트 차단, 인바운드, localhost 서비스
find-more-ports = 허용 포트, 포트 예외, 5555
find-more-stop = 실패 시 차단, 비상 정지, 계정 중지, 노출된 포트

find-settings-dns = 리졸버, 네임서버, 이름 확인, 도메인 이름, 분할 DNS, 100.100.100.100
find-more-dns = DNS 수락, tailnet 이름, 짧은 이름, ts.net, 호스트 이름
find-control-dns = 대체 DNS, 8.8.8.8, 1.1.1.1, 업스트림 DNS, doh, DNS over HTTPS, 보안 DNS, 암호화 DNS, 구글 DNS, 클라우드플레어
find-control-doh = doh, dns over https, adguard, nextdns, 보안 dns, 암호화 dns, socks5h, 분할 dns, magicdns
find-control-rescue = DNS 복구, 대체, 우회, 필터, nextdns, pihole, pi-hole, adguard, DNS 누출, servfail, refused
find-control-dns-direct = DNS 개인정보 보호, 직접 DNS, socks5 DNS
find-control-no-system-proxy = winhttp, 시스템 프록시, windows 프록시, 프록시 무시
find-filter-title = nextdns, pihole, pi-hole, 광고 차단, 애드블록, 광고, 필터링, 차단 목록, 필터용 DNS 서버, socks5h
find-dnsb-on = dns 서버, 로컬 dns, dns 브리지, 프로그램용 dns, 127.0.0.1:1053, 1053, 다른 프로그램용 magicdns, tailnet 이름 확인, udp 와 tcp
find-dnsb-account = dns 브리지 계정, 이름을 확인하는 계정, 계정의 리졸버
find-dnsb-address = dns 브리지 주소, 수신 주소, 바인드, 127.0.0.1, localhost, lan용 dns, dns 공개
find-dnsb-port = dns 포트, 1053, 포트 53, 수신 포트, 포트 사용 중

find-settings-bypass = 검열, 차단, 차단됨, 검열 우회, 차단 해제, 우회, 방화벽, 제한된 네트워크, 연결 안 됨, 로그인 안 됨, 만리방화벽, 화이트리스트
find-control-proxy = 로그인용 프록시, 업스트림 프록시, tailscale용 프록시, 로그인 안 됨, headscale, 조정 서버 차단, 프록시 링크 가져오기, 호스트, 포트, 사용자 이름, 비밀번호
find-setup-presets = 프록시 프리셋, 프록시 목록, 템플릿, 즐겨찾는 프록시
find-more-port = 포트 80, https만, tls, 제어 연결, http 차단, 방화벽
find-byedpi = dpi, dpi 우회, desync, goodbyedpi, zapret, anti-dpi, sni, 전략, split, fake, disorder
find-byedpi-program = ciadpi, ciadpi 경로, 실행 파일
find-cache-use = 오프라인 시작, 네트워크 맵 캐시, 서버 없이 시작, 캐시된 맵, 제어 서버 연결 불가, 오프라인 작동
find-cache-clear = 캐시 지우기, 캐시 삭제, 네트워크 맵 초기화, 캐시 비우기

find-lock-title = tka, 노드 서명, 서명 키, 신뢰 키, 잠금, 노드 키
find-lock-state = tka, 서명, 노드 서명, 서명 키, 신뢰 키, 잠김

find-managed-title = 원격 제어, 휴대폰으로 제어, 원격 관리, 페어링
find-managed-on = 원격 제어, 휴대폰으로 이 컴퓨터 제어, 휴대폰 페어링, 페어링 코드, 포트 28115
find-managed-guests = 다른 사람의 휴대폰, 게스트, 휴대폰에서 출구 노드 선택
find-managed-full = 전체 접근, 휴대폰에서 이 컴퓨터를 출구 노드로 제공, 원격 권한
find-managed-end = 원격 제어 중지, 모든 휴대폰 연결 해제, 모두 페어링 해제, 모두 취소, 내보내기

find-settings-background = 유지, 연결 유지, 자동 실행
find-general-login = 자동 시작, 부팅, 시작 프로그램, 부팅 시 시작, 시작할 때 실행, 재부팅 후, 로그인 항목
find-general-login-hidden = 최소화, 숨김, 트레이에서 시작, 창 없음, 메뉴 막대
find-general-notifications = 알림, 경고, 토스트, 메시지, 방해 금지

find-hot-title = 단축키, 전역 단축키, 키 조합, 키 바인딩, 키보드, 키로 연결
find-traypop-quick = 빠른 설정, 빠른 전환, 트레이 타일, 팝오버, 메뉴 막대 스위치
find-sysi-title = 통합, 컨텍스트 메뉴, 파일 관리자, 탐색기, 파인더
find-sysi-links = url 스킴, 프로토콜, 딥 링크, 링크 기본 앱, 레지스트리
find-sysi-menu = 컨텍스트 메뉴, 오른쪽 클릭, 우클릭, 탐색기, taildrop, 추가 옵션 표시, 레지스트리
find-sysi-send-to = 탐색기, sendto, 바로 가기, 여러 파일, taildrop
find-sysi-finder = 서비스, 빠른 동작, 컨텍스트 메뉴, 오른쪽 클릭, taildrop
find-sysi-linux = nautilus, nemo, caja, dolphin, thunar, 스크립트, 컨텍스트 메뉴, 오른쪽 클릭, taildrop, desktop 파일

find-settings-updates = 새 버전, 릴리스, 다운로드
find-updates-on-launch = 업데이트 확인, 새 버전, github 릴리스, 자동 업데이트
find-updates-betas = 사전 릴리스, 테스트 버전, 베타 채널, 실험적
find-updates-route = 프록시, GitHub 경로, 업데이트 확인, socks5, http 프록시, 직접, 시스템 프록시, 계정 프록시
find-tray-stop-all = 종료, 나가기, 모두 끄기, 업데이트 준비, 완전히 끝내기
find-general-show-news = 변경 내역, 릴리스 노트, 업데이트 내용, 소식
find-general-about = 버전, 라이선스, 제작자, 소스 코드, github

find-backup-title = 백업, 새 컴퓨터로 이전, 마이그레이션, 설정 복사
find-backup-export = 백업, 설정 저장, json, 설정 공유, 파일로 내보내기
find-enc-create = 전체 백업, 암호화, 비밀번호로
find-enc-open = 백업 열기, 계정 복구
find-backup-import = 복원, 설정 불러오기, json, 복구, 새 컴퓨터

find-settings-diagnostics = 디버그, 문제 해결, 버그 보고, 문제, 작동 안 함, 로그, 저널, netcheck, 보고서, 이슈
find-more-restarts = 재연결, 시도, 재시도, 재시작 제한, 워치독, 계속 충돌, 복구
find-extra-title = 플래그, tailscale up, 명령줄 플래그, 사용자 지정 플래그, 고급 옵션, 추가 인수

find-settings-tun = vpn, vpn 모드, 컴퓨터 전체, 모든 앱, 모든 트래픽, 시스템 전체, wintun, utun

find-exp-title = 실험, 선택 기능, 숨겨진 기능, 기능 플래그, 실험실
find-exp-share = serve 표시, funnel 표시, 서비스 표시, 인증서 표시
find-exp-offer = 출구 노드 제공 표시, 서브넷 제공 표시, ssh 서버 표시, 릴레이 서버 표시
find-exp-tailcat = 고양이, 터널, tailcat 표시
find-exp-admin = 관리 콘솔, headscale 관리, 관리 표시
find-admin-title = 관리 콘솔, headscale 관리, 관리 표시
find-exp-remote = 안드로이드 원격 제어, 관리 표시, tv 관리
find-exp-byedpi = byedpi 표시
find-exp-lock = 서명 표시
find-exp-extra = 추가 인수 표시
find-exp-webdav = webdav 표시, taildrive 마운트
find-exp-tv = tv 로그인 표시, 텔레비전, qr
find-exp-folders = 공유 폴더 표시, 폴더 공유
find-exp-lan = 로컬 네트워크 접근 표시, lan
find-exp-managed = 휴대폰으로 관리 표시, 이 컴퓨터 원격 제어
find-exp-agents = AI 에이전트 표시, mcp 표시

find-agents-title = ai, 인공지능, llm, claude, codex, cursor, gemini, chatgpt, 어시스턴트
find-agents-state = mcp 서버, ai 접근, 에이전트 접근, claude
find-agents-new = mcp 토큰, api 토큰, 새 에이전트, claude 연결, 에이전트 수준, 권한
find-agents-end = 모든 토큰 취소, ai 접근 종료, 에이전트 차단, mcp 끄기
find-agents-snippet = mcp 설정, mcp json, claude desktop 설정, mcp 설정하기, mcp 점검
find-managed-port = 포트 28115, 포트 닫기, 원격 관리 포트, 페어링된 기기
find-exp-tun = tun 표시, vpn 모드, vpn 표시, 컴퓨터 전체

# Messages start with "routes-".
routes-title = 라우팅 확인
routes-line = 트래픽과 DNS가 실제로 가는 곳
routes-hint = 시스템이 알려 주는 경로, DNS, 프록시 정보를 읽기 전용 명령으로 확인합니다. 아무것도 변경하거나 전송하지 않으며 특별한 권한도 필요 없습니다. 읽지 못한 항목은 정상이 아니라 '알 수 없음'으로 표시됩니다.
routes-copy = 텍스트로 복사
routes-copy-hint = 보고서에 쓸 수 있도록 이 내용을 모두 텍스트로 복사합니다. 공개 주소와 이름 같은 개인 정보는 가려집니다. 공유하기 전에 내용을 확인하세요.
routes-copy-button = 복사

routes-verdicts = 요약
routes-verdict-hint = 아래의 사실로 판단한 것입니다.
routes-v-all-tun = 모든 트래픽이 Tailscale 인터페이스({ $subject })를 지납니다
routes-v-part-tun = 트래픽의 일부만 Tailscale 인터페이스({ $subject })를 지납니다
routes-v-tailnet-only = 테일넷 주소만 Tailscale을 지납니다({ $subject })
routes-v-proxy-only = 프록시를 쓰는 앱만 Tailscale을 지납니다
routes-v-other-vpn = 다른 VPN이 기본 경로를 가지고 있습니다({ $subject })
routes-v-no-route = 이 컴퓨터에는 인터넷으로 가는 경로가 없습니다
routes-v-routes-unknown = 트래픽이 가는 곳을 알 수 없습니다
routes-v-dns-leak = 모든 트래픽이 Tailscale을 지나는 동안에도 DNS가 { $subject }(으)로 새어 나갈 수 있습니다
routes-v-dns-tailnet = 모든 DNS 서버에 Tailscale을 통해 도달합니다
routes-v-dns-system = DNS가 네트워크의 서버({ $subject })로 갑니다
routes-v-dns-unknown = DNS가 가는 곳을 알 수 없습니다
routes-v-new = 알 수 없음: { $code }

routes-ways = 경로
routes-ways-hint = 각 주소의 인터페이스와 게이트웨이는 시스템이 자체 테이블과 규칙으로 고릅니다. 이 주소들로는 아무것도 전송하지 않습니다. 'Tailscale'은 인터페이스에 Tailscale 주소가 있다는 뜻입니다. '다른 VPN처럼 보임'은 두 지점을 잇거나 VPN 인터페이스 이름을 가졌다는 뜻입니다. 이더넷인 척하는 VPN은 찾지 못합니다.
routes-default = 기본 경로, { $family }
routes-public = 인터넷, { $family }
routes-range = 테일넷 주소 { $range }
routes-peer = 테일넷의 기기 { $address }
routes-magicdns = MagicDNS 100.100.100.100
routes-resolver = DNS 서버 { $address }
routes-none = 경로 없음
routes-via = 게이트웨이 { $gateway }
routes-mark-tailscale = Tailscale
routes-mark-vpn = 다른 VPN처럼 보임
routes-mark-scoped = 인터페이스를 고르는 앱만

routes-dns = DNS
routes-dns-hint = 시스템이 이름을 물어보는 서버를 시스템의 순서대로 보여 줍니다. 동시에 물어볼 수도 있고, 앱이 자체 DNS를 쓸 수도 있습니다.
routes-dns-all = 모든 이름용 서버
routes-resolver-n = 서버 { $n }
routes-magic = MagicDNS
routes-magic-hint = 100.100.100.100이 시스템 서버에 포함되어 있는지 보여 줍니다.
routes-magic-default = 모든 이름에 사용
routes-magic-split = 일부 이름에만 사용
routes-magic-no = 사용 안 함
routes-search = 검색 도메인
routes-rules = 도메인별 DNS
routes-rules-hint = 분할 DNS 또는 NRPT 규칙: 이 도메인의 이름은 이 서버로 갑니다.

routes-proxy = 프록시
routes-proxy-hint = 시스템 또는 이 프로그램의 환경이 지정한 프록시입니다. 앱이 쓸지는 앱에 달려 있습니다. 비밀번호는 가려집니다.
routes-proxy-none = 설정된 프록시 없음
routes-rule = 경로 테이블 규칙
routes-rule-hint = wg-quick 등이 추가하는, 경로 테이블을 고르는 Linux 규칙입니다. 기본 3개는 제외했습니다.

routes-read = 정보의 출처
routes-read-title = 시스템 도구
routes-read-ok = { $count }개 모두 읽었습니다
routes-read-bad = 읽지 못한 출처: { $count }개
routes-read-hint = 읽지 못한 부분 때문에 위의 정보는 불완전합니다.

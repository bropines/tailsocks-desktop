# Messages start with "filter-". They help with DNS filters of other makers,
# only in proxy mode.
filter-title = AdGuard 같은 DNS 필터
filter-tailscale = 프록시가 Tailscale DNS를 사용합니다
filter-doh = 프록시가 지정한 DNS-over-HTTPS 서버를 사용합니다
filter-unknown = 프록시가 어떤 DNS를 사용하는지 지금은 알 수 없습니다

filter-names = 계정의 프록시는 프로그램이 넘겨주는 이름을 Tailscale DNS 또는 지정한 DNS-over-HTTPS 서버(설정 → DNS)로 조회하며, 이 컴퓨터의 DNS는 사용하지 않습니다. 그래서 이 컴퓨터에 설정한 필터는 이 이름들을 받지 못합니다. 필터링하려면 그곳에 필터의 DNS-over-HTTPS 주소를 입력하세요.
filter-programs = 일부 프로그램은 스스로 이름을 조회한 다음에야 프록시를 사용합니다. 이 컴퓨터의 필터는 보통 tailnet의 이름을 모릅니다. 그러므로 프록시가 조회하게 하세요. SOCKS5에서는 흔히 socks5h 또는 “프록시를 통한 DNS”라고 하며, HTTP 프록시에서는 기본 동작입니다. 프록시가 없으면 이 모드에서는 tailnet 주소에 접근할 수 없으므로 주소만으로는 도움이 되지 않습니다.
filter-server = 프록시 모드에서 TailSocks는 이 컴퓨터에 필터에 입력할 수 있는 DNS 서버가 없으며 시스템의 DNS도 바꾸지 않습니다.
filter-loop = 필터가 자신의 연결을 TailSocks의 프록시로 보낸다면 그 필터에서 tailscaled를 제외하세요. 그렇지 않으면 tailscaled의 연결이 다시 자신의 프록시로 들어갈 수 있습니다.
filter-tailnet = 필터가 Pi-hole처럼 tailnet의 DNS 서버라면, DNS-over-HTTPS 서버를 지정하지 않은 한 100.100.100.100에 묻는 프로그램처럼 프록시도 이를 사용합니다. 필터 없이 예비 DNS가 답하지 않도록 위의 “tailnet의 DNS가 응답하지 않을 때 사용”을 끄세요.

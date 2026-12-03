# Messages start with "networks-", and the title is "networks".

networks = 킬 스위치를 통과하는 네트워크
networks-hint = 킬 스위치가 켜져 있으면 NetBird 같은 다른 VPN과 로컬 네트워크는 이 계정의 프록시를 통해 접근할 수 없을 수 있습니다. 여기서 허용한 네트워크로의 연결은 출구 노드가 작동하는 동안에도 출구 노드를 거치지 않고 직접 나갑니다. 저절로 허용되는 것은 없습니다.
networks-off-hint = 네트워크가 속한 VPN이 꺼져 있으면 그 주소로의 연결은 일반 네트워크로 갑니다. 그곳에서는 다른 사람이 이 주소를 가지고 있을 수 있습니다.
networks-first-hint = tailnet 기기의 주소와 이 계정이 사용하는 서브넷은 항상 tailnet으로 갑니다. 계정이 이를 알기 전까지는 아무것도 허용되지 않습니다.
networks-dns-hint = 허용된 네트워크의 DNS 서버에도 직접 문의하지만 HTTPS로는 하지 않습니다. 출구 노드가 선택되어 있는 동안에는 공개 이름과 tailnet이 직접 보내는 이름만 전달됩니다.
networks-allowed = 허용된 네트워크
networks-none = 네트워크 없음
networks-count = 킬 스위치 통과: { $count }
networks-remove = 제거
networks-allow = 허용

networks-found = 다른 VPN의 네트워크
networks-search = 네트워크 검색
networks-search-hint = 이더넷처럼 보이는 VPN, 공개 네트워크, 개별 주소는 검색하지 않습니다. 찾은 것이 저절로 허용되지는 않습니다.
networks-found-none = 다른 네트워크를 찾지 못했습니다
networks-found-error = 모두 찾지는 못했습니다: { $reason }
networks-not-connected = 알 수 없음: 연결이 없습니다
networks-unclear = 응답에서 네트워크를 읽을 수 없었습니다.
networks-again = 다시 찾기
networks-program = { $program }, 인터페이스 { $interface }. 프로그램은 실행 중인 것과 인터페이스를 보고 추측한 것입니다.
networks-interface = 인터페이스 { $interface }.

# Each warning in a few words, and as a whole
networks-tailnet-short = tailnet 주소
networks-tailnet = tailnet의 주소가 들어 있습니다. 이 주소는 여전히 다른 네트워크가 아니라 tailnet으로 갑니다: { $what }
networks-tailnet-unknown-short = tailnet 주소: 알 수 없음
networks-tailnet-unknown = tailnet의 주소가 들어 있는지 알 수 없습니다.
networks-public-short = 인터넷 주소
networks-public = 인터넷 주소가 들어 있습니다. 해당 주소의 소유자에게는 출구 노드가 아니라 이 컴퓨터의 주소가 보입니다.
networks-dns-short = 계정의 DNS 서버
networks-dns = 계정의 다음 DNS 서버가 들어 있습니다: { $servers }. 계정이 이 서버에 문의하면 서버와 중간 네트워크가 이름과 이 컴퓨터의 주소를 볼 수 있습니다.
networks-cgnat-short = 100.64.0.0/10 전체가 이미 허용되어 있습니다
networks-cgnat = “보호”가 tailnet을 제외한 100.64.0.0/10 전체를 이미 허용합니다. 개별 네트워크만 허용하려면 이를 끄세요.

networks-add = 다른 네트워크
networks-add-hint = 예: 집 네트워크 192.168.1.0/24

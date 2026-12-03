# Messages start with "offers-".
offers-title = 다른 기기용
offers-title-line = 출구 노드, 서브넷, 태그
offers-approval-hint = 네트워크 규칙이 자동으로 승인하지 않는 한 제어 서버에서 네트워크 관리자도 이를 승인해야 합니다. 그 전에는 아무도 사용할 수 없습니다.
offers-approval-unknown = 승인되었는지 알 수 없습니다
offers-waiting = 관리자의 승인을 기다리는 중
offers-approved = 서버가 승인함
offers-tun-hint = TUN에는 자체 설정이 있으며 이 설정은 TUN 설정을 바꾸지 않습니다. TUN이 켜져 있는 동안 이 기기들의 연결은 이 컴퓨터의 다른 프로그램과 마찬가지로 TUN 경로를 따릅니다.
offers-shields = 들어오는 연결이 차단됨
offers-shields-line = 제공하는 항목을 지금은 사용할 수 없습니다
offers-shields-hint = 설정의 “연결”에서 들어오는 연결을 다시 허용하기 전에는 아무도 출구 노드, 서브넷, 앱 커넥터, SSH를 사용할 수 없습니다. 릴레이는 이 설정과 무관합니다.

# The internet and networks
offers-traffic = 인터넷 및 네트워크
offers-exit = 인터넷 제공
offers-exit-hint = 이 컴퓨터가 출구 노드가 됩니다. 네트워크 규칙이 허용하면 기기가 이 컴퓨터를 선택하여 인터넷을 사용할 수 있습니다.
offers-exit-used = 여기서 출구 노드가 선택되어 있습니다
offers-routes = 제공하는 서브넷
offers-routes-hint = 다른 기기가 이 컴퓨터를 통해 접근할 수 있는 네트워크입니다. 예: 192.168.1.0/24, 10.0.0.0/8. 쉼표로 구분하세요. 비어 있으면 아무것도 제공하지 않습니다.
offers-routes-self-hint = 이 컴퓨터가 그런 네트워크에 주소를 가지고 있으면 다른 포트가 tailnet에 닫혀 있어도 기기가 그 주소로 이 컴퓨터의 프로그램에 접근할 수 있습니다.
offers-routes-waiting = 아직 승인되지 않음: { $networks }
offers-connector = 앱 커넥터
offers-connector-hint = 기기가 이 컴퓨터를 통해 특정 웹사이트와 서비스에 접근합니다. 관리자가 네트워크 규칙에서 도메인을 선택합니다. tailscaled가 해당 주소를 자동으로 추가합니다. Headscale은 지원하지 않을 수 있습니다.
offers-connector-off-hint = 끄면 이 컴퓨터가 제공하는 개별 주소가 직접 입력한 것을 포함해 모두 철회됩니다. 다른 서브넷은 유지됩니다.
offers-connector-mac = Tailscale은 macOS에서 이를 공식적으로 지원하지 않습니다. 느리거나 불안정할 수 있습니다.
offers-connector-learned = 개별 주소: { $count }

# This computer
offers-access = 이 컴퓨터
offers-ssh = Tailscale SSH 서버
offers-ssh-hint = 사람들이 비밀번호나 SSH 키 없이 이 컴퓨터에 로그인하여 명령줄을 사용할 수 있습니다. 누가 가능한지는 네트워크의 SSH 규칙이 결정합니다. TailSocks를 실행하는 사용자로만 로그인할 수 있습니다.
offers-ssh-port-hint = 이 컴퓨터의 tailnet 주소에서 22번 포트를 사용하므로 그곳에서는 다른 SSH 서버에 접근할 수 없습니다. 다른 포트를 tailnet에 닫아도 이 포트는 닫히지 않습니다. 들어오는 연결을 차단하면 닫힙니다.
offers-ssh-refused-hint = 네트워크가 SSH를 더 이상 허용하지 않으면 서버를 끌 때까지 tailscaled가 이 계정의 설정을, 출구 노드도 포함해 전혀 변경하지 않습니다. 계정은 언제든 중지할 수 있습니다.
offers-ssh-on = 다른 사람이 { $user }(으)로 로그인할 수 있습니다
offers-ssh-refused = 네트워크가 허용하지 않으므로 끄세요
offers-user-unknown = TailSocks를 실행하는 사용자
offers-tags = 이 기기의 태그
offers-tags-hint = 네트워크 규칙은 태그로 기기가 할 수 있는 일을 정할 수 있습니다. 태그가 있는 기기는 어느 사용자의 것도 아닙니다. 쉼표로 구분하세요. 예: server, tag:home. 관리자가 사용자에게 이 태그를 허용해야 합니다.
offers-tags-login-hint = 규칙이 변경을 허용하지 않으면 Tailscale 서버가 로그인을 종료하며 다시 로그인해야 합니다. 모든 태그를 제거할 때도 마찬가지입니다. Headscale은 새 태그를 다음 로그인 때에만 사용할 수 있습니다.
offers-tags-same = 기기에 이 태그가 있습니다
offers-tags-none = 서버가 아직 부여하지 않았습니다
offers-tags-now = 기기의 현재 태그: { $tags }
offers-posture = 이 컴퓨터에 대한 데이터 보고
offers-posture-hint = 제어 서버가 이 컴퓨터의 일련번호와 네트워크 어댑터의 MAC 주소를 요청할 수 있습니다. 관리자는 이를 네트워크 규칙에서 사용할 수 있습니다. Tailscale은 기기 점검에 이 설정이 필요하며 Headscale은 지원하지 않을 수 있습니다.

# The relay
offers-relay-title = 다른 기기 간 연결
offers-relay = 다른 기기용 릴레이
offers-relay-hint = 두 기기가 직접 연결할 수 없으면 이 컴퓨터를 통해 데이터를 보낼 수 있습니다. 데이터는 암호화되어 있어 이 컴퓨터가 읽을 수 없습니다. 이 컴퓨터의 모든 네트워크에서 UDP 포트가 열립니다. 방화벽이나 공유기가 여전히 차단할 수 있습니다.
offers-relay-rules-hint = 네트워크 규칙이 기기가 이 릴레이를 사용하도록 허용해야 합니다. Headscale은 지원하지 않을 수 있습니다.
offers-relay-refused = 제어 서버가 허용하지 않습니다
offers-relay-addresses = 다음에서도 접근 가능: { $addresses }
offers-relay-port = 릴레이의 UDP 포트
offers-relay-port-hint = 0에서 65535까지입니다. 0이면 매번 새로운 임의의 빈 포트입니다. 비어 있으면 릴레이가 꺼집니다.

# The questions
offers-ask-account = 계정: { $name }
offers-ask-offer = 제공
offers-ask-on = 켜기
offers-ask-change = 변경
offers-ask-direct = 이 기기들의 연결은 이 컴퓨터에서 직접 나가며 이 컴퓨터의 주소를 사용합니다. 여기서 선택한 출구 노드와 킬 스위치를 거치지 않습니다. 사용자의 연결은 바뀌지 않습니다.
offers-ask-exit = 이 컴퓨터를 통해 인터넷을 제공할까요?
offers-ask-exit-text = 승인 후 네트워크 규칙이 허용하면 이 계정의 tailnet에 있는 기기가 이 컴퓨터를 통해 인터넷을 사용할 수 있습니다. 웹사이트에는 이 컴퓨터의 주소가 보입니다. 이 컴퓨터의 로컬 네트워크는 서브넷으로 함께 제공할 때만 접근할 수 있습니다.
offers-ask-routes = 이 서브넷을 제공할까요?
offers-ask-routes-text = 새 값: { $value }. 승인 후 네트워크 규칙이 허용하면 이 계정의 tailnet에 있는 기기가 이 컴퓨터를 통해 그곳의 모든 것에 접근할 수 있습니다. 이 컴퓨터가 그곳에 주소를 가지고 있으면 다른 포트가 tailnet에 닫혀 있어도 이 컴퓨터의 프로그램도 포함됩니다.
offers-ask-connector = 앱 커넥터를 켤까요?
offers-ask-connector-text = 네트워크 규칙이 허용하면 이 계정의 tailnet에 있는 기기가 관리자가 선택한 도메인에 이 컴퓨터를 통해 접근할 수 있습니다. tailscaled가 해당 주소를 자동으로 제공하며 관리자는 언제든 도메인을 변경할 수 있습니다. 해당 서비스에는 이 컴퓨터의 주소가 보입니다. 커넥터를 끄면 직접 입력한 것을 포함해 모든 개별 주소가 철회됩니다.
offers-ask-ssh = 다른 사람이 SSH로 로그인하게 할까요?
offers-ask-ssh-text = 이 계정의 tailnet SSH 규칙이 허용하는 사람은 누구나 비밀번호나 키 없이 { $value }(으)로 로그인할 수 있습니다. 해당 사용자가 할 수 있는 일을 할 수 있습니다. TailSocks 키와 비밀번호를 포함한 파일을 읽고 변경하고, 프로그램을 실행하고, 해당 사용자의 네트워크를 사용할 수 있습니다. 관리자는 언제든 이 규칙을 변경할 수 있습니다. 들어오는 연결이 차단되어 있는 동안에는 아무도 로그인할 수 없습니다. 다른 포트가 닫혀 있어도 서버가 tailnet에서 22번 포트를 사용합니다.
offers-ask-tags = 태그를 변경할까요?
offers-ask-tags-text = 태그: { $value }. 태그가 있는 기기는 어느 사용자의 것도 아니므로 다른 규칙이 적용됩니다. 예를 들어 누가 연결할 수 있는지, 무엇에 접근할 수 있는지가 달라집니다. 규칙이 변경을 허용하지 않으면 서버가 로그인을 종료할 수 있습니다. 그러면 다시 로그인할 때까지 tailnet을 통한 연결이 중단됩니다. 출구 노드와 킬 스위치가 보호하지 않는 한 프로그램이 직접 연결할 수 있습니다.
offers-ask-no-tags-text = 모든 태그가 제거됩니다. 그러면 Tailscale 서버가 로그인을 종료하며 다시 로그인할 때까지 tailnet을 통한 연결이 중단됩니다. 출구 노드와 킬 스위치가 보호하지 않는 한 프로그램이 직접 연결할 수 있습니다.
offers-ask-posture = 이 컴퓨터에 대한 데이터를 보고할까요?
offers-ask-posture-text = 그러면 이 계정의 제어 서버가 이 컴퓨터의 일련번호와 네트워크 어댑터의 MAC 주소를 요청할 수 있습니다. 이 값들은 변하지 않으며 이 컴퓨터를 식별합니다. 이 설정은 끌 수 있지만 서버가 이미 받은 데이터를 보관할 수 있습니다.
offers-ask-relay = 릴레이를 켤까요?
offers-ask-relay-text = UDP 포트 { $value }이(가) 이 컴퓨터의 모든 네트워크에서 열리며, 인터넷에서 접근할 수 있다면 인터넷에도 열립니다. 0이면 임의의 빈 포트입니다. 이 계정의 tailnet 규칙이 허용하는 기기가 이 릴레이를 통해 서로 암호화된 데이터를 보낼 수 있으며 사용자의 연결을 사용합니다. 기기는 이 컴퓨터의 주소를 알게 됩니다. 주소를 찾기 위해 tailscaled가 출구 노드를 거치지 않고 네트워크의 릴레이 서버에 직접 문의합니다.

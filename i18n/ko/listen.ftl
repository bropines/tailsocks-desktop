# Messages start with "listen-".
listen-title = 프로그램의 포트
listen-line = 클릭한 뒤에만 확인합니다
listen-hint = 이 컴퓨터의 프로그램이 연결을 기다리는 TCP 포트를 찾습니다. localhost에서만 대기하는 것도 포함합니다. 프록시 모드에서 tailscaled는 연결을 127.0.0.1로 전달합니다. 포트에 연결을 열지 않으며 아무것도 바꾸지 않습니다. UDP는 찾지 않으므로 그쪽에는 여전히 접근 가능한 것이 있을 수 있습니다.
listen-reach = “열림”은 이 계정의 설정이 허용하는 것입니다. 어떤 기기가 연결할 수 있는지는 tailnet의 규칙이 정합니다. Serve가 같은 포트를 쓰면 그 기기들은 대신 Serve가 공유하는 것에 접근합니다. 로컬 네트워크에 대해서는 아무것도 알려 주지 않습니다.
listen-look = 확인
listen-found = TCP 포트: { $count }
listen-no-program = 프로그램을 알 수 없음
listen-open = 규칙에 따라 tailnet에 열림
listen-maybe = 열림, 들어오는 연결이 차단되지 않은 경우
listen-blocked = 들어오는 연결이 차단됨
listen-closed = tailnet에 닫힘
listen-incomplete = 시스템이 다른 사용자의 포트를 보여 주지 않습니다

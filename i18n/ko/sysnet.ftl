# Messages start with "sysnet-".
sysnet-title = 이 컴퓨터의 네트워크
sysnet-line = 시스템의 경로와 DNS
sysnet-hint = 시스템이 스스로에 대해 알려주는 내용을 읽습니다. 아무것도 변경하거나 보내지 않으며 특별한 권한이 필요 없습니다. 무언가 작동하지 않는 이유는 알려주지 않습니다.

sysnet-ways = 인터넷으로의 새 연결
sysnet-tunnel = VPN과 같음: { $names }
sysnet-normal = VPN과 다름: { $names }
sysnet-mixed = 인터넷의 일부에 따라 다름: { $names }
sysnet-none = 경로가 없습니다
sysnet-unknown = 알 수 없음: { $reason }
sysnet-ways-hint = TailSocks는 인터넷의 두 부분에 대해 시스템이 어떤 주소를 사용할지 묻고 그 주소를 가진 네트워크 인터페이스를 찾습니다. 패킷은 보내지 않습니다. “VPN과 같음”은 인터페이스가 두 지점만 연결한다는 뜻입니다. 일부 모뎀도 그렇고, 일부 VPN은 일반 네트워크처럼 보입니다. 한 부분에만 도달할 수 있으면 그것도 “다름”입니다. VPN은 개별 프로그램을 다른 경로로 보낼 수 있습니다. 여기서는 이를 알 수 없습니다. TailSocks의 프록시에 관한 것이 아닙니다.

sysnet-dns = 시스템의 DNS 서버
sysnet-no-servers = 지정된 것이 없습니다
sysnet-dns-nothing = DNS 서버
sysnet-dns-missing = 모든 것을 읽을 수는 없었습니다
sysnet-dns-file = /etc/resolv.conf에서 읽었습니다. 이 컴퓨터의 systemd-resolved(127.0.0.53)만 지정되어 있으면 그 자체 파일의 서버도 표시됩니다. 이는 모든 네트워크의 서버를 합친 것입니다. 개별 이름용 서버와 이 컴퓨터의 다른 DNS 프로그램이 묻는 서버는 여기에 없습니다.
sysnet-dns-mac = /etc/resolv.conf에서 읽었습니다. macOS는 주 서버를 그곳에 기록하지만 대부분의 프로그램은 이 파일을 읽지 않습니다. 개별 이름용 서버와 일부 VPN의 서버는 없습니다. 이름에 어떤 서버가 쓰이는지는 여기서 알 수 없습니다.
sysnet-dns-adapters = 켜져 있는 네트워크 어댑터에서 읽었습니다. Windows는 여러 어댑터의 서버에 물을 수 있습니다. 개별 이름용 규칙(NRPT)과 DNS over HTTPS는 읽지 않습니다.
sysnet-dns-other = 이 앱은 백그라운드 프로그램이 이를 어디서 얻었는지 알지 못합니다. 빠진 것이 있을 수 있습니다.

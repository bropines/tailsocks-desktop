# Messages start with "prelay-". They are about peer relays in the access policy.
prelay-intro = 피어 릴레이는 직접 연결할 수 없는 기기의 트래픽을 전달하는 기기입니다. 규칙이 누가 어느 릴레이를 사용할 수 있는지 정합니다.
prelay-device = 릴레이는 기기 자체에서 켜세요. 예: tailscale set --relay-server-port=40000. UDP 포트에 접근할 수 있어야 합니다.
prelay-cut-off = 규칙을 변경하거나 제거하면 직접 연결할 수 없는 기기가 느려지거나 연결을 잃을 수 있습니다.
prelay-clients = 휴대폰, 노트북, 모든 기기가 아니라 엄격한 방화벽 뒤에 있는 기기를 선택하세요. 각 기기가 릴레이를 시도하게 됩니다.
prelay-setting = 기기의 릴레이가 켜져 있는지는 기기 자체의 설정이므로 여기서는 알려 주지 않습니다. 기기에서 tailscale status로 확인하세요.
prelay-field-src = 릴레이를 사용할 수 있는 대상
prelay-field-dst = 릴레이
prelay-more = 관여하지 않는 추가 기기: { $count }
prelay-mixed = 이 grant에는 다음도 있습니다: { $names }
prelay-mixed-info = 해당 기기는 “권한 부여”에서 변경하세요. 여기서 변경하려면 릴레이에 별도의 grant를 지정하세요.
prelay-split = 릴레이에 별도의 grant 지정
prelay-remove = 릴레이만 제거

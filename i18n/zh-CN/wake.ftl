# Messages start with "wake-". They are about waking a device of the LAN of another device, on its page.
wake-title = 唤醒其局域网中的设备
wake-info = 本设备会针对你输入的 MAC 地址，向其所在的本地网络发送一个 Wake-on-LAN 数据包。只有在你点击“发送唤醒包”时才会发送。设备必须在线，且其 tailnet 必须允许这样做：自己用户的设备可以被要求，其他用户的设备则只有具备 wake-on-LAN 授权时才可以。应答只表示数据包是否已发送，无法表示电脑是否已被唤醒。
wake-bad-mac = 不是 MAC 地址：六组数字，如 00:11:22:33:44:55
wake-node-offline = 此设备已离线，无法发送数据包
wake-send = 发送唤醒包
wake-sending = 正在询问设备…
wake-sent = 设备已发送
wake-not-sent = 设备已应答，但没有发送任何内容
wake-refused = 设备拒绝：它不允许此设备唤醒其他设备
wake-unsupported = 设备无法执行此操作：它没有 wake-on-LAN 服务
wake-unknown = 没有明确的应答

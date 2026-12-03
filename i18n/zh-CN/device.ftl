# Messages start with "device-". They are about more details of a device, its
# QR codes, and whose an address is.

# Details
device-ago = { $count } { $unit ->
    [minutes] 分钟
    [hours] 小时
   *[days] 天
}前
device-group-can = 功能
device-relay = 主中继
device-relay-hint = 这是设备默认使用其中继的区域。“当前连接”显示实际使用的内容。
device-handshake = 最近握手
device-write = 最近发送
device-routes = 子网
device-peer-api = PeerAPI
device-peer-api-hint = 设备之间用它互相通信，例如用于 Taildrop。
device-services = 服务
device-services-hint = 这些是可能有网页的 TCP 端口。设备自己报告它们和程序的名称，且只有部分 tailnet 会收集。某个端口可能对你关闭。
device-user = 用户
device-created = 添加时间
device-node-key = 公钥
device-taildrop = Taildrop
device-taildrop-yes = 可接收文件
device-ssh = Tailscale SSH
device-ssh-yes = 在该设备上运行
device-ssh-hint = 这是设备自己报告的。你是否可以连接取决于 tailnet 的规则。
device-capabilities = 能力
device-capabilities-hint = 这些是控制服务器授予此设备的内容的名称。
device-grants = 对此设备的访问
device-grants-hint = 这些是 tailnet 规则允许那台设备在这里做的事情的名称，例如在这台电脑上的程序中。它们不说明哪些端口对它开放。

# QR codes
device-qr = 二维码
device-qr-service = 端口 { $port } 上的服务
device-qr-where = 只对在 tailnet 中能访问此设备的设备有效
device-qr-too-long = 此文本对二维码来说太长了。请改为复制。
device-qr-show = 显示
device-qr-hint = 供另一台设备的摄像头扫描。二维码在本地生成，只包含此地址。
device-qr-internet = 互联网上的所有人都可以打开此地址
device-qr-tailnet = 规则允许时，tailnet 中的设备可以打开此地址

# Whose an address is
device-who = 这是谁的地址？
device-who-address = 地址
device-who-address-hint = 一个 IP 地址，或带端口的连接地址，例如 127.0.0.1:50123 或 [fd7a::1]:443。这台电脑上的程序会把来自 tailnet 的连接看作带端口的 127.0.0.1。该连接打开期间，可以在这里找到对应的设备。
device-who-result = 设备
device-who-ask = 查找
device-who-found = 已找到
device-who-nobody = 没有找到设备
device-who-open = 打开设备

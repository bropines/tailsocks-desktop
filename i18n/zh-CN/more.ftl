# Messages start with "more-".
more-search = 搜索设置
more-search-none = 没有找到任何内容
more-search-none-line = 试试其他词，英文或中文均可。
more-unknown = 请启动账号并登录
more-old-layer = 后台程序版本过旧，请替换

# With the kill switch
more-lan = 出口节点失效时的本地网络
more-lan-hint = 当无法经由出口节点时，使用代理的程序可以绕过它访问本地地址，例如打印机。你网络中的设备随后会看到这些连接以及这台电脑的地址。出口节点正常时，这类地址会经由它访问。无需重启，立即生效。
more-lan-needs = 没有断网保护时不起作用
more-exit-auto = 出口节点离开时直连
more-exit-auto-hint = 如果所选出口节点持续 20 秒不可用，TailSocks 会取消选择，使用代理的程序直接连接，并显示这台电脑的地址。节点恢复后会自动重新选择。你自己选择出口节点，或停止账号，都会结束等待。仅在断网保护关闭时有效。
more-exit-auto-kill = 断网保护开启时不起作用
more-exit-auto-unknown = 不知道断网保护是否已关闭

# The proxies
more-tailnet-title = 来自 tailnet 的访问
more-open-socks = 向 tailnet 开放 SOCKS5
more-open-http = 向 tailnet 开放 HTTP 代理
more-open-hint = 之后，此账号 tailnet 中的设备在网络规则允许时可以把这台电脑当作代理使用。它们访问互联网、本地网络和 tailnet 时就像这台电脑一样，遵循相同的规则，包括断网保护。其他账号的代理保持关闭。
more-open-effect = 代理开放期间，它不会连接这台电脑本身 (localhost)，即使是这台电脑上的程序也不行。更改大约一秒后生效。关闭代理时，其他设备经由它的连接会结束。
more-open-udp = 其他设备需要网络规则允许向这台电脑的随机端口发送 UDP。其他端口关闭时（见下文）无法使用。关闭 SOCKS5 后，它可能在一分钟内拒绝发往这台电脑的 UDP。
more-open-no-password = 无密码开放
more-open-password = 有密码
more-udp = 保护 SOCKS5 的 UDP 不受 tailnet 影响
more-udp-hint = 程序连接时，SOCKS5 会要求密码，但之后的 UDP 不会。开启此项后，它只接受来自程序所在设备的 UDP。只有在 SOCKS5 向 tailnet 开放时才有意义。除非 UDP 在另一台设备上无法使用，否则请保持开启。
more-udp-off = 此保护已关闭
more-udp-off-hint = SOCKS5 向 tailnet 开放期间，其中的另一台设备可能无需密码就经由代理发送数据，或冒充某个程序并获得它的应答。对于另一台设备上的程序，这台电脑上的程序也可能这样做。其他账号仍受保护。
more-ports-title = 这台电脑的其他端口
more-strict = 对 tailnet 关闭其他端口
more-strict-hint = 通常，tailnet 中的设备在网络规则允许时可以连接这台电脑上的其他程序。开启此项后，它们只能访问下面开放的端口和你已开放的代理。
more-ports = 开放的端口
more-ports-hint = 只有在其他端口关闭时才有意义。用逗号分隔输入数字，UDP 用 udp: 前缀，例如：5555, udp:1234。代理的端口有各自的设置。
more-stop = 关闭未得到确认时停止
more-stop-hint = 如果 TailSocks 无法对 tailnet 关闭某些内容，例如磁盘已满，它会警告你并持续尝试。开启此项后，它还会在一分钟（最多一分半钟）后停止此账号。它的所有连接都会结束，只有你能再次启动。否则它可能一直可被访问，直到关闭成功或你停止账号。你开放的内容绝不会使账号停止。

# Others
more-dns = tailnet 的 DNS (MagicDNS)
more-dns-hint = 它只改变 100.100.100.100 的应答，程序通过代理向它查询。没有它，tailnet 的 DNS 服务器及其针对单个域名的规则就不会被使用。代理自己解析的名称不受它影响。无需重启，立即生效。
more-port = 优先使用 443 端口
more-port-hint = 有些网络会丢弃到控制服务器 80 端口的连接。如果 443 端口在你的网络中无法使用，请关闭此项：这样会先尝试 80 端口。
more-port-http = 服务器使用 http:// 地址
more-watch-title = 接收文件
more-watch = 更快发现发送方已离开
more-watch-hint = 如果设备在发送 Taildrop 文件时出现故障，文件名可能被占用两个多小时。开启此项后，最多 75 秒就会释放。慢速设备仍可完成发送，但如果设备约一分钟没有网络，文件也可能中断。
more-restarts = 失败后连续重启次数
more-restarts-hint = tailscaled 重新启动的次数：0 到 99，默认 5。0 表示不限制。运行超过一分钟后，计数会重新开始。你停止的账号不会自行启动。
more-restarts-wrong = 请输入 0 到 99 之间的数字。

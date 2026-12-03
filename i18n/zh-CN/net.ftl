# Messages start with "net-". They are about pings, the network test and DNS.

net-title = 账号的网络
net-now = 刚刚
net-ago = { $count } { $unit ->
    [minutes] 分钟
    [hours] 小时
   *[days] 天
}前
net-ms = { $ms } 毫秒
net-unknown = 未知
net-not-understood = 应用无法理解该应答
net-stop = 停止
net-stopped = 已停止
net-again = 重新测量
net-more = 此处未显示：{ $count }
net-cut = 还有更多内容，未显示。
net-tun = 这是关于代理模式下的账号的。TUN 有自己的 tailscaled，这里对它没有任何说明。

# Pings to one device
net-ping-title = Ping
net-ping = 立即 Ping
net-ping-again = 再次 Ping
net-ping-hint = 此账号的 tailscaled 会发送 5 个 ping，与它自己寻找路径时所做的相同。它们显示设备是否应答，以及如何应答。程序可能使用另一条路径。“停止”后不再发送。每个 ping 最多等待 5 秒。Mullvad 的出口节点无法应答。
net-ping-try = 第 { $n } 个 ping，共 { $count } 个
net-ping-none = { $count ->
    [one] ping 没有应答
   *[other] { $count } 个 ping 都没有应答
}
net-ping-some = 已应答：{ $answered }/{ $count }
net-ping-silent = 无应答
net-ping-impossible = 它无法应答 ping
net-ping-failed = 失败：{ $reason }
net-way-direct = 直连，{ $addr }
net-way-relay = 通过中继 { $addr }
net-way-peer-relay = 通过对等中继，{ $addr }
net-way-unknown = 路径未知

# Pings to all exit nodes
net-all = 延迟
net-all-start = Ping 全部
net-all-again = 再次 Ping 全部
net-all-hint = 会测试下方所示出口节点中的最多 50 个，同时测试 4 个。由搜索决定测试哪些。这只在本页打开期间进行，并且不会选中其中任何一个。只测试在线的节点。Mullvad 的出口节点无法应答 ping。“推荐”会对它们进行比较。时间短并不代表出口节点的网速快。
net-all-none = 其中没有任何一个能应答 ping
net-all-tested = 已测试：{ $n }/{ $count }
net-all-fastest = 最快：{ $name }，{ $time }
net-all-silent = 没有任何应答
net-all-sort = 最快的在前
net-all-this = 最快
net-all-no-answer = 无应答
net-all-failed = 失败

# The network test
net-check = 网络测试
net-measure = 立即测量
net-check-hint = 此账号的 tailscaled 会立即测量它的网络，与它自己不时进行的测量相同。它以通常的方式询问其控制服务器的中继服务器和路由器：控制服务器的代理和断网开关都不会改变。这些询问从不经过出口节点。中继会像往常一样看到这台电脑的地址。
net-measured = 测量时间：{ $ago }
net-no-relays = 控制服务器没有提供中继，因此无法测量
net-no-report = tailscaled 没有及时报告任何内容。有网络吗？
net-connection = 连接
net-works = 正常
net-works-not = 不正常
net-udp = UDP
net-udp-blocked = 被阻止：设备只能通过中继访问
net-udp-hint = 与其他设备直连需要 UDP。
net-ipv4 = IPv4
net-ipv6 = IPv6
net-ipv6-off = 已在系统中关闭
net-ip-hint = 该地址是这台电脑的公网地址，即中继看到的地址。不是出口节点的地址。
net-nat = NAT
net-nat-easy = 简单：通常可以直连
net-nat-hard = 困难：往往无法直连
net-nat-hint = 在困难的 NAT 下，路由器会为每个目的地使用不同的端口。路由器中的端口映射可能有帮助。
net-mapping = 端口映射
net-mapping-none = 路由器不提供
net-mapping-hint = 有了它，路由器就允许其他设备直接连接。这说明的是路由器提供什么，而不是现在某个端口是否已开放。
net-mtu = MTU
net-mtu-fine = { $mtu }，足够 { $needed }
net-mtu-small = { $mtu } 太小，需要 { $needed }
net-mtu-hint = 通向互联网的接口所能承载的最大数据包。如果太小，直连时大数据包可能丢失：小请求正常，但大的应答永远收不到。中继不受影响。原因可能是另一个 VPN 或虚拟机。
net-portal = 网络的登录页面
net-portal-off = 未查找
net-portal-hint = 酒店和咖啡馆常有这样的页面（强制门户）。查找它需要绕过控制服务器的代理，直接询问 Tailscale 的服务器。因此 TailSocks 构建时没有包含此功能。
net-relays = 中继：{ $count }
net-relay-home = 主中继
net-relay-unmeasured = 这次未测量
net-relays-hint = tailscaled 每 5 分钟才测量一次所有中继。

# DNS
net-dns = DNS
net-dns-network = 针对查询 100.100.100.100 的程序
net-dns-state = 网络的 DNS
net-dns-settings = DNS 设置
net-dns-on = 开
net-dns-none = 无
net-dns-off = 此处未使用
net-dns-off-line = 你已关闭网络的 DNS
net-dns-off-hint = 只影响 100.100.100.100。代理所查询的名称不依赖于它。此卡片的其余内容是控制服务器发来的。
net-dns-magic = MagicDNS
net-dns-magic-off = 此网络中已关闭
net-dns-magic-hint = tailscaled 自己知道各设备的名称，不会为此询问任何服务器。
net-dns-servers = DNS 服务器
net-dns-servers-hint = 用于所有其他名称。使用出口节点时，通常改为询问该节点。
net-dns-with-exit = { $addr }（使用出口节点时也用）
net-dns-search = 搜索域
net-dns-records = 来自服务器的更多名称
net-dns-routes = 各域名专用的服务器
net-dns-routes-hint = 这些服务器负责解析此域名下的名称。使用出口节点时，通常不会使用它们。
net-dns-route-none = 只有 tailscaled 知道的名称
net-dns-proxies = 账号的代理
net-dns-proxies-row = 网络之外的名称
net-dns-proxies-hint = SOCKS5 和 HTTP 代理认识设备的名称以及控制服务器给出的其他名称。其余名称按此处所示方式解析，从不使用这台电脑的 DNS。如果程序在使用代理前自行解析名称，则此处不适用。
net-dns-proxies-tailscaled = 与上方相同的 Tailscale DNS：拆分 DNS、出口节点的 DNS 或上方的服务器，否则为 { $servers }。从不使用这台电脑的 DNS。
net-dns-proxies-doh = DNS-over-HTTPS 服务器 { $server }，有出口节点时经由出口节点。网络中的名称仍由 Tailscale DNS 解析。
net-dns-proxies-system = 这台电脑自己的 DNS
net-dns-proxies-exit = 出口节点，否则通过它使用 { $servers }。断网开关可在其设置中允许更多。
net-dns-proxies-either = 出口节点，如果它不提供，则使用这台电脑自己的 DNS
net-dns-lookup = 查询名称
net-dns-name = 名称
net-dns-kind = 类型
net-dns-result = 结果
net-dns-look-up = 查询
net-dns-lookup-hint = 这会询问 tailscaled 的解析器，就像查询 100.100.100.100 的程序一样。适用相同的服务器、备用服务器和断网开关。账号的代理以另一种方式查询名称，因此可能得到不同的结果。如果受保护出口节点之外的 DNS 服务器可能看到该名称，会先询问你。
net-dns-empty = 没有此类型的记录
net-dns-found = 记录：{ $count }
net-dns-no-name = 没有这个名称
net-dns-error = 应答是错误：{ $code }
net-dns-answer = 应答
net-dns-ttl = 有效期 { $seconds } 秒
net-dns-asked = 此名称的服务器
net-dns-asked-hint = tailscaled 不会说明是其中哪一个应答的。它可能自己就知道该名称，或者询问了备用 DNS。
net-dns-question = 查询此名称？
net-dns-question-text = 尚未发送任何内容。名称“{ $name }”可能会被受保护出口节点之外的 DNS 服务器看到：
net-dns-question-long = 它们以及沿途的网络可以看到该名称和这台电脑的地址。在你离开本页之前，或账号的出口节点或保护发生变化之前，出于相同的原因不会再次询问。
net-dns-question-yes = 查询
net-dns-question-no = 取消
net-dns-leaves-no_exit_node = 未选择出口节点，因此可能会直接询问网络的 DNS 服务器或备用服务器。
net-dns-leaves-no_kill_switch = 断网开关已关闭，因此该名称可能绕过出口节点。
net-dns-leaves-direct_dns = 如果出口节点找不到，断网开关可能会直接查询公共名称。这时会询问备用 DNS 服务器。
net-dns-leaves-networks = 断网开关允许某些网络绕过出口节点。那里的 DNS 服务器可能被直接询问。
net-dns-leaves-other = 其他原因：{ $reason }

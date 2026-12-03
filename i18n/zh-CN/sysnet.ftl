# Messages start with "sysnet-".
sysnet-title = 这台电脑的网络
sysnet-line = 系统的路由和 DNS
sysnet-hint = 这里读取系统关于自身的说明。它不会更改任何内容、不会发送任何内容，也不需要特殊权限。它不会说明某项功能为何无法工作。

sysnet-ways = 通往互联网的新连接
sysnet-tunnel = 类似 VPN：{ $names }
sysnet-normal = 不像 VPN：{ $names }
sysnet-mixed = 互联网的不同部分各不相同：{ $names }
sysnet-none = 没有路径
sysnet-unknown = 未知：{ $reason }
sysnet-ways-hint = TailSocks 会询问系统，对互联网的两个部分它会使用哪个地址，并找出带有该地址的网络接口。不会发送任何数据包。“类似 VPN”表示该接口只连接两个点。有些调制解调器也是如此，有些 VPN 看起来像普通网络。如果只能到达其中一个部分，这也算“不同”。VPN 可以让个别程序走另一条路，这里看不出来。这与 TailSocks 的代理无关。

sysnet-dns = 系统的 DNS 服务器
sysnet-no-servers = 没有列出任何服务器
sysnet-dns-nothing = DNS 服务器
sysnet-dns-missing = 并非所有内容都能读取
sysnet-dns-file = 来自 /etc/resolv.conf。如果其中只列出了这台电脑上的 systemd-resolved（127.0.0.53），你还会看到来自它自己文件的服务器。那些是所有网络的服务器合在一起。单个名称专用的服务器，以及这台电脑上其他 DNS 程序所询问的服务器，不在这里。
sysnet-dns-mac = 来自 /etc/resolv.conf。macOS 把它的主要服务器写在那里，但大多数程序不读取此文件。单个名称专用的服务器和某些 VPN 的服务器不在那里。这里不知道某个名称使用哪个服务器。
sysnet-dns-adapters = 来自已启用的网络适配器。Windows 可以询问多个适配器的服务器。单个名称的规则（NRPT）和基于 HTTPS 的 DNS 不会被读取。
sysnet-dns-other = 此应用不知道后台程序从哪里得到这些信息。可能缺少某些内容。

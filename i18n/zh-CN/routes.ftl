# Messages start with "routes-".
routes-title = 检查路由
routes-line = 流量和 DNS 实际去向
routes-hint = 通过运行系统自带的只读工具，查看系统自己报告的路由、DNS 和代理。不会更改或发送任何内容，也不需要特殊权限。读取不到的内容会显示为“未知”，而不会显示为正常。
routes-copy = 复制为文本
routes-copy-hint = 把以上所有内容复制为文本，用于报告。公网地址和名称等私人数据会被隐藏。分享前请先阅读。
routes-copy-button = 复制

routes-verdicts = 摘要
routes-verdict-hint = 根据下面的事实得出。
routes-v-all-tun = 所有流量都经过 Tailscale 接口（{ $subject }）
routes-v-part-tun = 只有一部分流量经过 Tailscale 接口（{ $subject }）
routes-v-tailnet-only = 只有 tailnet 地址经过 Tailscale（{ $subject }）
routes-v-proxy-only = 只有使用代理的应用经过 Tailscale
routes-v-other-vpn = 另一个 VPN 占用了默认路由（{ $subject }）
routes-v-no-route = 这台电脑没有通往互联网的路由
routes-v-routes-unknown = 不知道流量去向
routes-v-dns-leak = 所有流量都经过 Tailscale 时，DNS 仍可能泄漏到 { $subject }
routes-v-dns-tailnet = 所有 DNS 服务器都经由 Tailscale 访问
routes-v-dns-system = DNS 发往网络提供的服务器（{ $subject }）
routes-v-dns-unknown = 不知道 DNS 去向
routes-v-new = 未知：{ $code }

routes-ways = 路由
routes-ways-hint = 每个地址使用的接口和网关由系统根据自己的路由表和规则选择。不会向这些地址发送任何内容。“Tailscale”表示该接口有 Tailscale 地址。“像另一个 VPN”表示它连接两个端点，或名称像 VPN 的接口。伪装成以太网的 VPN 无法识别。
routes-default = 默认路由，{ $family }
routes-public = 互联网，{ $family }
routes-range = tailnet 地址 { $range }
routes-peer = tailnet 中的设备 { $address }
routes-magicdns = MagicDNS 100.100.100.100
routes-resolver = DNS 服务器 { $address }
routes-none = 没有路由
routes-via = 经由 { $gateway }
routes-mark-tailscale = Tailscale
routes-mark-vpn = 像另一个 VPN
routes-mark-scoped = 仅限指定接口的应用

routes-dns = DNS
routes-dns-hint = 系统查询名称所用的服务器，按系统的顺序排列。系统可能同时查询多个，应用也可能使用自己的 DNS。
routes-dns-all = 所有名称的服务器
routes-resolver-n = 服务器 { $n }
routes-magic = MagicDNS
routes-magic-hint = 100.100.100.100 是否在系统的服务器之中。
routes-magic-default = 用于所有名称
routes-magic-split = 仅用于部分名称
routes-magic-no = 未使用
routes-search = 搜索域
routes-rules = 单个域名的 DNS
routes-rules-hint = 分流 DNS 或 NRPT 规则：该域名下的名称发往这些服务器。

routes-proxy = 代理
routes-proxy-hint = 系统或本程序环境指定的代理。应用是否使用由应用决定。密码已隐藏。
routes-proxy-none = 未设置代理
routes-rule = 路由表规则
routes-rule-hint = 用于选择路由表的 Linux 规则，例如 wg-quick 添加的。三条标准规则不显示。

routes-read = 信息来源
routes-read-title = 系统工具
routes-read-ok = 全部 { $count } 项都已读取
routes-read-bad = 有 { $count } 项来源读取失败
routes-read-hint = 读取失败的部分会让上面的事实不完整。

# Messages start with "tun-". Every one of them gets $os: linux, macos or
# windows. On macOS the block is only partial, so only Linux may say "kill
# switch". Nothing here may promise what the limits deny: TUN is not tested.

tun-title = TUN
tun-preview = TUN 是实验性功能。它只在虚拟机中测试过，请勿依赖。它会改变整台电脑的网络，影响所有用户。

# The state in a few words. "Not known" never means "off".
tun-now-absent = TUN 服务未运行
tun-now-no-layer = 未知：与 TailSocks 没有连接
tun-now-unknown = 未知
tun-now-blocking = 无法上网：封锁已开启，TUN 无法工作
tun-now-lost = 出口节点已丢失，封锁保持
tun-now-stopped = 已关闭
tun-now-starting = 正在启动
tun-now-waiting = 已停止，将重新启动
tun-now-failed = 无法工作
tun-now-conflict = 现在无法启动
tun-now-running = 运行中，连接状态未知
tun-now-connected = 已连接
tun-now-disconnected = 已断开
tun-now-connecting = 正在连接
tun-now-login = 需要登录
tun-now-approval = 网络管理员必须批准此设备

# One line each. The whole text opens below it.
tun-line-preview = 实验性：仅在虚拟机中测试过
tun-line-blocking = 封锁已开启，因此无法上网
tun-line-direct = 没有封锁，TUN 工作时也是如此
tun-line-other-program = 另一个程序已解除封锁
tun-line-unknown = 不知道封锁是否已开启
tun-line-browser = 封锁已开启：这里的任何浏览器都无法打开登录页面
tun-browser-text = 请在另一台设备上打开该链接，可用二维码或复制链接，也可以用认证密钥登录。这样添加的是这台电脑，而不是另一台设备。
tun-line-owner-other = TUN 属于另一个用户
tun-line-owner-none = TUN 还没有所有者
tun-line-owner-unknown = 不知道谁是 TUN 的所有者
tun-line-service = TUN 的状态未知
tun-line-node = 有内容无法读取
tun-lost = 出口节点已丢失。请重新选择
tun-lost-text = tailscaled 已不认识所选的出口节点。TUN 开启期间，封锁会一直保持，直到你选择出口节点。如需不用出口节点继续，请先关闭 TUN 再重新开启。TUN 关闭后，程序可以直接连接。
tun-lost-choose = 选择出口节点

# Its own account
tun-account-title = 账号
tun-node-later = 未知。TUN 运行且你是其所有者时会显示。
tun-value-unknown = 未知
tun-wait = 现在无法操作
tun-only-owner = 状态已知时，只有所有者才能更改此项
tun-choose-server = 请选择服务器。自建服务器需要填写完整地址。
tun-login-key = 使用密钥登录
tun-user = 用户
tun-tailnet = 网络
tun-device = 本设备
tun-key = 密钥到期
tun-key-never = 永不
tun-key-expired = 已过期
tun-key-days = { $days ->
        [0] 今天
        [one] { $days } 天后
       *[other] { $days } 天后
    }
tun-connection = 连接
tun-login-row = 登录
tun-disconnect = 断开连接
tun-logout = 退出登录
tun-new-link = 为 TUN 获取新链接？
tun-new-link-server = 新链接对应此服务器：{ $server }
tun-unconfirmed = 已在此处退出登录。控制服务器未确认，可能仍会列出此设备

# Its exit node
tun-exit-title = 出口节点
tun-exit-now = 当前
tun-exit-choose = 选择
tun-exit-without = 不使用出口节点
tun-exit-remove = 移除
tun-exit-lan = 出口节点旁的本地网络
tun-exit-login = 请先登录并连接。tailscaled 不会保存登录之前所做的选择。
tun-exit-none = 无
tun-exit-automatic = 自动选择，不知道是哪一个
tun-exit-online = { $name }，在线
tun-exit-offline = { $name }，离线
tun-exit-gone = { $name } 已不再是此网络的出口节点
tun-exit-unsure = { $name }，不知道是否在线
tun-exit-unknown = 未知
tun-exit-search = 按名称搜索
tun-exit-nothing = 此网络没有出口节点。
tun-exit-not-found = 没有叫这个名字的出口节点。
tun-exit-suggested = 推荐

# What is known now
tun-asking = 正在询问 TUN 服务…
tun-no-layer = TailSocks 的后台程序没有应答，因此 TUN 的状态未知。这并不表示 TUN 或其封锁已关闭。
tun-absent = TUN 服务未安装或未运行。如果它之前设置过封锁，封锁可能仍然存在。下面的管理员命令可以解除它。
tun-unknown = 不知道 TUN 服务在做什么。这并不表示 TUN 或其封锁已关闭。
tun-says = 服务或后台程序报告：
tun-state-stopped = TUN 已停止
tun-state-starting = TUN 正在启动
tun-state-running = TUN 进程正在运行。这里无法得知它的网络是否正常
tun-state-waiting = TUN 已结束，服务将重新启动它
tun-state-failed = TUN 无法工作：服务已放弃，或不知道运行的是什么
tun-state-conflict = 现在无法启动 TUN：可能有另一个 Tailscale 客户端正在运行。原因消失后，请重新开启 TUN
tun-state-other = 此版本不认识的状态：{ $state }
tun-wanted-on = 其所有者已开启 TUN。
tun-wanted-off = 其所有者已关闭 TUN。
tun-owner-you = 你是 TUN 的所有者（{ $owner }）。
tun-owner-other = TUN 的所有者是另一个用户（{ $owner }）。只有所有者可以控制它。
tun-owner-none = TUN 没有所有者。管理员必须用下面的命令指定一个。
tun-owner-unknown = TUN 的所有者是 { $owner }。不知道是否是你。
tun-ssh-on = 管理员已在 TUN 中允许 Tailscale SSH。
tun-ssh-off = TUN 中的 Tailscale SSH 已关闭。

# The block now
tun-block-blocking = 封锁已开启而 TUN 无法工作，因此无法上网。TUN 恢复工作，或你允许直接访问后，网络会恢复。浏览器同样无法打开登录页面。
tun-block-on = 封锁已开启。其限制列在下方。如果 TUN 要求登录，浏览器无法打开其页面。
tun-block-lan = 封锁允许本地网络通过，但不包括其 DNS。
tun-block-off = 现在没有封锁。这并不表示可以直接访问。
tun-block-no-exit = 现在没有封锁。服务只在选择了出口节点或不知道是否选择时才会设置封锁。这并不表示可以直接访问。
tun-block-direct = 没有封锁，TUN 工作时也是如此，因为选择了直接访问。这并不表示可以直接访问。
tun-block-unknown = 不知道封锁是否已开启（{ $block }）。请既不要假定它在保护你，也不要假定它已关闭。
tun-block-other-program = 另一个程序已移除封锁，或把自己的规则放在了前面，服务无法撤销。流量可能绕过出口节点直接发出。请既不要假定封锁在保护你，也不要假定它已关闭。

# Turning it on and off
tun-on = 开启 TUN
tun-on-again = 重试
tun-off = 关闭 TUN 并解除封锁
tun-allow = 允许直接访问
tun-off-hint = TUN 已关闭，其封锁随之解除。封锁的设置会保留到下次。状态未知时此按钮也有效。如果没有用，所有者可以运行 tailsocks-service off，管理员可以运行下面的命令。
tun-changing = 正在等待服务。关闭 TUN 可能需要一分钟以上。
tun-error-tun_absent = 未做任何更改：TUN 服务未安装或未运行。封锁可能仍然存在
tun-error-tun_no_connection = 未做任何更改：无法连接 TUN 服务。封锁可能仍然存在
tun-error-tun_unclear = 不知道 TUN 服务是否执行了此操作。请查看它的状态
tun-error-tun_not_allowed = TUN 服务不允许此操作
tun-error-tun_busy = TUN 服务的请求太多。请几秒后重试
tun-error-tun_failed = TUN 服务报告了错误
tun-error-tun_bad_request = TUN 服务不接受该请求
tun-error-tun_protocol_mismatch = TUN 服务的版本不同。请更新它和 TailSocks
tun-error-tun_not_owner = 只有 TUN 的所有者才能执行此操作
tun-error-tun_not_running = 未做任何更改：TUN 未运行

# The settings
tun-protection-title = 保护
tun-protection = { $os ->
        [linux] 断网开关（未测试）
        [macos] 部分保护（未测试）
       *[other] 封锁（未测试）
    }
tun-protection-hint = { $os ->
        [linux] 如果选择了出口节点，或不知道是否选择，服务会设置封锁。它应只放行隧道和限制中列出的内容。默认关闭。
        [macos] 如果选择了出口节点，或不知道是否选择，服务会添加 pf 规则。它们只提供部分保护：电脑启动时它们并不存在，其他程序也可以解除它们。请阅读下面的限制。默认关闭。
       *[other] 如果选择了出口节点，或不知道是否选择，服务会设置封锁。它应只放行隧道和限制中列出的内容。默认关闭。
    }
tun-failure = 如果 TUN 无法工作
tun-failure-block = 封锁。在 TUN 恢复工作或你允许直接访问之前无法上网
tun-failure-direct = 允许直接访问。没有封锁规则，TUN 工作时也是如此
tun-failure-other = 此版本不认识的选项：{ $value }
tun-routes = 缺少路由时让 tailscaled 直接连接
tun-routes-hint = 关闭更安全。这涉及 tailscaled 自己本应走隧道的连接，例如基于 HTTPS 的 DNS。在系统获得它们的路由之前，这些连接会被拒绝。开启此项后，它们会绕过出口节点直接发出。
tun-lookup = 万不得已时向当前网络的 DNS 查询你的控制服务器
tun-lookup-hint = 关闭更注重隐私。这是为用名称指定的自建控制服务器准备的。如果封锁已开启且其他方式都找不到服务器，会向当前网络的 DNS（例如路由器）查询这一个名称，10 分钟内最多一次。该 DNS 服务器，以及能看到那里明文 DNS 的人，都会得知这个名称。只会使用已记住密钥的服务器。
tun-lan = { $os ->
        [windows] 封锁始终关闭本地网络。“出口节点旁访问本地网络”的设置不会改变这一点。
       *[other] 封锁是否放行本地网络，取决于 tailscaled 中“使用出口节点时访问本地网络”的设置。其 DNS 始终关闭。
    }
tun-restarts = 更改可能会重启 TUN，通过它的连接会中断。
tun-not-owner = 只有所有者才能开启 TUN 和更改其设置，而且只能在状态已知时进行。

# Who can connect to this computer
tun-reachable = 按规则，你的 Tailscale 网络中的设备可能访问到这台电脑上的程序。代理模式的端口保护在这里不起作用。

# The questions
tun-consequences = 这台电脑所有用户的程序随后都可以直接连接。网站会看到你的真实地址，你的运营商会看到网站的名称和你连接到的位置。如果服务无法清理，直接访问仍可能无法使用。
tun-ask-on = 为整台电脑开启 TUN？
tun-ask-on-text = TUN 是实验性功能，只在虚拟机中测试过，请勿依赖。TUN 会改变所有用户的网络。重启后，只要服务启动，它会再次开启。封锁有下面列出的限制。
tun-ask-disconnect = 断开 TUN？
tun-ask-disconnect-text = TUN 保持开启，但其网络会中断。如果封锁已开启，将无法上网。没有封锁时，会发生以下情况：
tun-ask-no-exit = 不使用出口节点继续？
tun-ask-no-exit-text = TUN 仍连接着它的网络，但互联网流量不再经过它。封锁也会解除。如果 tailscaled 已丢失出口节点，封锁会保持，直到你关闭 TUN。
tun-ask-no-exit-confirm = 不使用出口节点
tun-ask-lan = 开放本地网络？
tun-ask-lan-text = { $os ->
        [windows] 没有封锁时，程序可以在出口节点旁连接本地网络。其中的设备和路由器随后会看到这台电脑的连接。封锁始终关闭本地网络。
       *[other] 程序可以在出口节点旁连接本地网络，封锁开启时也是如此。其中的设备和路由器随后会看到这台电脑的连接。封锁开启时，其 DNS 仍然关闭。
    }
tun-ask-lan-confirm = 开放
tun-ask-logout = 退出 TUN 的登录？
tun-ask-logout-text = 这会删除 TUN 在这台电脑上的登录，包括其设置和出口节点的选择。随着这个选择被删除，封锁也会解除，即使控制服务器没有应答。如果 tailscaled 已丢失出口节点，封锁会保持，直到你关闭 TUN。
tun-ask-off = 关闭 TUN 并允许直接访问？
tun-ask-off-text = TUN 已关闭，重启后仍保持关闭。封锁会解除。其设置会保留到下次。
tun-ask-off-confirm = 关闭并允许
tun-ask-unprotect = 关闭封锁？
tun-ask-unprotect-text = 如果 TUN 现在无法工作，会立即允许直接访问。如果它正常工作，则每次失败后都会允许直接访问。
tun-ask-unprotect-confirm = 关闭
tun-ask-direct = TUN 无法工作时允许直接访问？
tun-ask-direct-text = 封锁规则会立即解除，即使 TUN 正常工作。TUN 失败后，程序会直接连接。
tun-ask-direct-confirm = 允许直接访问
tun-ask-routes = 缺少路由时让 tailscaled 直接连接？
tun-ask-routes-text = 缺少路由期间，tailscaled 所联系的服务器会看到你的真实地址，使用基于 HTTPS 的 DNS 时还会看到程序查询的名称。TUN 会重启，通过它的连接会中断。
tun-ask-lookup = 向当前网络的 DNS 查询你的控制服务器？
tun-ask-lookup-text = 当前网络的 DNS 服务器，以及能看到那里明文 DNS 的人，会得知你的控制服务器的名称和你的真实地址。只有在封锁开启且其他方式都找不到服务器时才会这样做。错误的应答无法让别的服务器冒充你的服务器，除非记住它时密钥就已经是错的。
tun-ask-lookup-confirm = 允许查询
tun-cancel = 取消

# The limits of the block. The codes are in go/internal/tunservice/limits.go.
tun-limits = 封锁的限制
tun-limits-unknown = 服务应答之前，限制未知。
tun-limits-none = 服务没有列出任何限制。这并不表示没有限制。
tun-other-limit = 此版本不认识的限制：{ $code }
tun-limit-not_at_boot = 电脑启动时，在服务设置好封锁之前，流量会直接发出。
tun-limit-boot_needs_unit = 电脑启动时，由单独的单元设置封锁。如果它被关闭或失败，在服务启动之前流量会直接发出。
tun-limit-boot_not_known = 不知道电脑启动后的最初片刻封锁是否有效。
tun-limit-other_programs_can_end_it = 另一个拥有管理员权限的程序可以解除封锁。
tun-limit-noticed_late = 服务要过几秒才会发现封锁被移除或更改。在此期间流量可能直接发出。
tun-limit-gap_after_removal = 如果封锁被移除，在它恢复之前流量会直接发出。已停止的服务不会把它放回去。
tun-limit-root_with_our_group = 封锁放行的不只是 tailscaled，还有 root 的任何带有 TailSocks 组的程序。
tun-limit-root_with_our_mark = 封锁放行 root 的任何像 tailscaled 一样标记其连接的程序。
tun-limit-tailscaled_without_route = 封锁放行 tailscaled 的所有连接。本应走隧道的连接，在系统没有对应路由期间可能绕过隧道。
tun-limit-neighbour_discovery_anywhere = 任何程序都可以向任意地址发送 IPv6 邻居发现数据包。
tun-limit-raw_frames = 封锁看不到管理员程序直接写入网卡的内容。
tun-limit-bridged_frames = 封锁看不到网桥不经路由直接转发的内容，例如桥接虚拟机的流量。
tun-limit-virtual_machines_not_known = 不知道封锁是否覆盖虚拟机和容器。
tun-limit-earlier_connections = 在封锁之前由其他程序的规则放行的连接会继续保持。
tun-limit-lan_closed = 封锁会关闭本地网络，即使允许在出口节点旁访问它。
tun-limit-dns_ports_closed = 在隧道之外，端口 53 和 853 对 tailscaled 也是关闭的。使用它们的服务器和设备在那里无法访问。
tun-limit-control_by_name = 隧道无法工作期间，可能无法按名称找到控制服务器。TUN 可能因此无法自行恢复。
tun-limit-lookup_exception = 如果开启了向当前网络 DNS 的查询，封锁会在查询期间开放该 DNS 服务器的 53 端口，可能冒充我们的特权程序也能使用。

# Beside the accounts
tun-more = 更多
tun-details = 详情
tun-accounts = TUN 与代理账号
tun-accounts-login = TUN 有自己独立的登录。下面的账号都不在 TUN 中，它们之间也不会复制密钥。
tun-accounts-ports = 代理账号与 TUN 同时工作。它们的地址和端口保持不变，TUN 本身不会开放任何代理端口。
tun-accounts-traffic = 代理账号的连接应当经过 TUN 及其出口节点，并在封锁开启且 TUN 无法工作时停止。这一点尚未测试。
tun-account = { $name }：SOCKS5 { $socks }，HTTP { $http }
tun-accounts-none = 没有代理账号。

# The commands
tun-admin = 管理员命令
tun-admin-hint = { $os ->
        [windows] TailSocks 不会运行它们，也不会要求更多权限或密码。请以管理员身份打开命令提示符（cmd，不是 PowerShell），并按顺序输入这些行。
       *[other] TailSocks 不会运行它们，也不会要求密码。请在终端中按顺序输入这些行。sudo 会要求输入密码。
    }
tun-copy = 复制
tun-command-install = 安装服务
tun-command-install-hint = 以管理员身份运行一次，在 TailSocks 软件包的“tun”文件夹中。在 Windows 上，请先把 wintun.dll（amd64，来自 wintun.net）放进该文件夹。TailSocks 自己从不运行这些命令。
tun-command-take = 让此用户成为 TUN 的所有者
tun-command-take-hint = 如果 TUN 有其他所有者，或无法读取其设置，这会关闭 TUN 并解除其封锁。新所有者不会得到旧所有者的节点，设置会恢复为默认值。
tun-command-ssh_on = 允许 Tailscale SSH
tun-command-ssh_on-hint = 启用 Tailscale SSH 后，控制着 TUN 所登录 tailnet 的人，可以以这台电脑上任何用户的身份登录它，包括 root。该 tailnet 由 TUN 的所有者选择。TUN 可能会重启。
tun-command-ssh_off = 关闭 Tailscale SSH
tun-command-ssh_off-hint = TUN 可能会重启。
tun-command-reset = 停止服务、关闭 TUN 并解除封锁
tun-command-reset-hint = 适用于服务没有应答或其所有者无法联系的情况。此后流量可以直接发出。如果第二条命令提示服务仍在运行，请等待后再运行一次。
tun-command-last_way = 服务的程序已不存在时解除封锁
tun-command-last_way-hint = 这只会移除 TailSocks 的规则。此后流量可以直接发出。如果服务在运行，请先停止它，否则它会再次设置封锁。
tun-mac-leaks-title = macOS：部分保护，存在已知泄漏
tun-mac-leaks = 泄漏：启动后的最初几秒、修改 pf 的其他程序、规则被删除后的几秒。
tun-mac-leaks-more = 在以下情况下 pf 规则不会拦截流量：电脑启动后的最初几秒；另一个程序替换了 pf 的主规则、把自己的规则放在我们的前面或跳过某个网络接口时（此时状态为“未知”）；规则被删除后、服务恢复它们之前的几秒内。tailscaled 本身总能出去。
tun-reveal = 显示命令
tun-confirming = 正在等待系统确认…

# TUN via hev
tun-hev-title = 通过 hev 的 TUN
tun-hev-about = hev-socks5-tunnel 把整台电脑的流量送入一个账户的 SOCKS5 代理。该账户的 tailscaled 仍是没有管理员权限的普通代理，TUN 服务只运行 hev。名称由该账户解析（包括 MagicDNS）。开启期间，即使 hev 或代理停止，保护也只允许 tailscaled 自身绕过隧道。TUN 一次只能开启一种模式。尚未在真实系统上测试。{ $os ->
        [macos] macOS 上的已知泄漏：自行绑定到网络接口的你自己的程序，以及你到局域网的连接，可能绕过隧道。
       *[other] {""}
    }
tun-hev-off = 已关闭
tun-hev-guard-unknown = 不确定通过 hev 的 TUN 的保护是否仍在。请关闭它以确保状态。
tun-hev-stopping = 正在关闭通过 hev 的 TUN
tun-hev-running = 所有流量都经过 { $name }（端口 { $port }）
tun-hev-starting = 正在启动通过 hev 的 TUN
tun-hev-blocked = 通过 hev 的 TUN 未在运行：在它恢复运行或被关闭之前，流量被阻断
tun-hev-turn-on = 为此账户开启
tun-hev-turn-off = 关闭通过 hev 的 TUN
tun-hev-lan = 允许程序直接访问本地网络
tun-hev-native-on = 请先关闭 TUN：一次只能开启一种模式。

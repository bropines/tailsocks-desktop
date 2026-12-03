# Messages start with "devices-".

# The account of both screens
devices-unknown = 账号尚不明确。
devices-outdated = 这是最后已知的状态，可能已过时。
devices-open-accounts = 打开账号
devices-account-stopped = 账号“{ $name }”已关闭。开启后才能看到它的设备。
devices-account-waiting = 账号“{ $name }”没有运行。它会被重新启动。
devices-account-failed = 无法启动账号“{ $name }”。
devices-account-connecting = 账号“{ $name }”正在连接…
devices-account-loading = 正在加载“{ $name }”的设备…
devices-account-login = 账号“{ $name }”尚未登录。
devices-account-approval = 此设备必须由“{ $name }”所在 tailnet 的管理员批准。
devices-account-off = 账号“{ $name }”已断开。连接后才能看到它的设备。
devices-account-other = 账号“{ $name }”未连接。其状态为 { $state }。

# Both lists
devices-search = 按名称、地址或系统搜索
devices-online = 在线
devices-offline = 离线
devices-state-unknown = 未知
devices-was-online = 曾在线
devices-was-offline = 曾离线
devices-not-found = 没有找到任何内容
devices-clear = 清空搜索
devices-elsewhere = 其他筛选中：{ $count }
devices-show-elsewhere = 显示
devices-filter = 筛选
devices-more = 更多
devices-search-short = 搜索
devices-choose = 选择一台设备
devices-kind-all = 全部
devices-kind-online = 在线
devices-kind-mine = 我的
devices-kind-shared = 共享
devices-kind-tagged = 有标签
devices-kind-mullvad = Mullvad
devices-kind-own = 自有

# Devices
devices-this = 本设备
devices-expired = 密钥已过期
devices-sort-state = 在线优先
devices-sort-name = 按名称
devices-empty = 看不到其他设备
devices-copy = 复制
devices-copy-name = 名称
devices-copy-full-name = 完整名称
devices-copy-ipv4 = IPv4 地址
devices-copy-ipv6 = IPv6 地址
devices-copy-ssh = SSH 命令
devices-ssh-nc = 经由此账号的代理连接，需要 nc（在 Linux 上为其 OpenBSD 版本）。
devices-ssh-windows = 只有 ssh 已设置为使用此账号的代理时才有效：SOCKS5 { $proxy }。

# The page of one device. A reason is the end of the sentences that use it.
devices-of-account = 账号“{ $name }”
devices-send = 发送文件…
devices-send-not = 无法向它发送文件：{ $reason }
devices-use-as-exit = 用作出口节点
devices-use-as-exit-not = 无法用作出口节点：{ $reason }
devices-exit-this = 已选为出口节点
devices-open-exit-nodes = 打开出口节点
devices-reason-not-current = TailSocks 的后台程序没有应答
devices-reason-offline = 它已离线
devices-reason-busy = 此账号的出口节点正在更改中
devices-reason-no-id = 它没有 ID

# Exit nodes. What begins with "devices-kill-" is the short line for the
# message of the settings with the same end.
devices-kill = 断网保护
devices-kill-dns = DNS
devices-kill-off = 已关闭：流量可以绕过出口节点
devices-kill-not-running = 未运行：目前不保护任何内容
devices-kill-unknown = 不知道它现在是否有效
devices-kill-no-exit = 已开启，但没有出口节点：流量可能直接发出
devices-kill-ready = 已开启，未报告任何拦截
devices-kill-blocking = 正在拦截连接：没有经出口节点的路由
devices-kill-direct-dns = 刚刚直接查询了名称
devices-exit-now = 出口节点
devices-exit-no-kill = 断网保护已关闭。如果出口节点无法工作，经由此账号代理的连接可能直接发出。
devices-exit-last = 最后已知的选择：{ $name }
devices-exit-was = 最后已知的选择
devices-exit-proxy = 在代理模式下，出口节点只适用于使用此账号代理的程序。
devices-exit-none = 无出口节点
devices-exit-selected = 已选择：{ $name }
devices-exit-selected-none = 未选择出口节点
devices-exit-switching = 正在切换到 { $name }…
devices-exit-turning-off = 正在关闭出口节点…
devices-exit-failed = 无法切换到 { $name }：{ $reason }
devices-exit-none-failed = 无法关闭出口节点：{ $reason }
devices-exit-not-reported = TailSocks 已接受更改，但仍是另一个选择在生效。
devices-exit-close = 关闭
devices-exit-unavailable = 所选出口节点不可用
devices-exit-offline = { $name } 已离线。
devices-exit-not-offered = { $name } 不提供出口节点。
devices-exit-missing = 此账号看不到 ID 为 { $name } 的设备。
devices-exit-choose = 请在下面选择另一个，或将其关闭。
devices-exit-empty = 没有设备提供出口节点
devices-exit-empty-why = 设备必须提供出口节点，且管理员必须允许。

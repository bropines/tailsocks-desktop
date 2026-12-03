# Messages start with "protection-".

# The proxies' password
protection-password = 代理密码
protection-password-set = 已为 SOCKS5 和 HTTP 设置
protection-password-none = 未设置：这里的所有用户都可以使用代理
protection-password-none-old = 未设置：tailnet 也可能访问代理
protection-password-off = 没有密码时，这台电脑的其他用户可以使用此账号的两个代理。tailnet 中的设备只能使用你在“本地代理”中对它们开放的代理。
protection-password-off-old = 没有密码时，这台电脑的其他用户可以使用此账号的两个代理。tailnet 中被允许连接这台电脑的设备也可以，除非传入连接已被阻止。
protection-password-on = 用户名和密码适用于两个代理，即 SOCKS5 和 HTTP。
protection-password-limits = 有些程序无法发送代理密码。例如基于 Chromium 的浏览器无法向 SOCKS5 发送密码，Windows 的系统代理则完全无法发送。
protection-password-udp = 密码对通过 SOCKS5 的 UDP 保护较弱：SOCKS5 只检查程序的 IP 地址和端口。如果程序没有指明自己的端口，这台电脑上的另一个程序可能在其第一次请求之前取而代之。在少数情况下，其他账号 tailnet 中的设备也可能这样做。
protection-password-udp-title = 通过 SOCKS5 的 UDP
protection-password-udp-short = 不受 tailnet 保护
protection-password-udp-off = SOCKS5 已对 tailnet 开放，其 UDP 保护已关闭。此账号 tailnet 中的另一台设备可能无需密码就通过代理发送数据，或获取某个程序的应答。该保护在“本地代理”中。
protection-password-visible = 你自己用户的程序仍然可以读取密码：在运行中的 tailscaled 的环境中，以及账号文件夹中的文件里。
protection-restarts = 每次更改都会让此账号重启一次（如果它正在运行），其连接会中断。
protection-password-generate = 创建
protection-password-regenerate = 创建新密码
protection-password-own = 你自己的密码
protection-password-enter = 输入…
protection-password-see = 当前密码
protection-password-show = 显示
protection-password-hide = 隐藏
protection-password-without = 不使用密码使用代理
protection-password-remove = 移除
protection-user = 用户名
protection-secret = 密码
protection-unclear = 无法从应答中读取密码。

# On the accounts page
protection-urls = 代理需要用户名和密码。这些按钮会复制完整地址，其中包含密码：
protection-url-socks = 复制带密码的 SOCKS5 URL
protection-url-http = 复制带密码的 HTTP URL
protection-url-copied = 已复制，包含密码

# On the devices page
protection-ssh = 没有可复制的 SSH 命令：这些代理需要密码。nc 无法发送密码，并且缺少 tailsocks 程序。

# The kill switch
protection-kill-switch = 断网开关
protection-kill-hint = 选择了出口节点但没有经过它的路由时，通过此账号代理的连接和名称查询会被拒绝。否则它们会直接发出。
protection-kill-limits = 它不保护不使用这些代理的程序。此账号的 tailscaled 停止后，也没有任何东西受到保护：此时代理已关闭，如果程序被设置为可以直连，就可能直接连接。
protection-around = 允许绕过出口节点
protection-around-on = 可以绕过出口节点
protection-needs = 请先开启断网开关
protection-kill-dns = 出口节点找不到时的公共名称
protection-kill-dns-hint = 公共名称会被直接查询，但只在经过出口节点的所有途径都失败之后。此时本地网络、其 DNS 服务器和公共 DNS 服务器可能看到这些名称和这台电脑的地址。连接仍然被阻止。
protection-kill-cgnat = 100.64.0.0/10 中的其他网络
protection-kill-cgnat-hint = 用于地址与 Tailscale 相同的网络，例如你的运营商的网络。该范围内没有任何 tailnet 设备使用的地址，会绕过出口节点被直接连接。
protection-kill-search = 带有这台电脑搜索域的名称
protection-kill-search-hint = 找不到的名称会在其后加上搜索域再试一次，例如 nas.office 之后试 nas.office.company.example。这个更长的名称（也可能属于另一个网络）可能会绕过出口节点被直接查询。不开启此项时，请写出完整的名称。不含点的名称与以前一样可用。

# Its state in a few words, and as a whole
protection-short-off = 断网开关已关闭
protection-short-ready = 已开启，且已选择出口节点
protection-short-no-exit = 没有出口节点，因此没有任何保护
protection-short-blocking = 正在阻止：没有路由
protection-short-direct-dns = 名称绕过出口节点被查询过
protection-short-not-running = 没有任何保护：tailscaled 未运行
protection-short-unknown = 不知道它是否有效
protection-kill-not-running = 此账号的 tailscaled 未运行，因此断网开关现在不保护任何内容。
protection-kill-unknown = 不知道断网开关现在是否有效。
protection-kill-no-exit = 断网开关已开启，但没有选择出口节点，因此连接可能直接发出。
protection-kill-ready = 断网开关对所选出口节点已开启。tailscaled 没有报告它现在正在阻止任何内容。
protection-kill-blocking = 断网开关正在阻止连接：没有经过所选出口节点的路由。请选择另一个出口节点，或将其关闭。
protection-kill-direct-dns = DNS 无法通过出口节点工作。过去一分钟内，名称已按设置允许的方式被直接查询。

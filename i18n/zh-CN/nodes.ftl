# Messages start with "nodes-". They are about details of devices, and the
# suggested exit node.

# Rows and details
nodes-seen = { $count } { $unit ->
    [minutes] 分钟
    [hours] 小时
   *[days] 天
}前在线
nodes-size = { $amount } { $unit ->
    [b] B
    [kb] kB
    [mb] MB
    [gb] GB
   *[tb] TB
}
nodes-expired = 密钥已过期
nodes-shared-in = 与你共享
nodes-shared-out = 只能连接你的设备
nodes-way-direct = 直连
nodes-way-relay = 中继
nodes-way-peer-relay = 对等中继
nodes-way-idle = 空闲
nodes-way-unknown = 未知

# Details
nodes-group-way = 连接
nodes-group-addresses = 名称和地址
nodes-group-owner = 所有者和访问权限
nodes-group-system = 关于设备
nodes-gone = 此设备已不在网络中。
nodes-not-known = 未知
nodes-name = 完整名称
nodes-state = 状态
nodes-way = 当前连接
nodes-received = 已接收
nodes-sent = 已发送
nodes-addresses = 地址
nodes-owner = 所有者
nodes-tags = 标签
nodes-shared = 共享
nodes-key = 密钥
nodes-key-never = 不会过期
nodes-key-over = 时间已到
nodes-key-in = { $count } { $unit ->
    [minutes] 分钟
    [hours] 小时
   *[days] 天
}后过期
nodes-system = 系统
nodes-model = 型号
nodes-program = 程序
nodes-version = Tailscale 版本
nodes-exit-node = 出口节点
nodes-exit-node-offered = 已提供
nodes-id = ID
nodes-way-problem = 当前连接未知：{ $reason }
nodes-more-problem = 系统的更多信息未知：{ $reason }

# Copy as…
nodes-copy-http = HTTP 地址
nodes-copy-https = HTTPS 地址
nodes-copy-ssh-cmd = 适用于命令提示符的 SSH 命令
nodes-copy-ssh-powershell = 适用于 PowerShell 的 SSH 命令
nodes-url-note = 只在使用此账号代理的程序中有效：SOCKS5 { $proxy }。
nodes-ssh-note = 只通过此账号的代理连接。TailSocks 必须处于开启状态。
nodes-ssh-windows-note = 适用于 Windows 自带的 OpenSSH。只通过此账号的代理连接。TailSocks 必须处于开启状态。
nodes-ssh-missing = 应用旁边缺少程序“tailsocks”，或其路径无法使用，因此这是另一条命令。

# The suggested exit node
nodes-suggest = 推荐的出口节点
nodes-suggest-ask = 推荐
nodes-suggest-hint = 询问合适的出口节点，但不会选中它。
nodes-suggest-asking = 正在询问…
nodes-suggest-long = 这比平常花的时间更长…
nodes-suggest-found = 推荐：{ $name }
nodes-suggest-nearest = tailscaled 不会说明原因。它通常选择中继最近或位置最近的出口节点。如果有多个相同，则任选其一。
nodes-suggest-priority = tailscaled 不会说明原因。在此网络中，它按协调服务器给出的优先级选择。
nodes-suggest-no-reason = tailscaled 不会说明原因。
nodes-suggest-use = 使用它
nodes-suggest-selected = 已选择 { $name }
nodes-suggest-changed = 无法再使用 { $name }
nodes-suggest-none = 服务器没有推荐
nodes-suggest-none-info = 协调服务器没有推荐现在能够连通的出口节点。并非每个协调服务器都会推荐出口节点。你仍然可以在下面选择一个。
nodes-suggest-not-ready = 尚未测量，请几秒后再试
nodes-suggest-not-ready-info = tailscaled 尚未测量连接。
nodes-suggest-unavailable = 此 tailscaled 无法推荐出口节点
nodes-suggest-unknown = 应用无法理解该应答
nodes-suggest-unknown-info = 请更新 TailSocks。
nodes-suggest-failed = 没有推荐：{ $reason }
nodes-suggest-again = 再次询问

# Messages start with "speed-".
speed-title = 速度和历史
speed-line = 当前流量，以及连接的情况
speed-tab = 速度
speed-history = 历史

# The speed
speed-rx = 已接收
speed-tx = 已发送
speed-about = 与其他设备（包括出口节点）之间的加密流量，按 tailscaled 的计数方式统计，包含 WireGuard 自身的数据。绕过 tailnet 的流量、被断网保护拦截的流量、寻找到设备路径的过程，以及 UDP、IP 和中继的头部不计入。
    同时直连和经由中继发送的内容会计两次。已发送的数据包即使系统未能发出也会计入。任何到达 tailscaled UDP 端口的内容都可能被计为已接收。只有在此页面打开，或主页上的磁贴可见时才会测量。
speed-exact = 这是 { $seconds } 秒内的平均值。由于测量时刻的缘故，可能有最多 { $percent }% 的误差。
speed-first = 需要两次测量
speed-tile = 入 { $rx }，出 { $tx }
speed-tile-time = { $seconds } 秒内的平均值
speed-unavailable = 此 tailscaled 不统计其流量
speed-minute = 最近一分钟
speed-graph = 最近一分钟。接收峰值：{ $rx }，发送峰值：{ $tx }
speed-missing = 未测量：{ $seconds } 秒
speed-top = 峰值：{ $speed }
speed-legend = 填充：已接收。线条：已发送。斜线：未测量。
speed-last-gap = 最近一次空缺：{ $reason }

speed-gap-missed = 太久没有测量
speed-gap-failed = 一次测量失败
speed-gap-connection = 没有连接
speed-gap-layer = 后台程序未连接
speed-gap-restarted = tailscaled 已重新启动，或其状态已变化
speed-gap-clock = 电脑曾休眠，或其时钟已更改
speed-gap-inexact = 应答耗时过长，无法精确
speed-gap-reset = tailscaled 重新开始计数

speed-ways = 最近一分钟的路径
speed-ways-about = 接收和发送合计，仅限已测量的时间。WireGuard 的握手和其他小消息也计入。色带显示了这条路径使用的时间。
speed-way-direct = 直连
speed-way-relay = 经由中继
speed-way-peer = 经由另一台设备
speed-way-other = 其他路径
speed-way-unused = 未使用

# The history
speed-hours = { $count } 小时
speed-sum = 这段时间内
speed-connected = 开启期间已连接 { $percent }% 的时间
speed-no-breaks = 无中断
speed-breaks = { $count ->
    [one] { $count } 次中断
   *[other] { $count } 次中断
}
speed-off = 曾处于关闭状态
speed-nothing = 尚未开始观察
speed-since = 观察始于
speed-watched = 首次观察于 { $ago }
speed-gaps = 未知
speed-unwatched = 无人观察 { $count } { $unit ->
    [minutes] 分钟
    [hours] 小时
   *[days] 天
}
speed-history-about = 最近 25 小时的历史，最多 500 次变化。它只保存在内存中，随后台程序重新开始，或在时钟回拨时重新开始。此前的时间、休眠期间，以及没有收到 tailscaled 消息的时刻，都是未知的。这样的时间不算作中断。
    “或更早”表示开始观察时就已经是这样。柱越高，连接越好。斜线部分的时间没有被观察。流量走了哪条路径，只在“速度”标签页中测量。
speed-changes = 变化
speed-more = 更多
speed-seen = 或更早
speed-exit = 出口节点：{ $name }
speed-exit-none = 无出口节点
speed-exit-gone = 一台已不存在的设备

speed-kind-connected = 已连接
speed-kind-blocked = 断网保护已拦截
speed-kind-trouble = 已连接，但有问题
speed-kind-network = 无网络
speed-kind-connecting = 正在连接
speed-kind-you = 需要登录或批准
speed-kind-disconnected = 已断开
speed-kind-stopped = 已关闭
speed-kind-failed = 错误
speed-kind-unknown = 无人观察

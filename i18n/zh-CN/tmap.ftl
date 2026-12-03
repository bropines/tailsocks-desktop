# Messages start with "tmap-". They are about the map of the tailnet.

tmap-open = Tailnet 地图
tmap-open-line = 按连接方式和角色显示设备
tmap-title = Tailnet 地图
tmap-info = 本设备位于中间。圆环表示流量如何到达每台设备：直连、经由中继、在线但路径尚未检查和离线。
    标记含义：小而暗的点表示离线，实心灰点表示在线但路径尚未检查，绿点表示直连，带圆环的蓝点表示经由中继（悬停可查看中继），带圆环的强调色点是本设备。点旁的小方块是正在使用的出口节点，小菱形是子网路由器。
    设备是直连还是经由中继，只有在有流量发往它之后才能知道。“检查路径”会发送几个 ping，之后标记显示 tailscaled 报告的结果。
    线越宽，流量越快。速度是两次应答之间的平均值。显示虚线表示未知，例如在新的 WireGuard 握手之后：此时字节数可能被重新计数。这样的设备也会留在“当前有流量”中。
    拖动地图可移动它。滚轮、Ctrl 加滚轮、双指捏合和按钮可缩放。键盘操作：方向键移动，加号和减号缩放，0 显示全部。
    “+N”表示放不下的设备。点击它查看列表，或放大地图。
    列表中有同样的设备，以及子网路由器及其路由。

tmap-view-map = 地图
tmap-view-list = 列表
tmap-view-routes = 路由
tmap-group-route = 路由
tmap-hub-derp = DERP 中继 { $name }
tmap-hub-peer = 另一台设备的中继，{ $name }
tmap-hub-others = 经由其他中继
tmap-hub-heard = { $title }，{ $count ->
    [one] { $count } 台设备
   *[other] { $count } 台设备
}。打开按中继分类的设备列表。
tmap-zoom-in = 放大
tmap-zoom-out = 缩小
tmap-zoom-home = 显示全部

tmap-online-only = 仅在线
tmap-owner-all = 所有所有者
tmap-owner-mine = 我的
tmap-owner-name = 所有者：{ $owner }
tmap-tag-all = 所有标签
tmap-tag-name = 标签：{ $tag }
tmap-ring-only = 仅 { $ring }：显示全部
tmap-showing = 显示 { $count } / { $of } 台设备
tmap-group-by = 分组依据：{ $by }
tmap-group-way = 连接
tmap-group-role = 角色
tmap-group-owner = 所有者
tmap-group-system = 系统
tmap-group-state = 状态
tmap-state-used = 已选定路径
tmap-search = 名称、地址或系统
tmap-more = 更多筛选
tmap-more-count = 筛选：{ $count }
tmap-more-path = 路径
tmap-busy = 当前有流量
tmap-speed-unknown = 目前不知道速度
tmap-speed-none = 无流量
tmap-path-relay = 经由 DERP
tmap-path-peer = 经由另一台设备
tmap-os-other = 其他或未知

tmap-ring-direct = 直连
tmap-ring-relay = 中继
tmap-ring-unknown = 在线，路径尚未检查
tmap-ring-offline = 离线
tmap-ring-stale = 未知
tmap-legend = { $ring }：{ $count }
tmap-map-name = 含 { $count } 台设备的 Tailnet 地图，本设备也在其中。{ $summary }。方向键移动，加号和减号缩放，0 显示全部。列表中有同样的设备。

tmap-this = 本设备
tmap-node-name = { $name }，{ $ring }
tmap-group-more = +{ $count }
tmap-group-name = 另有 { $count } 台设备，{ $ring }。打开它们的列表。

tmap-role-routers = 子网路由器
tmap-role-exits = 出口节点
tmap-role-others = 其他设备
tmap-role-router = 子网路由器
tmap-role-exit = 出口节点
tmap-routes-line = 路由：{ $routes }
tmap-routes-unknown = 目前不知道哪些设备是子网路由器，因此它们没有单独成组。

tmap-expanded = 展开
tmap-collapsed = 收起
tmap-group-heard = { $title }，{ $count } 台设备，{ $state }

tmap-places-failed = 无法查询路由和位置：{ $reason }
tmap-retry = 重试

tmap-empty = 没有匹配的设备
tmap-empty-line = 这些筛选条件下没有设备。
tmap-clear = 清除筛选

tmap-check = 检查路径
tmap-check-stop = 停止
tmap-check-progress = 正在检查：{ $n } / { $count }
tmap-check-done = { $count } 台设备中有 { $n } 台应答。标记跟随 tailscaled 的状态，该状态每隔几秒重新读取。
tmap-check-blocked = 只有在本设备拥有 tailnet 的当前信息时才能检查路径。
tmap-check-info = tailscaled 只有在有流量发往设备之后，才知道它是直连还是经由中继。此操作会向在线设备分批发送几个 ping，之后标记显示 tailscaled 报告的结果。没有应答的设备保持“未检查”：不做任何猜测。
tmap-badge-exit-used = 正在使用的出口节点
tmap-card-ips = 地址：{ $value }
tmap-card-os = 系统：{ $value }
tmap-card-path = 路径：{ $value }
tmap-card-seen = 最后在线：{ $value }
tmap-card-role = 角色：{ $value }
tmap-card-ping-result = Ping：{ $value }
tmap-card-copy = 复制 IP
tmap-card-ping = Ping
tmap-card-open = 打开设备页面
tmap-card-close = 关闭
tmap-card-empty = 点击设备即可查看其卡片。

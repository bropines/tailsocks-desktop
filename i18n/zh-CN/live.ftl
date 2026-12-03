# Messages start with "live-".
live-title = 实时状态
live-line = 账号此刻在做什么
live-hint = 本页打开期间每隔几秒更新
live-about = “设置”显示账号的代理是否在其端口上监听，日志中有其错误。报告中有相同的数字，但没有中继的名称。

live-runs = 期望与实际
live-on = 正在运行，符合你的期望
live-starting = 正在启动，符合你的期望
live-not-on = 你希望它运行，但它没有运行
live-off = 已关闭，符合你的期望
live-not-off = 你已将其关闭，但并不确定

live-state = tailscaled 的状态
live-no-process = 未运行
live-no-warnings = 无

live-relay = 自有中继
live-relay-hint = 在有直连路径之前，其他设备通过此中继访问这台设备。如果 tailscaled 与它没有连接，会有警告。
live-no-relay = 未选择
live-not-connected = 未连接

live-ways = 通往设备的路径
live-direct = 直连：{ $count }
live-relayed = 通过中继：{ $count }
live-peer-relay = 通过另一台设备：{ $count }
live-way-unknown = 路径未知：{ $count }
live-quiet = 最近没有发送任何内容

live-traffic = 流量
live-traffic-hint = 此账号的 tailscaled 与它目前所知设备之间的流量。数字可能变小，例如在它重新启动之后。
live-bytes = 已接收 { $rx }，已发送 { $tx }

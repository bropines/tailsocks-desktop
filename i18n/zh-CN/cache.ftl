# Messages start with "cache-".
cache-title = 不依赖服务器启动
cache-use = 从已保存的网络映射启动
cache-use-hint = tailscaled 可以在这台电脑上保存网络的最近一次映射。启动后，它会在协调服务器应答之前先连接你的设备，即使服务器被封锁或响应缓慢。在服务器应答之前，新增和移除的设备以及更改的规则都是未知的。服务器会为每台设备决定是否允许其保留映射。Headscale 可能不支持此功能。
cache-old-hint = 如果你关闭此项，tailscaled 就不使用也不保存映射，TailSocks 会在每次启动后请求它删除旧映射。它不会说明是否成功，也不会说明映射有多大。
cache-allowed = 服务器允许
cache-refused = 服务器不允许
cache-offline = 没有服务器：使用现有的映射
cache-unknown = 连接后可查看服务器是否允许
cache-not-deleted = 旧映射可能仍然存在
cache-clear = 删除已保存的网络映射
cache-clear-hint = 这只针对此账号，并且 tailscaled 必须在运行。如果上面的设置已开启且服务器允许，下一个映射会被再次保存。
cache-clear-button = 删除
cache-asked = 已请求 tailscaled 删除

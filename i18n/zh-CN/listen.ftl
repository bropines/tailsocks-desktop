# Messages start with "listen-".
listen-title = 程序的端口
listen-line = 仅在点击后查看
listen-hint = 查找这台电脑上的程序等待连接的 TCP 端口，包括只监听 localhost 的：在代理模式下，tailscaled 会把连接转交给 127.0.0.1。它不会向这些端口发起任何连接，也不会更改任何内容。不会查找 UDP，因此那里仍可能有可被访问的内容。
listen-reach = “开放”是指此账号的设置所允许的。哪些设备可以连接由 tailnet 的规则决定。如果 Serve 使用同一端口，它们访问到的是 Serve 共享的内容。这不涉及本地网络。
listen-look = 查看
listen-found = TCP 端口：{ $count }
listen-no-program = 程序未知
listen-open = 按规则向 tailnet 开放
listen-maybe = 开放，除非传入连接被阻止
listen-blocked = 传入连接被阻止
listen-closed = 对 tailnet 关闭
listen-incomplete = 系统不显示其他用户的端口

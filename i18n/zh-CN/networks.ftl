# Messages start with "networks-", and the title is "networks".

networks = 绕过断网保护的网络
networks-hint = 开启断网保护后，NetBird 等其他 VPN 以及本地网络可能无法通过此账号的代理访问。到你在此允许的网络的连接会直接发出，绕过出口节点，出口节点正常工作时也是如此。不会自动允许任何网络。
networks-off-hint = 如果某个网络所属的 VPN 已关闭，到其地址的连接会走普通网络。那里可能有别人使用这些地址。
networks-first-hint = tailnet 中设备的地址以及此账号使用的子网，始终走 tailnet。在账号知道它们之前，不会允许任何内容。
networks-dns-hint = 允许的网络中的 DNS 服务器也会被直接查询，但不使用 HTTPS。选择出口节点时，它只会收到公共域名，以及 tailnet 自己发给它的域名。
networks-allowed = 已允许的网络
networks-none = 没有网络
networks-count = 绕过断网保护：{ $count }
networks-remove = 移除
networks-allow = 允许

networks-found = 其他 VPN 的网络
networks-search = 搜索网络
networks-search-hint = 不会搜索看起来像以太网的 VPN、公共网络和单个地址。找到的任何网络都不会被自动允许。
networks-found-none = 没有找到其他网络
networks-found-error = 未能全部找到：{ $reason }
networks-not-connected = 未知：没有连接
networks-unclear = 无法从应答中读取网络。
networks-again = 再找一次
networks-program = { $program }，位于接口 { $interface }。程序是根据运行的内容和接口猜测的。
networks-interface = 位于接口 { $interface }。

# Each warning in a few words, and as a whole
networks-tailnet-short = tailnet 的地址
networks-tailnet = 其中包含 tailnet 的地址。它们仍然走 tailnet，而不是另一个网络：{ $what }
networks-tailnet-unknown-short = tailnet 的地址：未知
networks-tailnet-unknown = 不知道其中是否包含 tailnet 的地址。
networks-public-short = 互联网上的地址
networks-public = 其中包含互联网上的地址。它们的所有者会看到这台电脑的地址，而不是出口节点的地址。
networks-dns-short = 账号的 DNS 服务器
networks-dns = 账号的这些 DNS 服务器在其中：{ $servers }。如果账号向它们查询，它们以及沿途的网络可以看到域名和这台电脑的地址。
networks-cgnat-short = 整个 100.64.0.0/10 已被允许
networks-cgnat = “保护”已经允许整个 100.64.0.0/10（tailnet 除外）。请关闭它，才能只允许单个网络。

networks-add = 另一个网络
networks-add-hint = 例如家里的网络：192.168.1.0/24

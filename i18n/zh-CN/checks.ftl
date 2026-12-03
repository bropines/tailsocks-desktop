# The admin console: checks in the background
checks-title = 后台检查
checks-switch = 在后台检查
checks-info = TailSocks 大约每六小时读取一次此配置的设备、用户和密钥。如果有新的待处理事项，你会收到通知，其中只有配置名称和一个数字。必须在设置中打开通知，并且应用必须正在运行。后台程序结束时检查也会停止。
checks-ask = 在后台检查“{ $name }”？
checks-ask-what = TailSocks 将大约每六小时读取一次此配置的设备、用户和密钥，无需每次询问。它不会更改任何内容。
checks-ask-stops = 如果此连接、其出口节点、需要你同意的风险、任一账号的断网保护或 TUN 的状态发生变化，连续出错三次，或后台程序结束，检查就会停止。之后你需要重新打开。
checks-yes = 打开
checks-again = 重新打开
checks-way-direct = 它们只使用直连，和此配置一样。使用 TUN 时，则经由 TUN。
checks-way-proxy = 它们只使用代理 { $proxy }，和此配置一样。
checks-way-account = 它们只经由账号“{ $name }”。如果它未连接，则不会发送任何内容。
checks-running = 正在检查…
checks-next = 下一次在 { $span }后
checks-last = 上次应答于{ $ago }。发现待处理：{ $count }
checks-unknown = 未知：{ $parts }
checks-error = 错误：{ $reason }

admin-stop-start = 已停止：需要再次获得你的许可
admin-stop-way = 已停止：连接、其出口节点或风险、断网保护或 TUN 可能已发生变化
admin-stop-refused = 已停止：服务器拒绝了令牌或密钥
admin-stop-errors = 出错后已停止

# Messages start with "ptpl-". They are about the templates of the policy. Their own texts come from the layer.
ptpl-title = 模板
ptpl-intro = 模板只会向你的文本中添加内容。之后请检查更改并照常保存。
ptpl-added = 已添加到你的文本。尚未保存。
ptpl-back = 所有模板
ptpl-missing = 此版本的后台程序没有这个模板
ptpl-unusable = Headscale 无法使用的模板：{ $count }
ptpl-partial = Headscale 只支持其中一部分
ptpl-partial-line = 查看缺少什么
ptpl-required = 必填
ptpl-optional = 可选
ptpl-add-value = 添加
ptpl-remove = 移除
ptpl-plan = 显示它会添加什么
ptpl-planning = 正在计算…
ptpl-noted = 文本中已有
ptpl-broad = 这代表的设备太多：{ $names }
ptpl-kept = 已存在：{ $count }
ptpl-existing = 文本中有 { $value }
ptpl-add-info = 这只会更改你的文本。不会发送或保存任何内容。
ptpl-add = 添加到我的文本

ptpl-category-access = 访问
ptpl-category-baseline = 基础
ptpl-category-dns = DNS
ptpl-category-exit-nodes = 出口节点
ptpl-category-funnel = Funnel
ptpl-category-guests = 访客
ptpl-category-k8s = Kubernetes
ptpl-category-relays = 对等中继
ptpl-category-remote-management = 远程管理
ptpl-category-ssh = SSH
ptpl-category-subnets = 子网
ptpl-category-taildrive = Taildrive

ptpl-problem-missing = 缺少一个值
ptpl-problem-bad-value = 此值不合适
ptpl-problem-self-without-owner = “自己的设备”需要用户，而带标签的设备没有所有者
ptpl-problem-not-on-headscale = Headscale 没有这个
ptpl-problem-conflict = 此名称已对应另一个地址
ptpl-problem-unwritable = 无法添加到此文本
ptpl-problem-unreadable = 请先更正文本：它现在不是策略
ptpl-problem-nothing-to-add = 没有可添加的内容
ptpl-problem-empty = 值为空
ptpl-problem-not-allowed-here = 此处不允许
ptpl-problem-undefined = 文本中尚未定义
ptpl-problem-bad-ports = 端口有误
ptpl-problem-needs-one-port = 需要恰好一个端口
ptpl-problem-unknown-form = 未知的值类型
ptpl-problem-unknown-autogroup = 未知的 autogroup，可能是新的

ptpl-relay-cannot-relay = 手机和电视不能作为中继
ptpl-relay-too-old = 需要 Tailscale 1.86 或更高版本
ptpl-relay-shared = 属于另一个 tailnet

ptpl-here = 在这台电脑上
ptpl-here-tailsocks-remote = 用于管理手机和电视，以及这台电脑
ptpl-here-tailsocks-remote-info = 它会开放受管设备的 TCP 端口 28115。那里必须开启远程管理，且每台设备都需要配对。只有在设置中为账号开启此功能，才能管理这台电脑。

ptpl-download = 下载更新的模板
ptpl-download-info = 仅在你点击时才会下载：模板来自 { $url }，通过此配置自己的连接（其账号或代理）下载。它们只是数据：其中的内容都不会运行，它们生成的任何文本都会先显示给你检查，然后才会保存。如果下载失败，内置模板仍可使用。
ptpl-downloading = 正在下载…
ptpl-download-failed = 未下载：{ $error }
ptpl-download-when = 下载于{ $ago }，使用中：{ $count }
ptpl-download-done = 已下载。新增：{ $added }，比内置的更新：{ $newer }
ptpl-download-not-kept = 在程序结束前有效，但无法保存：{ $error }
ptpl-download-skipped = 未使用：{ $file }。{ $reason }
ptpl-downloaded = 已下载，版本 { $version }

# AI agents (MCP).

agents-title = AI 代理（MCP）
agents-line = 仅凭令牌访问
agents-experimental = 实验性功能：目前已关闭。开启后即可使用。
agents-state = AI 代理的访问
agents-state-hint = Claude Code 或 Codex 等程序可以通过“tailsocks mcp”使用 TailSocks。没有令牌什么都无法进行，连读取或工具列表都不行。后台程序会在每次调用时检查令牌的权限。
agents-limits = 代理永远拿不到密钥、密码、令牌或登录链接。它不能创建、查看或更改令牌。它能看到设备的名称和地址，其程序可能会把这些发送给其模型的提供方。
agents-threat = 令牌可以防止代理出错，并将多个代理的权限分开。它无法防御以你的身份运行的恶意程序：那种程序无需令牌就能控制 TailSocks。
agents-untrusted = 对代理而言，来自网络的名称和消息会被标记为数据而不是指令。但它仍可能信以为真。
agents-unknown = 未知
agents-older = 后台程序版本过旧
agents-refused = 全部被拒绝：无法读取令牌
agents-off = 没有令牌，因此无法访问
agents-count = { $count ->
    [one] { $count } 个令牌
   *[other] { $count } 个令牌
}
agents-problem = 代理被拒绝
agents-unsaved = 更改未保存

# A new token
agents-created = 新令牌
agents-created-once = 请现在保存：它不会再显示在任何地方。不要在聊天中把它发给代理。最好保存在只有你能读取的文件中。
agents-copy = 复制
agents-created-close = 我已保存令牌

# The list
agents-tokens = 令牌
agents-list = 令牌列表
agents-none = 还没有令牌
agents-change = 更改
agents-revoke = 删除
agents-expired = 已过期
agents-until-never = 永不过期
agents-until = 剩余 { $count } { $unit ->
    [minutes] 分钟
    [hours] 小时
   *[days] 天
}
agents-for-all = 适用于所有账号，包括新账号。
agents-for = 仅适用于这些账号：{ $names }
agents-account-gone = 已删除的账号
agents-made = 创建于：{ $ago }
agents-last = 最后一次调用：{ $call }
agents-last-none = 尚无调用。

# Creating and changing
agents-new = 为代理创建新令牌
agents-new-hint = 最好为每个程序各建一个。这样日志会显示谁做了什么，你也可以分别结束每个程序的访问。
agents-new-button = 创建
agents-change-title = 更改令牌
agents-name = 令牌名称
agents-name-hint = 例如程序的名称。日志会显示它。
agents-level = 允许做什么
agents-level-read = 只读
agents-level-read-hint = 只读：代理可以查看状态、设备、警告、文件列表和不含机密的日志。它不能更改任何内容。
agents-level-ask = 每次更改都询问
agents-level-ask-hint = 每次更改都询问：代理还可以建议更改。每项更改都需要你在应用中同意。
agents-level-normal = 有风险的才询问
agents-level-normal-hint = 有风险的才询问：让环境更安全的操作和网络测试无需询问。其他一切都需要你同意。
agents-level-full = 完全访问
agents-level-full-hint = 完全访问：不询问，有风险的更改之前也不问。机密、令牌和 TailSocks 自己的询问，在任何级别下都不可触及。
agents-level-other = 未知：{ $level }
agents-lifetime = 有效期
agents-lifetime-hint = 从你保存时开始计算。过期的令牌无法访问，但仍保留在列表中。
agents-lifetime-same = 不更改
agents-lifetime-never = 无期限
agents-lifetime-days = { $count ->
    [one] { $count } 天
   *[other] { $count } 天
}
agents-all = 所有账号
agents-all-hint = 包括你以后添加的账号。关闭后，令牌看不到其他账号，连名称也看不到。
agents-accounts = 可使用的账号
agents-choose = 请至少选择一个账号
agents-changed = 令牌在此期间已被更改。请重新打开。
agents-save = 更改
agents-create = 正在创建令牌
agents-create-button = 创建

# The question before it can do more
agents-ask = 允许“{ $name }”做更多事？
agents-ask-yes = 允许
agents-ask-all = 它将开放所有账号，包括新账号。
agents-ask-accounts = 它还将开放这些账号：{ $names }
agents-ask-longer = 有效期将为：{ $lifetime }。这比现在更晚，或者它将重新生效。
agents-ask-level = 允许做什么保持不变：{ $level }
agents-ask-new-level = 允许做什么：{ $level }
agents-gain-ask = 代理可以就任何更改向你询问。没有你在应用中的同意，什么都不会发生，每次同意只对一次调用有效。
agents-gain-normal = 无需询问，代理就可以开启断网开关，这会重启账号并中断其连接。它还可以阻止传入连接、对 tailnet 关闭代理和其他端口、保存收到的文件，以及测试网络。
agents-gain-risky = 其他一切都需要你在应用中同意，例如启动和停止账号、出口节点，以及一切会削弱保护的操作。
agents-gain-full = 代理可以做其工具能做的一切，TailSocks 不会就其中任何一项询问你。它可能被读到的文字误导。
agents-gain-exit = 它可以打开绕过受保护出口节点的途径：关闭断网开关或添加例外、移除或替换出口节点、使用其他设备的子网、更改 DNS 服务器和代理端口，以及停止或断开账号。网站和你的运营商随后可能看到你的真实地址。
agents-gain-stop = 它可以启动并连接你已停止或断开的账号。
agents-gain-open = 它可以开放你的代理（甚至不设密码），以及这台电脑对 tailnet 的其他端口。它还可以在 DNS 中查询任何名称，从而把读到的数据发送出去，也可以发送这台电脑上的任何文件。
agents-gain-never = 即便如此，它也拿不到密钥、密码和令牌，不能更改自己的级别，不能回答 TailSocks 的询问，也不能开放 TailSocks 始终关闭的端口。

# Ending all
agents-end = 结束所有代理的访问
agents-end-hint = 删除所有令牌。即使无法读取它们，这也有效。已经开始的调用无法停止，但代理拿不到它的应答。
agents-end-button = 全部删除
agents-end-question = 删除所有代理令牌？
agents-end-yes = 全部删除
agents-end-what = 所有代理会立即失去访问权限。要恢复，需要新的令牌。

# Setting up the agent's program
agents-setup = 连接程序
agents-snippet = 其设置示例
agents-snippet-hint = 其中没有令牌。请把令牌保存在只有你能读取的文件中，并把该文件的路径填入示例。TailSocks 不会更改其他程序的设置，它们的格式可能不同。
agents-check-hint = 检查连接：使用相同的环境变量运行“tailsocks mcp --check”。它不会显示令牌。
agents-copy-snippet = 复制
agents-no-program = tailsocks 程序不在应用旁边

# The journal
agents-journal = 最近的调用
agents-journal-all = 显示全部
agents-journal-problem = 日志不完整
agents-who-unknown = 未知令牌
agents-result-done = 已完成
agents-result-failed = 错误
agents-result-refused = 已拒绝
agents-result-no = 你拒绝了
agents-result-expired = 无应答
agents-result-unknown = 结果未知

# A question waits
agents-waits = 有 AI 代理在等待你的答复
agents-waits-text = 它想更改某些内容。如果两分钟内你没有答复，就不会执行任何操作。
agents-waits-open = 打开
agents-notify = 有 AI 代理在等待你的答复。打开 TailSocks 查看详情。
agents-questions = 等待你的答复
agents-question-from = 来自 { $name }
agents-question-look = 查看
agents-question-no = 拒绝
agents-question-yes = 允许一次
agents-question-close = 关闭
agents-question-who = 代理：{ $name }
agents-question-account = 账号：{ $name }
agents-question-once = 你的同意仅针对这一件事，且只有一次。如果在此之前有任何变化，就不会执行任何操作。
agents-question-unknown = 此版本的应用不了解其中的全部内容，因此只能拒绝。请更新 TailSocks。

# What the agent wants
agents-do-unknown = 未知操作：{ $tool }
agents-do-start-account = 启动“{ $name }”？
agents-do-stop-account = 停止“{ $name }”？
agents-do-connect-account = 将“{ $name }”连接到其网络？
agents-do-disconnect-account = 将“{ $name }”从其网络断开？
agents-do-select-exit-node = 更改“{ $name }”的出口节点？
agents-do-clear-exit-node = “{ $name }”不使用出口节点？
agents-do-turn-on-kill-switch = 开启“{ $name }”的断网开关？
agents-do-turn-off-kill-switch = 关闭“{ $name }”的断网开关？
agents-do-set-kill-switch-exceptions = 更改“{ $name }”中可绕过出口节点的内容？
agents-do-set-network-options = 更改“{ $name }”的网络设置？
agents-do-block-incoming = 阻止“{ $name }”的传入连接？
agents-do-allow-incoming = 允许“{ $name }”的传入连接？
agents-do-close-proxies-to-tailnet = 对 tailnet 关闭“{ $name }”的代理？
agents-do-open-proxies-to-tailnet = 对 tailnet 开放“{ $name }”的代理？
agents-do-close-other-ports = 对 tailnet 关闭“{ $name }”的其他端口？
agents-do-open-other-ports = 对 tailnet 开放“{ $name }”的其他端口？
agents-do-set-proxy-ports = 更改“{ $name }”的代理端口？
agents-do-set-dns-servers = 更改“{ $name }”的 DNS 服务器？
agents-do-save-received-files = 保存“{ $name }”收到的文件？
agents-do-send-file = 通过“{ $name }”发送文件？
agents-do-ping-device = 通过“{ $name }”ping 某台设备？
agents-do-check-network = 测试“{ $name }”的网络？
agents-do-look-up-name = 通过“{ $name }”查询某个名称？
agents-do-set-serve = 将“{ $name }”的本地服务器共享给其 tailnet？
agents-do-set-funnel = 更改“{ $name }”的 Funnel？
agents-do-share-folder = 通过“{ $name }”共享文件夹？
agents-do-unshare-folder = 停止共享“{ $name }”的文件夹？
agents-do-start-tailcat = 启动 TailCat 隧道？
agents-do-stop-tailcat = 停止 TailCat 隧道？
agents-do-set-node-options = 更改“{ $name }”向其 tailnet 提供的内容？
agents-do-set-allowed-networks = 更改“{ $name }”绕过出口节点的网络？

# Exactly what it would do
agents-value-on = 开
agents-value-off = 关
agents-value-default = 默认
agents-value-none = 无
agents-detail-stopped-by-tailsocks = TailSocks 自己为了保护你而将其停止
agents-detail-exit-node-before = 当前出口节点
agents-detail-exit-node = 新出口节点
agents-detail-device = 设备
agents-detail-device-id = 设备 ID
agents-detail-kill-dns = 绕过出口节点的公共名称
agents-detail-kill-cgnat = 绕过出口节点的 100.64.0.0/10 中的其他网络
agents-detail-kill-search = 绕过出口节点、使用这台电脑搜索域的名称
agents-detail-use-subnets = 其他设备的子网
agents-detail-exit-node-lan = 绕过出口节点的本地网络
agents-detail-tailnet-dns = tailnet 的 DNS
agents-detail-open-socks = 对 tailnet 开放的 SOCKS5
agents-detail-open-http = 对 tailnet 开放的 HTTP 代理
agents-detail-proxy-password = 代理密码
agents-detail-ports-before = 当前代理
agents-detail-socks-port = 新 SOCKS5 端口
agents-detail-http-port = 新 HTTP 端口
agents-detail-dns-before = 当前 DNS 服务器
agents-detail-dns-servers = 新 DNS 服务器
agents-detail-dns-name = 名称
agents-detail-dns-type = 记录类型
agents-detail-path = 完整路径
agents-detail-file-size = 文件大小
agents-detail-funnel = Funnel（向整个互联网开放）
agents-detail-funnel-ports = Funnel 端口
agents-detail-serve-target = 指向（这台电脑上）
agents-detail-serve-opens = 将可访问
agents-detail-serve-closes = 将不再可访问
agents-detail-drive-name = 共享名称
agents-detail-drive-folder = 将可访问的文件夹
agents-detail-tailcat-name = 隧道
agents-detail-tailcat-forwards = 转发
agents-detail-tailcat-targets = 提供（这台电脑的端口）
agents-detail-tailcat-access = 谁可以连接
agents-detail-tailcat-insecure = 不检查中继的 TLS
agents-detail-tailcat-protected = Kill switch 不保护它的账户
agents-detail-node-exit-node = 作为出口节点提供
agents-detail-node-routes = 提供的子网
agents-detail-node-tags = 标签
agents-detail-node-app-connector = 应用连接器
agents-detail-node-relay = 对等中继 UDP 端口
agents-detail-node-posture = 设备状态检查（posture）
agents-detail-node-ssh = Tailscale SSH
agents-detail-networks-before = 当前绕过出口节点的网络
agents-detail-networks = 新的绕过出口节点的网络

# What it may break, where the app has no question of its own
agents-risk-stopped = 可能有人是故意停止或断开此账号的。程序将再次可以使用其代理，其网络中的设备可以访问你共享的内容，并且重启后它仍会保持开启。
agents-risk-direct = 通过此账号代理的连接随后可能绕过你现在保护的出口节点而直接发出。网站和你的运营商可能看到这台电脑的真实地址。
agents-risk-exit = 这台设备及其提供方将看到你的流量，而不再是你现在使用的出口节点。断网开关保护的是新的出口节点，而不是旧的。请核对名称和 ID：设备的名称由其自己决定。
agents-risk-subnets = 访问其他设备子网的连接随后会经过这些设备，而不是出口节点。子网由其管理员决定，其中也可能包含公网地址。
agents-risk-incoming = 如果网络规则允许，此账号 tailnet 中的设备随后可以连接这台电脑。它们可以访问你在那里共享和开放的一切。
agents-risk-no-password = 未设置密码，因此任何能够连接的设备都可以使用这些代理。
agents-risk-ports = 使用旧端口的程序会失去代理，并可能绕过受保护的出口节点而直接连接。没有人会替你更改它们的设置。
agents-risk-ping = 这台设备会看到这台电脑在询问。断网开关不适用于 tailnet 内的 ping。
agents-risk-name = DNS 服务器会看到这个名称。代理可以把数据放进名称里并以此发送出去。请检查该名称是否合理。
agents-risk-send-file = 此文件会离开这台电脑并发送到该设备。请核对完整路径、大小和设备：代理可以选择这台电脑上的任何文件。
agents-risk-serve = 此账户 tailnet 中的设备在网络规则允许的范围内可以访问这个目标，而它提供的内容可能是私密的。设备的完整名称可能出现在公开的证书日志中。不会向互联网开放任何内容。
agents-risk-funnel = 互联网上的任何人都能访问这些条目，而不只是你的 tailnet。请核对每个端口及其指向。
agents-risk-share = 此账户 tailnet 中的设备可以读取这些文件夹中的文件，网络规则允许时还能修改或删除。请核对路径：文件夹由代理选择。
agents-risk-tailcat = TailCat 隧道不属于任何账户：它会绕过所有出口节点和 kill switch。能使用提供端口的隧道的人就能访问这些端口。用户可能是有意停止它的。
agents-risk-tailcat-insecure = TLS 不检查中继是谁，因此流量可能被截获。
agents-risk-node = 这台电脑将向其 tailnet 提供更多内容：如果网络管理员批准，其他设备可以经由它发送流量或访问它的网络。标签和 SSH 会改变谁可以连接。未指定的保持不变；列表会替换旧的。
agents-risk-networks = 发往这些网络的流量会绕过出口节点和 kill switch 直接发出，网站和你的运营商能看到这台电脑的真实地址。如果账户正在运行，它会重启一次。

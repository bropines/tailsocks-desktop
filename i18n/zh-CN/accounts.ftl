# Messages start with "accounts-".

accounts-several = 所有账号可以同时连接。
accounts-buttons = “断开连接”会离开 tailnet，但代理继续运行。“停止”会连代理一起结束，你仍保持登录。
accounts-choose = 在其他页面上显示
accounts-chosen = 在其他页面上显示
accounts-choose-exit = 选择出口节点
accounts-settings = 账号设置
accounts-more = 更多操作：{ $name }
accounts-failed = 无法对该账号执行此操作

accounts-state-stopped = 已停止
accounts-state-starting = 正在启动…
accounts-state-waiting = 出了问题。很快会重新启动。
accounts-state-failed = 无法工作，也不会自行重新启动
accounts-state-no-state = 正在等待协调服务器。如果等待很久，请重新登录。
accounts-state-needs-login = 需要登录
accounts-state-needs-approval = 正在等待 tailnet 管理员批准此设备
accounts-state-disconnected = 已断开
accounts-state-connecting = 正在连接…
accounts-state-connected = 已连接
accounts-state-other-user = 这台电脑的另一个用户正在使用它
accounts-state-unknown = 未知状态：{ $state }
accounts-last-known = 最后已知状态：{ $state }

accounts-start = 启动
accounts-start-hint = 启动此账号及其代理
accounts-stop = 停止
accounts-stop-hint = 结束此账号及其代理。你仍保持登录。
accounts-connect = 连接
accounts-connect-hint = 连接到 tailnet
accounts-disconnect = 断开连接
accounts-disconnect-hint = 与 tailnet 断开。代理继续运行，但无法访问 tailnet。

accounts-direct = 登录之前，程序会直接连接
accounts-login-direct = 你尚未登录。在登录之前，使用此账号代理的程序会绕过 Tailscale 直接连接。要避免这种情况，请停止账号。
accounts-login = 登录
accounts-login-hint = 获取用于在浏览器中登录的链接
accounts-login-sent = 正在等待协调服务器…
accounts-open-browser = 在浏览器中打开
accounts-new-link = 获取新链接
accounts-new-link-title = 为“{ $name }”获取新链接？
accounts-new-link-text = 这会中断正在进行的登录，其链接可能失效。
accounts-with-key = 使用认证密钥登录
accounts-key-hint = TailSocks 只使用该密钥一次，不会保存它。

accounts-socks = SOCKS5
accounts-http = HTTP
accounts-copy = 复制
accounts-copied = 已复制
accounts-close = 关闭
accounts-cancel = 取消

accounts-add = 添加账号
accounts-new = 新账号
accounts-name = 名称
accounts-own-server = 我自己的服务器，例如 Headscale
accounts-server-address = 协调服务器的地址（http:// 或 https://）
accounts-more-options = 高级
accounts-with-proxy = 已为协调服务器选择代理
accounts-add-start = 添加并启动
accounts-unclear-answer = 无法确定账号是否已添加。无法读取应答：

accounts-remove = 移除…
accounts-remove-title = 移除“{ $name }”？
accounts-remove-keys = 这台电脑会删除该账号的密钥。此操作无法撤销：要再次在这里使用该账号，你必须重新添加它，并以新设备的身份登录。
accounts-remove-device = 在你于那里移除之前，这台设备仍留在 tailnet 中，例如在协调服务器的管理面板中。
accounts-remove-stop-first = 只能移除已停止的账号。请先停止它。
accounts-remove-now = 移除

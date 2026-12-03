# Messages start with "widget-". The app uses widget-problem. The others are
# for the widgets and Shortcuts of macOS: scripts/widget-strings.py makes their
# String Catalogs from them. { $name } becomes %@ there, @app the name of the app.

widget-problem = 无法更新 macOS 小组件。
widget-name-status = TailSocks
widget-desc-status = 账户的状态及其出口节点。
widget-name-accounts = 账户
widget-desc-accounts = 最多四个账户，各有开关。
widget-name-overview = 账户与保护
widget-desc-overview = 账户的开关、出口节点和终止开关。
widget-not-running = TailSocks 未运行。
widget-no-data = 打开一次 TailSocks，此处就会显示其状态。
widget-newer = 请更新 TailSocks 以在此处显示其状态。
widget-no-accounts = 没有账户。
widget-open = 打开 TailSocks
widget-exit = 出口节点：{ $name }
widget-exit-none = 无出口节点
widget-choose-exit = 出口节点…
widget-kill-on = 终止开关已开启
widget-kill-off = 终止开关已关闭
widget-kill-unknown = 终止开关状态未知
widget-intent-connect = 连接
widget-intent-connect-desc = 如果托盘菜单当前提供此操作，则连接 TailSocks 账户。
widget-intent-disconnect = 断开
widget-intent-disconnect-desc = 如果托盘菜单当前提供此操作，则断开 TailSocks 账户。
widget-intent-toggle = 开启或关闭账户
widget-intent-toggle-desc = 执行托盘菜单中该账户按钮当前的操作。
widget-intent-exit = 设置出口节点
widget-intent-exit-desc = 如果托盘菜单当前提供，则为账户选择出口节点。
widget-intent-status = 获取 TailSocks 状态
widget-intent-status-desc = 每个账户的状态，与托盘菜单显示的一致。
widget-intent-send = 通过 Taildrop 发送
widget-intent-send-desc = 用这些文件打开 TailSocks 的发送窗口。不在那里点击就不会发送任何内容。
widget-param-account = 账户
widget-param-node = 出口节点
widget-param-files = 文件
widget-error-not-running = TailSocks 未运行。请打开后重试。
widget-error-not-now = 现在无法执行。可执行的操作见 TailSocks 托盘菜单。
widget-error-unknown = 现在没有这样的账户或出口节点。
widget-error-failed = 无法写入请求：{ $name }
widget-asked = 已请求 TailSocks 执行。结果见托盘菜单。
widget-phrase-status = @app 状态
widget-phrase-connect = 连接 @app
widget-phrase-disconnect = 断开 @app
widget-phrase-toggle = 切换 @app

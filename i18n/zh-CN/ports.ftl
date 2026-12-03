# Messages start with "ports-". Ports are text, so that no language writes
# them like an amount.
ports-title = 代理端口
ports-hint = 每个账号在 127.0.0.1 上都有自己的 SOCKS5 和 HTTP 端口。它们不会自行更改。请输入 1024 到 65535 之间且未被占用的数字，或让 TailSocks 选择空闲端口。它只会选择一次，之后保持不变。
ports-now = SOCKS5 { $socks }，HTTP { $http }
ports-unknown = 不知道端口
ports-save = 保存…
ports-free = 选择空闲端口…
ports-wrong = 端口必须是 1024 到 65535 之间的数字。
ports-same = SOCKS5 和 HTTP 不能使用同一个端口 { $port }。
ports-used = 端口 { $port } 属于账号“{ $name }”，即使该账号已停止也是如此。
ports-changing = 正在更改端口。如果账号正在运行，之后会重启。这需要几秒钟。
ports-question = 更改“{ $name }”的端口？
ports-change = { $proxy }：{ $old }，改为端口 { $port }
ports-change-free = { $proxy }：{ $old }，改为另一个空闲端口，由 TailSocks 选择
ports-restart = 账号会重启一次，经由其代理的所有连接都会中断。如果无法启动，它会保持停止并说明原因。新端口仍会保存，你可以再次更改。
ports-stopped = 账号已停止，不会启动。
ports-programs = 你用旧端口设置的程序不会跟着改变。请在其中输入新端口。这也包括已复制的地址和命令、带端口的 SSH 设置，以及 HTTP_PROXY 等变量。其他程序可能会占用旧端口，那样它们就会收到这些连接。
ports-system = 如果已为此账号打开系统代理，它会保留旧的 HTTP 端口。在你于“应用”页面恢复旧设置之前，TailSocks 会一直提醒你。之后你可以用新端口重新打开。
ports-browser = 请关闭 TailSocks 为此账号打开的浏览器窗口，然后重新打开。
ports-control = 如果其他账号通过此账号连接其控制服务器，请在那里以及已保存的代理中也更改端口。
ports-confirm = 更改

# 账户的 HTTP 代理可以关闭。SOCKS5 始终开启。
http-title = HTTP 代理
http-use = HTTP 代理
http-use-hint = SOCKS5 始终开启，是主要方式：浏览器、系统、程序和检查都优先使用它。HTTP 代理只供无法使用 SOCKS5 的程序使用，例如代理设有密码时的浏览器。关闭后，tailscaled 将不带它启动。端口仍为此账户保留，再次开启时保持不变。
http-line-on = 已开启，端口 { $port }
http-line-off = 已关闭，端口 { $port } 已保留
http-line-off-new = 已关闭
apps-http-off = 已关闭
apps-http-off-hint = 此账户的 HTTP 代理已关闭。SOCKS5 始终开启。如果程序需要，请在设置的“本地代理”中开启 HTTP 代理。
apps-env-all = ALL_PROXY 使用 SOCKS5，并通过代理解析名称。有些程序会忽略它。
apps-env-no-http = HTTP 代理已关闭，所以没有 HTTP_PROXY 和 HTTPS_PROXY。只认识这两个变量的程序需要 HTTP 代理：请在设置的“本地代理”中开启。
apps-needs-http-button = 开启 HTTP 代理
apps-browser-needs-http = 代理设有密码。此浏览器无法登录 SOCKS5，因此需要 HTTP 代理，但它已关闭。
apps-system-needs-http = 代理设有密码。系统没有 SOCKS5 登录，因此系统代理需要账户的 HTTP 代理，但它已关闭。
home-proxy-socks = SOCKS5:{ " " }{ $name }
backup-risk-http = HTTP 代理将被开启。此电脑的另一个端口会提供第二种代理协议，发现它的程序可以使用。
apps-system-socks-note = 系统将使用 SOCKS5 代理。有些程序会忽略系统的 SOCKS 设置而直接连接；对它们请使用浏览器配置文件或终端设置。
more-open-http-off = 此账户的 HTTP 代理已关闭，没有可开放的内容。请先在上方开启。

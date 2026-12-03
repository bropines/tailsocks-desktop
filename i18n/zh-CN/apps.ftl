# Messages start with "apps-".
apps-title = 应用
apps-scope = 只有使用代理的应用才会经过 Tailscale。
apps-scope-tray = 经过 Tailscale：仅限使用代理的应用
apps-proxies = “{ $name }”的代理
apps-device = 设备
apps-no-device = 网络中没有其他可用于此的设备。
apps-connection = 连接
apps-connect-first = 请先连接此账号
apps-not-connected = 请先连接此账号。未连接时，它的代理无法工作，或会绕过 tailnet 直接连接。
apps-copy = 复制
apps-copied = 已复制

# The check
apps-check = 检查
apps-check-title = 检查代理
apps-check-website = 设备的网站
apps-check-hint = TailSocks 像浏览器一样，经由此账号的代理打开 http://device/。它不会跟随重定向。
apps-check-running = 正在检查，最长 15 秒…
apps-check-failed = 无法完成检查。
apps-check-url = 已检查：{ $url }
apps-check-answered = 可用：设备返回了 HTTP 状态码 { $status }。
apps-check-redirect = 设备重定向到此地址，TailSocks 没有打开它：
apps-check-refused = 代理和网络正常：已连上设备，但它拒绝了连接。很可能它没有网站（80 端口）。
apps-check-timeout = 设备未在限时内应答。它可能已离线，或网络规则或防火墙阻止了连接。
apps-check-not-http = 连接成功，但应答看起来不像网站。
apps-check-unreachable = 代理可用，但无法连接到该设备。
apps-check-no-proxy = 此账号的代理无法工作。
apps-check-other = 检查以未知结果结束：{ $result }

# The browser
apps-browser-title = 通过代理使用浏览器
apps-browser-hint = 打开一个使用此账号代理的独立浏览器配置文件。你平时的配置文件不会改变：这里没有它的书签和登录状态。普通网站也会经过代理，但这台电脑自身的地址除外。WebRTC 直连已关闭，因此部分通话可能无法使用。如果由组织管理浏览器，其代理设置可能优先生效。
apps-browser-supported = 支持 Google Chrome、Chromium、Microsoft Edge、Brave、Vivaldi 和 Firefox。
apps-browser-snap = 在 Linux 上，Snap 和 Flatpak 版浏览器无法使用：它们不能使用配置文件所在的文件夹。
apps-browser-password = 浏览器会询问代理的用户名和密码。你可以在账号设置的“代理密码”下看到它们。
apps-browser-asks = 它会询问代理的密码
apps-browser-finding = 正在查找浏览器…
apps-browser-none = 没有找到可用的浏览器
apps-browser-open = 打开
apps-browser-opening = 正在打开浏览器
apps-browser-failed = 无法打开浏览器
apps-browser-profiles = 即使账号被移除，这些配置文件仍会保留在这里。浏览器关闭时，你可以删除此文件夹：{ $folder }

# Settings for other programs
apps-snippets-title = 其他程序的设置
apps-snippets-hint = 其中不含代理密码。
apps-ssh = SSH 设置文件 (~/.ssh/config)
apps-ssh-note = 把这段内容加到文件开头，然后使用 Host 行中的名称或地址来连接，其中 * 代表设备的名称。其他 SSH 连接不会改变。如果代理需要密码，tailsocks 程序会自行获取。
apps-ssh-none = 不可用
apps-ssh-missing = 没有 SSH 设置。应用旁边缺少 tailsocks 程序、无法使用其路径，或设备没有可用的名称或地址。
apps-curl = curl
apps-curl-password = curl 会自行询问代理密码。你可以在账号设置的“代理密码”下看到它。默认用户名是 tailsocks。如果你的不同，请替换。
apps-env-sh = 环境变量：sh、bash、zsh
apps-env-powershell = 环境变量：PowerShell
apps-env-cmd = 环境变量：cmd
apps-env-note = 它们只在此终端窗口以及从它启动的程序中有效。并非所有程序都会使用它们。普通网站也会经过代理。不要从此窗口启动 TailSocks。
apps-env-password = 把 USER 和 PASSWORD 换成代理的用户名和密码。你可以在账号设置的“代理密码”下看到它们。拉丁字母和数字保持原样，其他字符写成编码，例如 @ 写成 %40。终端可能会把带密码的命令保存到历史记录中。

# The system's proxy
apps-system-title = 系统代理
apps-system-hint = 默认情况下，TailSocks 不会更改它。如果为某个账号开启，所有遵循系统设置的应用都会开始使用该账号的代理。同一时间只能为一个账号开启。
apps-system-only-default = 这只在使用默认数据文件夹时有效。目前使用的是另一个。
apps-system-turn-on = 为“{ $name }”开启…
apps-system-restore = 恢复旧设置
apps-system-forget = 保留现状
apps-system-forget-hint = “保留现状”不会更改系统中的任何内容。但 TailSocks 会忘记旧设置，之后无法再恢复。
apps-system-checking = 正在检查系统设置…
apps-system-changing = 正在更改设置。系统可能会请求权限。
apps-system-on = 已为“{ $name }”开启系统代理：{ $proxy }
apps-system-partly = 已为“{ $name }”部分开启系统代理（{ $proxy }）。TailSocks 所做的更改可以恢复。
apps-system-old = 系统设置已经恢复为之前的样子。点击“{ $button }”完成。
apps-system-changed = 之后有其他人更改了这些设置，因此 TailSocks 不会动它们。请在系统设置中更改，或保留现状。目前的设置是：
apps-system-missing = 此网络现已不存在，因此无法恢复其设置。如果它回来了，上面会带有 TailSocks 的代理。届时你可以将其移除。
apps-system-off-line = 系统代理：“{ $name }”未连接
apps-system-moved-line = 系统代理：“{ $name }”使用了另一个端口
apps-system-off-warning = 已为“{ $name }”开启系统代理，但此账号未连接。应用可能无法上网，或会直接连接。
apps-system-moved = TailSocks 曾用 { $old } 为“{ $name }”开启系统代理，但此账号的 HTTP 代理现在位于 { $new }。应用可能无法上网。如果另一个程序占用了旧端口，它会收到这些连接。请在“应用”页面点击“{ $button }”。之后可以重新开启系统代理。
apps-system-show = 打开代理设置
apps-system-quit = 账号未停止：TailSocks 的系统代理仍处于开启状态。账号一旦停止，应用可能无法上网。请先在“应用”页面恢复旧设置。若仍要停止账号，请再次选择“停止所有账号并退出”。
apps-system-question = 为“{ $name }”开启系统代理吗？
apps-system-changes = { $os ->
        [macos] 在所有已启用的网络服务（VPN 除外）中，HTTP 和 HTTPS 代理将变为 { $proxy }。自动配置 (PAC) 和代理发现将被关闭。例外项和 SOCKS 代理保持不变。之后新增的服务不会改变。只有管理员才能更改这些设置。
        [windows] 在你的 Windows 用户设置中，代理将变为 { $proxy }。设置脚本 (PAC) 和自动检测将被关闭。例外项保持不变。VPN 和拨号连接有各自的设置，不会改变。
       *[other] 在 GNOME 设置中，HTTP 和 HTTPS 代理将变为 { $proxy }，模式由自动 (PAC) 或其他模式变为手动。例外项保持不变。KDE 应用有各自的设置，不会改变。
    }
apps-system-saved = TailSocks 会先保存旧设置。即使发生崩溃，你也可以在此页面恢复它们。如果之后有其他人更改了它们，TailSocks 不会覆盖那些更改，而是会显示出来。
apps-system-effects = 普通网站也会经过代理。如果你现在需要另一个代理来访问互联网，可能会因此失去它。账号断开或停止期间，应用可能无法上网，或会直接连接。退出 TailSocks 不会恢复旧设置。
apps-system-may-fail = 另一个 VPN，或管理这台电脑的组织，可能会替换这些设置。这时系统代理就不起作用。许多应用无法向系统代理发送密码。
apps-system-has-password = 此代理有密码，而 TailSocks 不会把密码交给系统。有些应用会询问密码，有些无法连接，系统代理也可能不起作用。
apps-system-confirm = 开启
apps-system-not-done = 并非所有操作都已完成。
apps-problem-not-first = 另一个使用相同数据文件夹的 TailSocks 正在运行。只有它才能更改这些设置。
apps-problem-already-on = 系统代理已经开启。请先恢复旧设置。
apps-problem-already-there = 系统已经在使用此代理，但不是 TailSocks 开启的。没有可回到的旧设置，因此没有更改任何内容。
apps-problem-password = TailSocks 没有更改任何内容。系统当前的代理带有密码，而 TailSocks 无法将其恢复。如果你不需要该代理，请先在系统设置中移除它的密码。{ $name }
apps-problem-no-network = 没有可以更改设置的网络。
apps-problem-broken = 保存系统代理旧设置的文件无法读取，因此 TailSocks 既不更改该文件，也不更改设置。请在系统设置中检查代理，然后移走此文件并重新启动 TailSocks。
apps-problem-not-taken = 尽管没有报告错误，系统并未接受更改。这些设置可能由组织或其他程序管理。
apps-problem-failed = 无法读取或更改设置。
apps-problem-left-half = 出错后，TailSocks 无法恢复全部旧设置。它们已被保存，请再次尝试恢复。

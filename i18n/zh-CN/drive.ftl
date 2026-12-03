# Messages start with "drive-".
drive-title = 共享文件夹
drive-line = 其他设备共享的内容（Taildrive）
drive-tab-folders = 文件夹
drive-tab-downloads = 下载
drive-none-here = 不知道此账号的共享文件夹

# Folders
drive-devices = 设备
drive-unknown = 不知道这里有什么
drive-asking = 正在询问…
drive-refresh = 刷新
drive-up = 上一级
drive-open = 打开
drive-download = 下载
drive-first = 第一页
drive-next = 下一页
drive-no-more = 此后没有内容了
drive-skipped = 未显示，因为其名称无法使用：{ $count }
drive-empty = 此文件夹为空
drive-no-devices = 目前没有设备向你共享文件夹
drive-no-devices-help = 离线的设备不会列在这里。
drive-no-shares = 此设备没有向你共享文件夹

# Why a folder or a file could not be had. The end is the layer's code.
drive-no-shares-help = 它的所有者可能没有共享任何内容，或者网络规则不允许你看到它们。
drive-problem-other = 操作未成功
drive-problem-not_connected = 此账号未连接
drive-problem-not_allowed = 网络不允许此设备使用 Taildrive
drive-help-not_allowed = 请让其管理员在访问规则中允许。
drive-problem-denied = 网络规则不允许你进入这里
drive-help-denied = 请向其管理员申请访问此文件夹的权限。
drive-problem-not_found = 它已不在那里
drive-help-not_found = 它可能已被移动，或不再向你共享。
drive-problem-offline = 设备已离线
drive-help-offline = 请开机、连接后再试。
drive-problem-unreachable = 设备没有提供其文件
drive-help-unreachable = 在 Windows 和 macOS 上，其 Tailscale 应用必须处于打开状态。手机可能处于休眠。
drive-problem-timeout = 没有及时收到应答
drive-help-timeout = 设备可能处于休眠，或连接很慢。
drive-problem-too_large = 此文件夹内容过多，无法显示
drive-problem-broken = 连接过早结束
drive-help-broken = 请检查账号和设备是否已连接，然后重试。
drive-problem-not_folder = 这是文件，不是文件夹
drive-help-not_folder = 请打开它所在的文件夹，在那里下载。
drive-problem-exists = 这里已有同名项目
drive-help-exists = 请换一个名称。
drive-own-server = 你自己的服务器（例如 Headscale）可能没有 Taildrive。
drive-rules-info =
    Taildrive 需要网络访问规则的许可。只有其管理员才能更改这些规则。
    此设备需要属性 drive:access，共享的设备需要 drive:share。
    还必须有一条带 tailscale.com/cap/drive 的授权，从此设备指向共享的设备。它说明你能看到哪些文件夹，以及是否可以更改它们。

# Downloads
drive-save-to = 保存到
drive-save-info =
    在你选择其他文件夹之前，使用的是此账号的 Taildrop 文件夹。
    已经存在的文件永远不会被替换。在 Windows 和 macOS 上，下载的文件会被标记为来自互联网的文件。
    如果下载中断，会从头开始。账号停止、断开连接或退出登录时，下载会停止。
drive-taildrop-folder = Taildrop 文件夹
drive-use = 使用
drive-no-downloads = 尚未下载任何内容
drive-queued = 等待中
drive-loading = 正在下载
drive-done = 已下载
drive-failed = 未下载
drive-canceled = 已取消

# A whole folder
drive-whole = 整个文件夹
drive-whole-count = 下载…
drive-whole-yes = 下载文件夹
drive-whole-info =
    TailSocks 会先统计文件夹中的内容，然后询问你。如果开始时内容变多了，就不会下载任何内容。
    所有内容都会放入一个新文件夹，不会替换任何文件。已保存的内容会保留，取消时也一样。
    链接看起来像普通的文件和文件夹，因为是由另一台设备来跟随它们。如果某个链接指回其上层的文件夹，就会超出限制，该文件夹不会被下载。
drive-whole-counting = 正在统计文件夹中的内容…
drive-whole-found = 文件：{ $files }，文件夹：{ $folders }，共 { $size }
drive-whole-skipped = 未下载，因为名称无法使用或大小未知：{ $count }
drive-whole-unlisted = 无法读取、将为空的文件夹：{ $count }
drive-whole-to = 保存到：{ $folder }
drive-whole-new = 所有内容都会放入一个新文件夹。不会替换任何文件。
drive-whole-limits = 一次最多 { $entries } 个文件和文件夹，深度 { $depth } 层，共 { $size }
drive-whole-over = 此文件夹的内容超出了一次可下载的范围。请打开它，逐个下载其中的文件夹。
drive-whole-nothing = 没有保存任何内容
drive-whole-saved = 已保存：文件 { $files }/{ $all-files }，文件夹 { $folders }/{ $all-folders }
drive-whole-left-out = 已跳过（无法使用或已更改）：{ $count }
drive-whole-failed = 无法下载的文件：{ $count }
drive-whole-unread = 无法读取的空文件夹：{ $count }

# For other programs
drive-tab-proxy = 其他程序
drive-proxy = 面向其他程序的 WebDAV
drive-proxy-hint = 这台电脑上的其他程序可以打开共享文件夹，例如文件管理器或播放器。它们需要下面的地址、用户名和密码。
drive-proxy-only = 此代理只通向此账号的共享文件夹。它监听 127.0.0.1，并有自己的端口。任何 tailnet 都访问不到该端口，也没有任何设置可以开放它。
drive-proxy-closed = 只要账号已连接且 TailSocks 在后台运行就能工作，即使其窗口已关闭。TUN 没有此功能。
drive-proxy-read-only = 只读
drive-proxy-read-only-hint = 这样程序只能打开和下载文件。网络规则也可能禁止更改。
drive-proxy-again = 无法打开
drive-proxy-unknown = 状态未知
drive-proxy-off = 已关闭
drive-proxy-starting = 正在等待，直到没有 tailnet 能访问其端口
drive-proxy-waits = 已开放，但账号未连接
drive-proxy-open = 已开放，可更改
drive-proxy-open-read = 已开放，只读
drive-proxy-working = 正在保存…

drive-proxy-ask-open = 向其他程序开放共享文件夹？
drive-proxy-yes-open = 开放
drive-proxy-ask-write = 允许其他程序更改文件？
drive-proxy-yes-write = 允许更改
drive-proxy-can-write = 这台电脑上的程序将可以读取、更改和删除其他设备上的文件，就像你在这台设备上操作一样。TailSocks 不会每次都询问。
drive-proxy-can-read = 这台电脑上的程序将只能读取其他设备上的文件，就像这台设备一样。它们不能更改任何内容。
drive-proxy-who = 每个知道密码的程序都可以这样做，包括这台电脑上其他用户的程序。代理只监听 127.0.0.1，因此其他电脑无法连接到它。
drive-proxy-rules = 网络规则决定哪些文件夹可以打开和更改。只有在信任获得密码的程序时才开启此项。
drive-proxy-store = TailSocks 会生成随机密码，并保存在只有你能读取的文件中。程序也可能保存该密码。

drive-proxy-address = 地址
drive-proxy-programs = 该地址通向你的网络，再通向各设备及其共享文件夹。通过它打开的文件可能没有被标记为来自互联网的文件，因此运行之前请先检查。
drive-proxy-mac = macOS：在访达中选择“前往”→“连接服务器”，然后输入此地址。
drive-proxy-linux = Linux：在文件管理器中使用此地址，把 http:// 换成 dav://（KDE 中为 webdav://）。
drive-proxy-windows = Windows：资源管理器不会向这样的地址发送密码，而为整台电脑更改这一点并不安全。请使用能做到的程序，例如 WinSCP 或 rclone。 或者使用下方的“磁盘”，需要 WinFsp。
drive-proxy-user = 用户名
drive-proxy-password = 密码
drive-proxy-copy = 复制
drive-proxy-new-password = 新密码
drive-proxy-new-port = 新端口
drive-proxy-replace = 更换…
drive-proxy-ask-password = 更换密码？
drive-proxy-ask-port = 更换端口？
drive-proxy-yes-new = 更换
drive-proxy-new-password-text = 旧密码会立即失效。请在你的程序中输入新密码。
drive-proxy-new-port-text = 地址会改变。请在你的程序中输入新地址。在确定 TailSocks 的任何部分都不再使用旧端口之前，旧端口对各 tailnet 保持关闭。
drive-proxy-breaks = 其他程序的连接会被切断，正在复制的文件可能会不完整。

drive-guard = 面向其他程序的 WebDAV
drive-guard-redirects = 阻止来自设备的重定向
drive-guard-redirects-hint = 如果设备试图把程序引向另一个地址，程序会收到错误。TailSocks 自己从不跟随这样的重定向。
drive-guard-redirects-off = 关闭：设备可以把程序引向其他地址
drive-guard-redirects-ask = 允许来自设备的重定向？
drive-guard-redirects-risk = 被篡改的设备可以绕过出口节点和断网开关，把程序引向另一台设备或外部网站。不够谨慎的程序还可能把其 WebDAV 密码发送到那里。
drive-guard-pages = 保护在浏览器中打开的页面
drive-guard-pages-hint = 来自共享文件夹的页面无法运行脚本或加载其他文件。这使用与 Tailscale 相同的规则。其他程序会忽略这些规则。
drive-guard-pages-off = 关闭：只适用设备自己的页面规则
drive-guard-pages-ask = 停止保护页面？
drive-guard-pages-risk = 如果浏览器知道 WebDAV 密码，从一个共享文件夹打开的页面可以读取或更改其他文件夹中的文件。
drive-guard-yes = 关闭

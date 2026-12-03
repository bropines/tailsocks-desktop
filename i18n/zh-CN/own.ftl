# Messages start with "own-".
own-title = 我的共享文件夹
own-info = 网络中的其他设备可以读取这些文件夹，规则允许时还可以更改。在那些设备上，它们位于 Taildrive 中。
own-info-when = 只有在 TailSocks 和此账号运行期间，这些文件夹才可用。即使窗口关闭，TailSocks 也会在后台工作。文件以你在这台电脑上的权限打开。
own-none-here = 此版本的后台程序无法共享文件夹
own-line-off = 未共享任何内容
own-line-none = 已开启，但目前没有共享文件夹
own-line-on = 文件夹已共享
own-line-problem = 目前无法共享文件夹
own-line-unknown = 不知道可以共享什么，因此不共享任何内容
own-switch = 共享文件夹
own-add-first = 请先添加文件夹
own-impossible = 目前无法使用，原因见上
own-asking = 正在询问…
own-not-known = 文件夹未知

# Why nothing can be shared. The end is the layer's code.
own-problem = 共享无法工作
own-problem-other = 目前无法共享文件夹
own-problem-not_connected = 该账号未连接
own-help-not_connected = 请启动并连接该账号。之后文件夹会重新共享。
own-problem-share_not_allowed = 网络不允许此设备共享
own-help-share_not_allowed = 网络管理员可以在访问规则中为此设备授予 drive:share 属性 (nodeAttrs)。
own-problem-share_root = TailSocks 以 root 身份运行
own-help-share_root = 这样也会共享只有 root 才能读取的文件。请以普通用户身份启动 TailSocks。
own-problem-share_core = 不确定运行的是哪个 tailscaled
own-help-share_core = 另一个 tailscaled 可能会尝试使用 sudo 和 su。请停止该账号并重新启动。
own-problem-share_failed = 出错，TailSocks 正在重试
own-problem-share_consent = 无法读取你已同意的内容
own-help-share_consent = 不会共享任何内容。如果问题一直存在，请关闭共享并重新开始。
own-problem-share_running = 某项更改可能仍在进行
own-help-share_running = 访问已结束。但其他设备发起的某些操作（例如复制、移动或删除）尚未结束，或文件夹服务器尚未关闭。也许某个驱动器没有应答。在此之前不会共享任何内容。如果一直没有结束，请检查你的驱动器并重启电脑。
own-problem-share_unsaved = 无法保存
own-help-share_unsaved = 访问已结束，但下次启动 TailSocks 时可能会重新共享。请检查磁盘是否有可用空间，然后关闭共享。

# If what was agreed to cannot be read
own-reset = 关闭并重新开始
own-reset-info = 如果问题不会自行消失，请使用此项。
own-reset-button = 关闭…
own-reset-ask = 关闭共享并重新开始吗？
own-reset-ask-yes = 关闭并忘记
own-reset-ask-lost = TailSocks 会忘记你同意过哪些文件夹，以及列表中的名称分别对应哪些文件夹。
own-reset-ask-again = 要再次共享它们，请从列表中移除每个名称，并重新添加其文件夹。文件夹本身及其中的文件保持不变。
own-reset-ask-file = 无法读取的文件也会保留，位于此账号的数据文件夹中，名为 drive-shares.damaged.json。同名的旧文件会被替换。

own-shields = 传入连接被阻止
own-shields-line = 没有人能访问这些文件夹
own-shields-info = 该账号阻止传入连接，因此现在没有人能访问这些文件夹。只要你允许此类连接，它们就可以访问了。

# The folders
own-folders = 文件夹
own-empty = 文件夹
own-empty-line = 暂无
own-served = 已共享
own-off = 目前未共享
own-new = 未共享：由其他程序添加或更改
own-gone = 文件夹已不存在
own-denied = 无法读取该文件夹
own-ours = 从不共享：它属于 TailSocks
own-silent = 文件夹没有应答
own-unknown = 未知
own-agree = 有新的文件夹
own-agree-line = 其他程序添加或更改了它们
own-agree-info = TailSocks 只共享你同意过的文件夹。其他程序添加了这个文件夹，或更改了它指向的位置。你可以同意列表中的所有文件夹，或移除不需要的。
own-agree-button = 查看并同意…
own-again = 列表和访问权限
own-again-info = 如果有人更改了网络规则或某个文件夹，请刷新列表以查看。
own-removed = 此文件夹已不在列表中

# A new folder
own-add = 添加文件夹
own-add-line = 你会先看到谁将有访问权限
own-add-info = 请选择一个存在的文件夹。在你同意之前不会共享任何内容。如果共享曾处于关闭状态，之前的文件夹也会重新共享。
own-folder = 文件夹
own-folder-none = 未选择文件夹
own-bad-path = 此文件夹的名称无法使用
own-name = 对他人显示的名称
own-name-info = 其他人会以此名称看到该文件夹。可包含拉丁字母、数字、空格、_ 和括号。大写字母会变为小写。网络规则可以针对这个确切的名称生效。
own-name-missing = 请输入名称
own-ready = 共享此文件夹
own-ready-line = 会先有一个确认
own-ready-button = 继续…

# One folder
own-share = 共享文件夹
own-real = 这是一个链接。文件夹位于：{ $path }
own-rename = 新名称
own-rename-info = 其他网络规则可能适用于新名称。因此 TailSocks 会先显示谁将有访问权限。旧名称将失效。
own-rename-button = 重命名…
own-remove = 从列表中移除
own-remove-line = 文件夹本身保留
own-remove-info = 访问立即结束，包括正在复制文件的人。所有共享文件夹会短暂断开。
own-remove-button = 移除
own-warning = 请检查
own-warn-home = 其中包含你的主文件夹
own-warn-home-info = 这是你的主文件夹，或位于其中：包含其他程序的密钥、密码和设置。任何能在那里更改文件的人，也能让你的程序运行某些内容。
own-warn-system = 涉及系统文件夹
own-warn-system-info = 此文件夹属于系统，或其中包含系统文件夹。
own-warn-data = 其中包含 TailSocks 的数据文件夹
own-warn-data-info = 该文件夹内含 TailSocks 的数据文件夹及其密钥和密码。TailSocks 会将其排除，即使有链接指向那里，也会共享其余所有内容。它无法识别该文件夹在其他位置的副本。
own-warn-read-only = 你无法更改此文件夹
own-warn-read-only-info = 你的权限不允许更改文件夹本身，但其中的文件和文件夹仍可能被更改。

# Who has access
own-access = 现在谁有访问权限
own-access-info = 这是网络规则对目前已知设备的说明。规则随时可能变化，也可能有新设备加入。只有网络管理员才能更改规则。
own-access-unknown = 不知道现在谁有访问权限：{ $reason }
own-access-not-asked = 不知道现在谁有访问权限
own-access-none = 目前没有已知设备有访问权限
own-access-some = 可更改的设备：{ $write }，只读：{ $read }
own-access-part = 可更改：{ $write }，只读：{ $read }，未检查：{ $unchecked }
own-device-write = { $name }：可读取、更改和删除
own-device-read = { $name }：只能读取
own-device-more = 另有：{ $count }

# The question
own-ask = 共享给网络吗？
own-ask-yes = 共享
own-ask-again = 自上次询问以来有变化。请重新检查。
own-ask-folder = “{ $name }”是文件夹 { $path }
own-ask-gone = 该文件夹目前不存在。它一出现就会被共享。
own-ask-denied = 该文件夹目前无法读取：{ $reason }。一旦可以读取就会被共享。
own-ask-silent = 该文件夹目前没有应答，因此无法得知关于它的其他信息，例如其中是否包含你的主文件夹。它一有应答就会被共享。
own-ask-change = 任何有写入权限的人也可以更改和删除你的文件，而且可能无法找回。
own-ask-rules = 只有网络规则决定谁能读取、谁能写入：使用 tailscale.com/cap/drive 的授权。它们随时可能变化，也可能有新设备加入。在这台电脑上，Taildrive 没有“只读”。
own-ask-links = 文件夹中的链接即使指向文件夹之外也有效。这时它们所指向的内容也会被共享，但绝不包括 TailSocks 的数据文件夹。

# On the page of what is reachable
own-fact = 共享文件夹 (Taildrive)
own-fact-hint = 网络规则允许的设备可以读取这些文件夹，也许还能更改。你可以在“文件”页面查看它们并结束访问。
own-fact-on = 文件夹：{ $count }，由规则决定谁可访问
own-read-only = 只读
own-read-only-hint = 设备可以读取此文件夹，但不能更改或删除其中的文件。

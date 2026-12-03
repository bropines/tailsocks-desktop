# Messages start with "scan-". They are about reading a QR code.
scan-title = 读取二维码
scan-line = 从图片中读取
scan-info = 图片只在这台电脑上读取。绝不会使用摄像头和屏幕。二维码中的任何内容都不会自动打开、运行或发送。

# Where the picture comes from
scan-from = 图片
scan-file = 文件
scan-file-line = 或拖放到此页面上
scan-file-info = PNG 或 JPEG，最大 32 MB 和 5000 万像素。二维码的截图或照片均可。
scan-file-choose = 选择…
scan-clipboard = 剪贴板
scan-clipboard-info = 复制的图片，或包含图片的已复制文件。只有在你点击之后才会读取剪贴板。macOS 可能会请求你授权。
scan-clipboard-read = 读取
scan-reading = 正在读取图片…

# Why nothing was read
scan-empty = 剪贴板中没有图片
scan-too-big = 图片太大。文件最大为 32 MB
scan-too-many-pixels = 图片的像素太多。上限为 5000 万
scan-wrong-type = 这不是 PNG 或 JPEG 图片
scan-broken = 图片已损坏，无法读取
scan-no-code = 图片中没有找到二维码
scan-several = 图片中有多个不同的二维码。请裁剪，只留下一个
scan-not-text = 二维码不包含文本
scan-slow = 读取图片耗时过长，已被中止。请把图片裁剪到只剩二维码
scan-failed = 无法读取图片
scan-several-files = 请只选择一张图片
scan-no-dialog = 系统的文件对话框没有打开。在 Linux 上需要 xdg-desktop-portal 或 zenity。你也可以把图片拖到这里

# What is in the code
scan-found = 此二维码中包含
scan-is-key = 认证密钥
scan-is-key-info = 此密钥可以向网络添加设备。它不会被显示，也无法复制。你只能把它填入登录账号的位置。在那里点击“登录”之前不会发送任何内容。
scan-is-tv = 电视登录代码
scan-is-tv-info = 电视上的 TailSocks 会显示此代码，以便向它发送登录密钥。
scan-tv-off = 请在实验性功能中开启电视登录
scan-is-link = TailSocks 链接
scan-is-link-info = 它只会打开此应用的某个页面。不会更改或填入任何内容。
scan-is-wrong-link = 未知的 TailSocks 链接
scan-is-wrong-link-info = TailSocks 不认识此链接，因此无法打开。
scan-is-login = 登录链接
scan-is-login-info = 生成此链接的人正在等你确认登录。如果你确认，他们的设备就会加入你的网络。只打开你自己请求的链接。TailSocks 不会打开它。
scan-is-server = 网址
scan-is-server-info = 这可能是控制服务器的地址，也可能只是一个网站。只有在显示其完整内容的确认之后，才会在浏览器中打开。“添加账号”只会填入地址。只添加你信任的服务器：它控制着该账号的网络。
scan-is-secret = 其他密钥或秘密
scan-is-secret-info = 它看起来像管理令牌、带密钥的命令或 TailCat 地址。它不会被显示，因为别人可能会看到你的屏幕。其他程序可以读取你复制的内容。
scan-is-text = 文本
scan-is-text-info = TailSocks 不会对这段文本做任何处理。它可能来自任何人，因此除非完全理解，否则不要把它当作命令运行。长文本只显示开头部分，但会复制全部内容。

# What can be done with it
scan-text = 全部文本
scan-open = 打开
scan-add-account = 添加账号…
scan-fill-in = 填入
scan-no-field = 没有等待登录的账号
scan-no-field-line = 请添加或启动一个，然后重新读取二维码

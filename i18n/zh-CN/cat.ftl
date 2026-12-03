# Messages start with "cat-". They are about more of TailCat: the tailcat
# command, the events, the clients and the QR code. The rest is in tailcat.ftl.
cat-command = tailcat 命令
cat-command-info = 它可以用 tailcat 程序从另一台电脑访问同一台服务器，也可以在 TailSocks 中通过“粘贴”或在手机上使用。其中包含地址，而地址是机密。其他程序可能读取到你复制的内容。以这种方式启动的 SOCKS5 代理没有密码。

# Paste
cat-paste = 地址或 tailcat 命令
cat-paste-info = TailSocks 只把复制的文本当作数据读取，绝不会运行它。它能识别 TailCat 地址以及“tailcat forward”和“tailcat socks”命令，包括针对同一服务器的多行内容。其他任何内容都会被拒绝。填写表单不会保存或启动任何东西。端口始终只监听 127.0.0.1，SOCKS5 代理始终带有密码。
cat-paste-do = 粘贴
cat-paste-done = 已填写。保存前请检查
cat-paste-empty = 剪贴板中没有文本
cat-paste-long = 此文本太长
cat-paste-none = 这不是 TailCat 地址，也不是对应的命令
cat-paste-other = 这里只能使用“tailcat forward”和“tailcat socks”
cat-paste-option = 此命令带有 TailSocks 不支持的选项
cat-paste-lan = 此命令会向网络开放端口，TailSocks 不会这样做
cat-paste-program = 此命令还会启动程序，TailSocks 不会这样做
cat-paste-ports = 命令中的端口缺失或有误
cat-paste-any-port = 端口 0 表示任意空闲端口。请在此选择一个
cat-paste-two = 文本中有多台服务器
cat-paste-two-proxies = 文本中有多个 SOCKS5 端口

# Events
cat-events = 事件
cat-events-line = 自后台程序启动以来
cat-events-info = TailSocks 自己见到的最近 50 次变化。它们只保存在内存中。不显示 TailCat 库的日志：其中含有地址和密钥。
cat-events-show = 显示
cat-events-hide = 隐藏
cat-events-none = 暂无事件
cat-events-serving = 运行中
cat-events-direct = 直连
cat-events-relay = 经中继

# Clients
cat-state-clients = 运行中。打开的连接：{ $count }，持有连接的客户端：{ $clients }

# The QR code
cat-qr = 地址二维码
cat-qr-info = 手机或另一台电脑上的 TailSocks 可以读取它。二维码中含有地址，而地址是机密。它只在你看着此页面时显示，不会保存。
cat-qr-show = 显示…
cat-qr-ask = 显示含有机密地址的二维码？
cat-qr-ask-anyone = 任何拿到该地址的人都可以使用这台电脑的这些端口：{ $ports }。拍一张二维码的照片就够了，而且他们可以转发出去。该地址在你创建另一个之前一直有效。
cat-qr-ask-unknown = TailSocks 不知道该服务器允许谁接入。如果它允许任何人接入，拍一张此二维码的照片就足以使用它。只有其所有者可以创建另一个地址。
cat-qr-yes = 显示二维码
cat-qr-title = “{ $name }”的地址
cat-qr-listed = 仅凭此二维码还不够。服务器还需要客户端的已列出密钥。但仍请保密二维码：如果你以后允许任何人接入，它就足够了。
cat-qr-anyone = 别人只需要这个二维码。请确保没有其他人能看到你的屏幕。
cat-qr-unknown = 别人可能只需要这个二维码。请确保没有其他人能看到你的屏幕。
cat-qr-long = 地址太长，无法生成二维码。你仍然可以复制它。

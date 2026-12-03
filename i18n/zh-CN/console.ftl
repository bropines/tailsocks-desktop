# Messages start with "console-".
console-title = 终端中的 Tailscale 命令
console-line = 仅用于此账号
console-hint =
    TailSocks 自带与之匹配的 tailscale 程序。这里会显示一条用它处理此账号的命令。TailSocks 只负责复制，绝不会运行它。
    该命令适用于 sh、bash、zsh 和 fish。
console-show = 显示命令…
console-asking = 正在询问路径…
console-question = “{ $name }”的命令
console-copy = 复制
console-real = 上面的命令只显示状态。但其他 tailscale 命令会更改此账号的真实设置，TailSocks 不会事先询问。例如，它们可以让账号退出登录、关闭其出口节点，或使某些内容可从 tailnet 或互联网访问。
console-around = 有些命令（如 netcheck）会自行连接互联网。它们不使用代理、出口节点或断网保护。
console-replace = 若要使用其他命令，请替换末尾的“status”。
console-running = 仅在账号运行时有效。更新后，或 TailSocks 被移动后，请重新复制。
console-missing = tailscale 程序不在 tailscaled 旁边。请重新下载完整的 TailSocks 安装包。
console-windows = Windows 上没有命令：账号未运行时，这台电脑的其他用户可能会代替它应答，并获得你发送的内容。
console-unknown = TailSocks 不知道此账号对应的命令

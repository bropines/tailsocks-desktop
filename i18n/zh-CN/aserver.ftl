# Messages start with "aserver-". They are about what only a Headscale has.
aserver-title = 服务器
aserver-register = 等待中的设备
aserver-link = 链接或密钥
aserver-link-info =
    设备在等待时会显示它，例如在执行 "tailscale up" 之后。Headscale 对应的命令也可以。
    对于二维码，请使用读取二维码的页面，复制链接，然后粘贴到这里。TailSocks 从不打开该链接。只使用你刚在设备本身上看到的链接。
aserver-owner-info = 该设备将属于此用户。
aserver-let-in = 允许加入
aserver-let-in-info = 你会先看到将会发生什么。
aserver-refuse = 拒绝
aserver-refuse-info = 该设备无法用此密钥加入 tailnet。它可以用另一个密钥再次申请。
aserver-needs-029 = 需要 Headscale 0.29 或更新版本。没有你的同意，该设备无论如何都不会加入。
aserver-asks-server = 服务器：{ $value }
aserver-asks-link = 链接中的服务器：{ $value }
aserver-asks-user = 用户：{ $value }
aserver-asks-key = 密钥末尾：{ $value }
aserver-device = 设备：{ $value }
aserver-understood = 我已确认此链接属于这台服务器
aserver-keys = API 密钥
aserver-no-keys = 服务器没有显示任何密钥
aserver-key-no-end = 服务器没有说明何时到期
aserver-key-unsure = TailSocks 无法判断此配置使用哪个密钥，因此这里无法结束任何密钥
aserver-key-create = 新建 API 密钥
aserver-key-create-info = 供管理服务器的程序使用。你只会看到该密钥一次。
aserver-key-days-info = 过了这段时间，密钥就会失效。
aserver-key-valid = 有效期 { $days } 天
aserver-key-understood = 我明白此密钥可以在服务器上执行任何操作
aserver-key-new = 新的 API 密钥
aserver-key-lost = 窗口已被隐藏，因此 TailSocks 已忘记新密钥。如果它在列表中，请将其结束并重新创建一个。

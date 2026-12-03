# Messages start with "lock-". They are about Tailnet Lock.

lock-title = Tailnet Lock
lock-line = 设备的签名
lock-state = 签名检查
lock-state-hint = 启用 Tailnet Lock 后，只有持有受信任密钥的设备为其签名，该设备才能连接其他设备。仅凭控制服务器无法添加设备。以下是本设备对此所知的情况。
lock-again = 重新检查
lock-connect = 仅在账号已连接时才能得知
lock-on = 已开启
lock-off = 在本设备上已关闭
lock-off-hint = 本设备不检查任何签名。如果 tailnet 中已启用锁定但无法加载其数据，tailscaled 也会这样显示。
lock-unavailable = 此服务器不提供
lock-unavailable-hint = 控制服务器没有向本设备提供 Tailnet Lock，因此不检查任何签名。Headscale 没有此锁定功能。对于 Tailscale，取决于套餐。
lock-unclear = 应用无法理解该应答

# This device
lock-device = 本设备
lock-self = 签名
lock-can-sign = 已签名，并且可以为其他设备签名
lock-is-signed = 已签名
lock-locked-out = 未签名：无法连接其他设备
lock-key = 签名用密钥
lock-key-hint = 此密钥是公开的。要让本设备能为其他设备签名，请把它交给某个人，由其加入受信任密钥。
lock-no-key = 暂无
lock-sign-me = 受信任设备所用的命令
lock-sign-me-hint = 它会为本设备签名。请在持有受信任密钥的设备上运行。

# The trusted keys
lock-keys = 受信任密钥
lock-keys-title = 密钥 { $count }
lock-keys-own = 本设备的
lock-keys-auth = 认证密钥的
lock-keys-device = 其他设备的
lock-keys-votes = 票数：{ $count }

# Devices that are not let in
lock-waiting = 等待签名
lock-waiting-none = 没有设备在等待
lock-not-signer = 本设备无法为它们签名
lock-not-signer-hint = 其密钥不受信任。“复制”会复制为设备签名的命令。请在持有受信任密钥的设备上运行。
lock-ask = 签名…
lock-sign = 签名
lock-signing = 正在签名…
lock-signed = “{ $name }”的签名已被接受
lock-signed-line = tailscaled 得知后列表会更新
lock-refused = 虽有签名但仍被阻止
lock-refused-why = 无法在这里为它们签名
lock-refused-hint = 这些设备的签名不被接受。生成签名的密钥可能已不再受信任，设备可能有了更新的密钥，或有人复制了它的密钥。tailscaled 不会说明是哪种情况，请先查明。“复制”会复制该设备的密钥。
lock-more = 未显示的设备：{ $count }

# The question
lock-question = 为“{ $name }”签名吗？
lock-question-changed = 本设备不再带着此密钥等待。请关闭此窗口并重新查看列表。
lock-question-means = 签名会让该设备加入 tailnet。之后它可以在 tailnet 规则允许的范围内连接你的设备和他人的设备。这在这里无法简单撤销。
lock-question-check = 名称可以伪造。请把完整密钥与设备上显示的核对。

# What is only possible with commands
lock-commands = 其他更改
lock-commands-where = 只能使用 Tailscale 自带的命令
lock-commands-hint = TailSocks 不会开启或关闭锁定，也不会更改受信任密钥。请使用官方 Tailscale 程序：在已有或将要拥有受信任密钥的设备上操作。开启锁定时，需要提供受信任密钥。随后它会显示用于关闭锁定的秘密，且只显示一次。请妥善保管。TailSocks 从不需要它们，因此切勿在这里输入。
lock-init = 开启锁定
lock-add = 信任另一个密钥
lock-remove = 不再信任某个密钥
lock-disable = 为所有人关闭锁定

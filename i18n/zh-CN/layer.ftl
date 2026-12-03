# Messages start with "layer-". For the user the layer is "the background
# program of TailSocks": "service" is what TUN has.
layer-old = 后台程序版本较旧
layer-old-hint = 它仍来自比此窗口更旧的构建，因此新的修复和设置可能尚不起作用。
layer-newer = 后台程序版本较新
layer-newer-short = 请退出此 TailSocks 并启动较新的那个
layer-unknown-title = 后台程序是否同样新？
layer-unknown-short = 不知道是否如此
layer-unknown = 如果更新后有功能无法工作，你可以将其替换。如果它比此窗口更新，那就是倒退了。
layer-effects-title = 账号可能会重启一次
layer-effects = 这只会结束正在运行的后台程序，并启动属于此窗口的那个。如果此构建中 tailscaled 本身已更改，或账号启动时需要其他设置，运行中的账号会重启一次。其连接会短暂中断，那里正在进行的登录必须重新开始。其他账号继续运行，你已停止的账号保持停止。
layer-files = 正在发送或等待发送的文件会被停止，你可以用“重试”再次发送。正在接收的文件会继续，除非其账号重启。
layer-files-now = 现在正在传输文件
layer-files-short = 发送会停止，接收也可能停止
layer-place = TailSocks 运行在一个可能消失的位置
layer-builds = 运行中：{ $old }。此窗口：{ $new }。
layer-replacing = 正在替换后台程序。无需重启的账号继续运行…
layer-failed = 没有按预期完成替换

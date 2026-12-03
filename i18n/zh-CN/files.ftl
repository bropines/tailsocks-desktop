# Messages start with "files-".
files-title = 文件
files-window = 打开单独的窗口进行发送
files-window-short = 单独窗口
files-window-title = 发送文件
files-window-close = 关闭此窗口后发送仍会继续
files-window-close-info = 你可以关闭此窗口：发送会继续。你可以在 TailSocks 的“文件”页面查看进度。如果 TailSocks 没有其他窗口，它会留在托盘中；如果托盘中没有图标，则会关闭。这不会中止发送。
files-window-asking = 正在交接文件…
files-window-asking-info = TailSocks 的后台程序正在接收这些文件。它一应答，此窗口就会关闭。如果它拒绝，你会在这里看到原因。
files-window-close-now = 不等待直接关闭
files-window-main = 打开 TailSocks
files-window-no-account = 还没有账号。请先在 TailSocks 中添加一个。
files-window-notices = TailSocks 中你尚未看到的消息：{ $count }
files-no-window = 此系统无法打开单独的发送窗口，因此请在此选择设备。
files-last-known = 最后已知：
files-too-many = 文件太多，无法一次交接：{ $count }。请在此窗口中选择。
files-drop = 放下文件以选择发送位置
files-old = 后台程序太旧
files-no-taildrop = 它无法发送或接收文件。请在此窗口顶部或设置中替换它。
files-tab-send = 发送
files-tab-received = 已接收
files-tab-history = 历史记录

# Sending
files-send-title = 发送文件
files-choose = 选择文件…
files-choose-hint = { $os ->
        [linux] 或者在桌面环境允许时，将文件拖到此窗口。点击“发送”之前不会发送任何内容。
       *[other] 或者将文件拖到此窗口。点击“发送”之前不会发送任何内容。
    }
files-no-dialog = 系统的文件对话框没有打开。在 Linux 上它需要 xdg-desktop-portal 或 zenity。你也可以把文件拖到这里，或使用此命令：tailsocks send
files-remove = 移除
files-remove-all = 全部移除
files-chosen = 已选择：{ $count } 个，{ $size }
files-more = 另有 { $count } 个
files-is-folder = 无法发送文件夹。请打包成压缩文件再发送。
files-missing = 没有这个文件。
files-not-regular = 这不是普通文件。
files-unreadable = 无法读取。
files-device = 发送到哪台设备？
files-no-files = 请选择文件。
files-no-device = 请选择设备。
files-bad-files = 请移除无法发送的文件。
files-device-gone = 所选设备已不在列表中。
files-outdated = 与 TailSocks 的后台程序没有连接。
files-offline = 离线
files-other-user = 其他用户的设备，网络规则不允许
files-not-allowed = 此网络中已关闭 Taildrop
files-no-taildrop-there = 此设备不支持 Taildrop
files-not-ready = 此账号未连接
files-send = 发送
files-send-to = 发送到 { $name }

# What is or was sent
files-sends-title = 已发送的文件
files-to = 发往 { $name }
files-queued = 等待中
files-sending = 发送中
files-finishing = 设备正在保存
files-busy = 设备忙
files-busy-info = 设备仍在处理之前对同名文件的传输。TailSocks 会重试。
files-error-busy = 设备拒绝了：之前的传输仍未结束
files-error-busy-info = 设备仍保持着之前对同名文件的传输处于打开状态，因此拒绝了这次传输。这可能持续数小时。请用另一个名称发送该文件，或在那台设备上重启 Tailscale 或 TailSocks 后再试。
files-error-maybe-there = 它可能已经在那里了。请先在设备上查看。
files-error-maybe-there-info = 设备仍保持着之前对同名文件的传输处于打开状态，可能已经收到了整个文件。因此不会自动重试这次传输。请先在设备上查看。
files-done = 已发送
files-failed = 未发送
files-canceled = 已取消
files-unknown = 状态未知
files-cancel = 取消
files-retry = 重试
files-progress = { $done } / { $size }
files-speed = { $speed }/s

# Receiving
files-problem-line = 已接收的文件有问题：{ $reason }
files-folder = 文件夹
files-folder-other = 其他文件夹
files-folder-default = 默认文件夹
files-folder-unknown = 未知
files-folder-change = 更改…
files-folder-own = 使用默认值
files-folder-open = 打开文件夹
files-waiting = { $count ->
        [one] 已收到 { $count } 个文件，但尚未放入文件夹。它是安全的，TailSocks 会重试。
       *[other] 已收到 { $count } 个文件，但尚未放入文件夹。它们是安全的，TailSocks 会重试。
    }
files-problem = 已接收的文件有问题。已经收到的文件是安全的。
files-from = 来自 { $name }
files-stalled = 没有数据到达
files-none = 尚未收到任何文件
files-not-received = 未接收
files-saved-as = 已保存为 { $name }
files-open = 打开
files-show = 在文件夹中显示
files-moved = 文件已不在原处：{ $path }
files-no-folder-yet = 文件夹不存在。第一个文件到达时会创建默认文件夹。

# Sizes and times
files-size-b = { $n } B
files-size-kb = { $n } kB
files-size-mb = { $n } MB
files-size-gb = { $n } GB
files-ago-now = 刚刚
files-ago-minutes = { $n } 分钟前
files-ago-hours = { $n } 小时前
files-ago-days = { $n ->
        [one] { $n } 天前
       *[other] { $n } 天前
    }
files-settings-taildrop = Taildrop 设置
files-settings-drive = Taildrive 设置

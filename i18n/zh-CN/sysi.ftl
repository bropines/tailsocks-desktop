# Messages start with "sysi-". They are about the menus of the system.

sysi-title = 菜单和快捷键
sysi-line = 从文件管理器发送文件、链接、快捷键

# The name of the item in the menu of a file on Windows. The Finder and the
# file managers of Linux have the same one, see packaging/.
sysi-send = 用 TailSocks 发送

sysi-links = 打开 tailsocks:// 链接
sysi-links-hint = 程序和网站随后可以打开 TailSocks 的某个页面。链接只会打开页面，不会更改、填写或发送任何内容，也不会启动账号。这会在注册表中你的类下添加键“tailsocks”，关闭后会将其移除。不影响其他用户。
sysi-menu = 文件菜单中的“用 TailSocks 发送”
sysi-menu-hint = 它会打开带有这些文件的发送窗口。在你选择设备并点击“发送”之前不会发送任何内容。在 Windows 11 中它位于“显示更多选项”下。超过 15 个文件时 Windows 不会显示它：请使用“发送到”。这会在注册表中你的类下添加一个键，关闭后会将其移除。不影响其他用户。
sysi-send-to = “发送到”中的 TailSocks
sysi-send-to-hint = 它会打开带有所有所选文件的发送窗口。在你选择设备并点击“发送”之前不会发送任何内容。这会在你的“发送到”文件夹中添加一个快捷方式，关闭后会将其移除。
sysi-finder = 从访达发送
sysi-finder-line = 在文件菜单中，也在“服务”下
sysi-finder-hint = “用 TailSocks 发送”随应用一起提供，TailSocks 位于“应用程序”文件夹时 macOS 会显示它。它只会打开发送窗口。在你选择设备并点击“发送”之前不会发送任何内容。你可以在 macOS 设置中将其关闭：键盘、键盘快捷键、服务、文件和文件夹。如果应用被删除，它也会消失。
sysi-linux = 从文件管理器发送
sysi-linux-line = 在 TailSocks 的文件夹中运行“./menu.sh add”
sysi-linux-hint = 如果已安装 Nautilus、Nemo、Caja、Dolphin 和 Thunar，这会把“用 TailSocks 发送”添加到它们的菜单中，并把 TailSocks 添加到桌面菜单。在 Nautilus、Nemo 和 Caja 中它位于“脚本”下，在 Thunar 中位于“发送到”下。它只会打开发送窗口。在你选择设备并点击“发送”之前不会发送任何内容。运行“./menu.sh remove”可将其移除。

sysi-checking = 正在询问系统…
sysi-failed = 更改失败
sysi-add = 添加
sysi-remove = 移除
sysi-repair = 修复
sysi-use-this = 使用这一个
sysi-part = 只存在其中一部分
sysi-part-hint = 某项更改没有完成。“修复”会补上缺少的部分，“移除”会移除其余部分。
sysi-copy = 它启动的是另一个副本：{ $program }
sysi-replaces = 它现在启动的是 TailSocks 的另一个副本：{ $program }。此后它将启动下面这个。
sysi-other = 不是由 TailSocks 添加的：{ $what }
sysi-other-hint = TailSocks 不会更改或移除不是它添加的条目。请在它自己的程序中或在注册表中更改这一项。
sysi-not-chosen = Windows 使用了其他程序：{ $what }
sysi-not-chosen-hint = TailSocks 已添加了它的条目，但这些链接选择了另一个程序。请在 Windows 设置的“应用”、“默认应用”中选择 TailSocks。

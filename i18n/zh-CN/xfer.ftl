# Messages start with "xfer-". They are about transferring files: typed paths, several downloads and their folder, the file manager, and notifications.

# A typed path
xfer-path = 此共享文件夹中的路径
xfer-path-go = 前往
xfer-path-info =
    从当前打开的共享文件夹开始，名称之间用“/”分隔，例如 2026/photos。留空则打开共享文件夹本身。
    它不能指向另一台设备、另一个共享文件夹或这台电脑。
xfer-path-local = 这是这台电脑的路径，不是共享文件夹中的路径。
xfer-path-url = 这是一个地址。只需输入文件夹的名称。
xfer-path-up = 路径不能向上。请从共享文件夹开始输入，不要使用“.”和“..”。
xfer-path-name = 路径中有名称无法使用。

# Several downloads
xfer-choose = 选择多项
xfer-choose-one = 选择：{ $name }
xfer-choose-page = 选择本页
xfer-choose-info =
    在你点击“下载所选”之前不会下载任何内容。所选内容会在此文件夹的所有页面上保留。
    文件夹会先被统计，然后 TailSocks 会询问你。单独的文件会立即开始。
xfer-download-chosen = 下载所选：{ $count }
xfer-chosen = 下载所选内容
xfer-chosen-files = 所选文件：{ $count }
xfer-chosen-without = 无法下载的文件夹：{ $count }
xfer-chosen-new = 每个文件夹都放入一个新文件夹。不会替换任何文件。如果其中一个失败，其他的会继续。
xfer-not-begun = 未加入下载：{ $count }
xfer-at-once = 同时下载数
xfer-at-once-info = 单独下载的每个文件算一个，整个文件夹也算一个：其中的文件会依次下载。数值调小后，已在运行的下载会继续。

# Where they are saved
xfer-folder-kept = TailSocks 会为此账号记住这个文件夹。
xfer-folder-old = 后台程序太旧，无法记住此文件夹，因此窗口关闭后就会忘记。
xfer-folder-refused = 未下载任何内容：无法将文件保存到此文件夹
xfer-folder-choose = 选择文件夹并下载…

# Notifications. The lock screen shows them, so they have only numbers.
xfer-sent-done = 已发送的文件：{ $count }。
xfer-sent-failed = 未发送的文件：{ $count }。
xfer-sent-unsure = 可能已送达但无法确定的文件：{ $count }。
xfer-loaded-done = 已完成的下载：{ $count }。
xfer-loaded-failed = 失败的下载：{ $count }。
xfer-loaded-unsure = 有遗漏的下载：{ $count }。

# The template for Taildrive in the admin console
xfer-policy = 规则模板…
xfer-policy-info = 该按钮会在管理控制台中打开“个人自有设备之间的 Taildrive”模板。它本身不会更改任何内容：你可以在那里查看它添加了什么，检查后像其他策略更改一样保存它。
xfer-policy-server = 管理控制台有 Taildrive 的模板，但仅适用于 Tailscale 自己服务器上的网络。
xfer-policy-hidden = 管理控制台有这些规则的模板。要查看它，请在“设置”→“{ $category }”中开启“{ $switch }”。
xfer-policy-none = 没有配置可以更改“{ $name }”网络的规则
xfer-policy-how = 它需要一个带有令牌或客户端密钥的 Tailscale 配置。请为其开启“允许更改”。在这里添加或更改一个配置，然后在这条消息中选择它。
xfer-policy-which = 哪个配置属于“{ $name }”的网络？
xfer-policy-check = 请检查配置“{ $profile }”是否属于“{ $name }”的网络。目前尚未更改任何内容。
xfer-policy-missing = 此版本的后台程序没有 Taildrive 模板

# The WebDAV proxy in the file manager
xfer-dav = 在文件管理器中打开
xfer-dav-open = 连接…
xfer-dav-info = 访达或你桌面的文件管理器会打开上面的地址。在你于那里断开连接之前，系统会把共享文件夹显示为一台服务器。
xfer-dav-password = 系统会询问用户名和密码。请输入上面的用户名，并在这里复制密码后粘贴。TailSocks 不会把密码交给任何程序。系统可能会提示保存它。
xfer-dav-asked = 请回答系统的询问
xfer-dav-closed = 请先开放上面的代理
xfer-dav-address = 其地址不属于这台电脑
xfer-dav-windows = 资源管理器不会向这样的地址发送密码
xfer-dav-no-webdav = 文件管理器没有 WebDAV：缺少 gvfs-backends 或 gvfs
xfer-dav-unknown = 不知道此桌面的文件管理器。请使用上面的地址。

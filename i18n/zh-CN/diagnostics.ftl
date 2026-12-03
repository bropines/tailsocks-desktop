# Messages start with "diag-".
diag-title = 诊断
diag-tab-state = 状态
diag-tab-logs = 日志
diag-tab-report = 报告
diag-close = 关闭
diag-no-service = 与后台程序没有连接
diag-needs-service = 这需要 TailSocks 的后台程序，但与它没有连接。
diag-old-service = 正在运行的 TailSocks 后台程序可能比此窗口更旧，尚不了解这一点。请替换它：按钮在此窗口顶部，或在设置的“关于 TailSocks”下。

diag-warnings = 警告
diag-warnings-none = Tailscale 没有报告问题
diag-warnings-unknown = 没有账号在运行
diag-health-last-known = 最后已知的警告
diag-since-now = 不到一分钟
diag-since-minutes = 已持续 { $count ->
        [one] { $count } 分钟
       *[other] { $count } 分钟
    }
diag-since-hours = 已持续 { $count ->
        [one] { $count } 小时
       *[other] { $count } 小时
    }
diag-since-days = 已持续 { $count ->
        [one] { $count } 天
       *[other] { $count } 天
    }

diag-checks = 设置
diag-checks-hint = 这些检查只是查看。不会更改任何内容，也不会发送任何内容。
diag-checks-again = 重新检查
diag-checks-fine = 没有问题
diag-checks-fine-count = 正常：{ $count }
diag-checks-problems = 问题：{ $count }
diag-checks-unknown = 未知：{ $count }

diag-report = 报告
diag-report-line = 复制之前你可以先查看
diag-report-hint = 版本、状态、设置（只有是、否和数量）、检查结果以及日志的最后几行，不含私人数据。复制之前你可以看到全部内容。TailSocks 不会把它发送到任何地方。
diag-report-make = 创建报告
diag-report-read = TailSocks 无法识别所有私人数据。分享报告之前请先阅读。
diag-report-copy = 复制

diag-log-service = 后台程序
diag-log-search = 搜索
diag-log-pause = 暂停
diag-log-continue = 继续
diag-log-about = 复制与保存
diag-log-hide = 隐藏私人数据
diag-log-hide-hint = 私人数据会在此处、搜索中以及你复制和保存的内容中被隐藏。这会隐藏节点密钥、登录链接、电子邮件地址、tailnet 的名称、这台电脑及其用户的名称以及公网 IP 地址。像 100.64.0.0/10 这样的本地地址会保留。其他私人数据也可能保留。用于登录的密钥和密码始终会被隐藏。
diag-log-not-hidden = 此处显示私人数据，复制的内容和文件中也会包含它们。
diag-log-copy = 复制所选
diag-log-copy-all = 复制显示的
diag-log-copy-hint = 点击一行即可选中。按住 Shift 点击可选中直到该行的所有显示行。没有选择时，会复制所有显示的行。保存会保存整个日志。
diag-log-save = 保存…
diag-log-older = 加载更早的行
diag-log-many = 如果行数非常多，此页面只保留最新的行。所有行都保留在文件中。
diag-log-gap = 缺少一些行：它们在被读取之前就已被移除。
diag-log-old = 可能有更新的行：与后台程序没有连接。
diag-log-loading = 正在加载日志…
diag-log-no-layer = 与后台程序没有连接
diag-log-no-layer-line = 日志由它读取。它应答后，这些行就会出现。
diag-log-failed = 无法读取日志
diag-log-again = TailSocks 每隔几秒会重试。
diag-log-empty = 此日志为空
diag-log-empty-line = 新的行会自动出现在这里。
diag-log-filtered = 筛选条件隐藏了所有行
diag-log-loaded = 已加载的行：{ $count }
diag-log-reset = 重置
diag-level-all = 所有行
diag-level-warnings = 警告和错误
diag-level-errors = 错误
diag-level-hint = 级别是根据词语猜测的。没有已知级别的行始终会显示。
diag-save-path = 将整个日志保存到此文件（完整路径）：
diag-save-replace = 替换已有的文件
diag-save = 保存
diag-saved = 已保存：{ $path }

# The warnings of tailscaled, as on Android.
diag-health-no-derp-connection = 未连接到中继
diag-health-no-derp-home = 未连接到中继
diag-health-derp-timed-out = 中继无响应
diag-health-derp-region-error = 中继区域不可用
diag-health-not-in-map-poll = 协调服务器不可达
diag-health-mapresponse-timeout = 协调服务器无响应
diag-health-tls-connection-failed = 安全连接失败
diag-health-network-status = 无网络
diag-health-no-udp4-bind = UDP 不可用
diag-health-magicsock-receive-func-error = 网络错误
diag-health-login-state = 需要登录
diag-health-tailsocks-login-unconfirmed = 登录服务器尚未确认登录
diag-health-dns-forward-failing = Tailscale DNS 无应答
diag-health-local-log-config-error = 该网络要求日志
diag-health-local-log-config-error-text = 此网络要求其设备上传日志。TailSocks 绝不会这样做，因此它的 tailscaled 会断开连接。网络管理员可以关闭网络流日志。
diag-health-tailsocks-exit-guard = 断网保护正在阻止流量
diag-health-tailsocks-exit-guard-text = 所选出口节点没有可用路由，因此 TailSocks 正在阻止会绕过它的流量。如果在连接时看到这条提示，请稍等片刻。如果一直如此，请选择另一个出口节点或将其关闭。没有出口节点时，网站会看到此设备的地址。
diag-health-tailsocks-exit-guard-dns = DNS 请求正在直接发出
diag-health-tailsocks-exit-guard-dns-text = DNS 无法经由出口节点工作，因此 TailSocks 按你的允许从此设备发起了查询。DNS 服务器可以看到网站名称和此设备的地址。到网站的连接仍不会绕过出口节点。

# The checks. A Go test compares these with go/internal/doctor/findings.go.
diag-check-check-not-finished = 此检查未能按时完成。
diag-check-check-not-finished-advice = 请重试。磁盘或网络文件夹可能没有响应。
diag-check-check-failed = 此检查失败：{ $reason }
diag-check-layer-ok = TailSocks 的后台程序与此程序的版本号相同（{ $version }）。
diag-check-layer-old = 正在运行的 TailSocks 后台程序（{ $version }）比此程序（{ $client }）更旧。
diag-check-layer-old-advice = 点击 TailSocks 窗口顶部的“替换”。如果 tailscaled 或其启动设置已更改，正在运行的账号会重启一次，其连接会短暂中断。
diag-check-layer-new = 此程序（{ $client }）比正在运行的 TailSocks 后台程序（{ $version }）更旧。
diag-check-layer-new-advice = 请启动此程序的新版本。
diag-check-layer-unknown = 无法比较版本。后台程序：{ $version }，此程序：{ $client }
diag-check-tailscaled-ok = TailSocks 的 tailscaled 存在（{ $version }）。
diag-check-tailscaled-missing = 缺少 tailscaled：{ $path }
diag-check-tailscaled-missing-advice = 请重新安装 TailSocks。
diag-check-tailscaled-other = TailSocks 旁边的 tailscaled 不是为它制作的（{ $version }）。它不认识断网保护。
diag-check-tailscaled-other-advice = 请重新安装 TailSocks。
diag-check-tailscaled-version = tailscaled 的版本是 { $version }，但 TailSocks 需要 { $wanted }。
diag-check-tailscaled-version-advice = 请重新安装 TailSocks。
diag-check-tailscaled-unknown = 不知道 tailscaled 的版本：{ $reason }
diag-check-daemon-ok = 正在运行的 tailscaled 版本正确（{ $version }）。
diag-check-daemon-other = 正在运行的 tailscaled 不是为 TailSocks 制作的（{ $version }）。它不认识断网保护。
diag-check-daemon-other-advice = 请停止此账号并重新启动。这会中断经由其代理的连接。
diag-check-daemon-version = 正在运行的 tailscaled 的版本仍是 { $version }，而不是 { $wanted }。
diag-check-daemon-version-advice = 请停止此账号并重新启动。这会中断经由其代理的连接。
diag-check-daemon-unknown = 不知道正在运行的 tailscaled 的版本：{ $reason }
diag-check-rights-ok = 只有你能打开数据文件夹。
diag-check-rights-open = 不只有你拥有对它的权限：{ $path }。这台电脑的其他用户可能能查看或更改其中的内容。
diag-check-rights-open-advice = 请只允许你自己打开数据文件夹。
diag-check-rights-owner = 它属于另一个用户：{ $path }
diag-check-rights-owner-advice = 请把你自己设为所有者。以管理员身份启动之后会出现这种情况。
diag-check-rights-unknown = 不知道谁能打开数据文件夹：{ $reason }
diag-check-write-ok = 数据文件夹的权限允许写入。
diag-check-write-no = TailSocks 可能无法写入 { $path }
diag-check-write-no-advice = 请允许你自己写入那里，并检查磁盘是否为只读。
diag-check-write-unknown = 不知道 TailSocks 能否写入其数据文件夹：{ $reason }
diag-check-space-ok = 数据文件夹有 { $free } MB 的可用空间。
diag-check-space-low = 数据文件夹只有 { $free } MB 的可用空间。没有空间就无法保存设置和密钥。
diag-check-space-low-advice = 请释放一些空间。
diag-check-space-unknown = 不知道可用空间：{ $reason }
diag-check-place-ok = 数据文件夹位于本地磁盘上，不在已知的 OneDrive 或 iCloud Drive 文件夹中。
diag-check-place-network = 数据文件夹位于网络文件夹中（{ $name }）。设置和密钥可能会在那里丢失。
diag-check-place-network-advice = TailSocks 运行时请不要移动任何内容。先把它连同账号一起关闭。
diag-check-place-cloud = 数据文件夹位于 { $name } 中。这会复制密钥，而两台电脑绝不能使用同一份密钥。
diag-check-place-cloud-advice = TailSocks 运行时请不要移动任何内容。先把它连同账号一起关闭。
diag-check-place-unknown = 不知道数据文件夹是否位于本地磁盘上：{ $reason }
diag-check-ports-unknown = 不知道哪些端口正在使用：{ $reason }
diag-check-port-ours = 账号的 tailscaled 使用它的端口 { $port }。
diag-check-port-free = 端口 { $port } 空闲。
diag-check-port-others-unknown = 你的程序都没有使用端口 { $port }。系统不会说明其他用户的程序是否在使用。
diag-check-port-others-unknown-advice = 如果有，账号启动时会说明。
diag-check-port-missing = tailscaled 在运行，但没有任何程序监听其端口 { $port }。
diag-check-port-missing-advice = 如果它不是刚刚启动，请查看它的日志。
diag-check-port-busy = 另一个程序正在使用端口 { $port }：{ $process }
diag-check-port-busy-advice = 请结束该程序。在此之前此账号可能无法启动。
diag-check-port-busy-unknown = 另一个程序正在使用端口 { $port }。不知道它的名称。
diag-check-port-busy-unknown-advice = 它可能属于另一个用户。在它结束之前此账号可能无法启动。
diag-check-port-user-unknown = 端口 { $port } 正在使用中。不知道是否是此账号的 tailscaled 在使用。
diag-check-port-account-unknown = 不知道谁应该使用端口 { $port }，因为不知道账号的 tailscaled：{ $reason }
diag-check-tailscale-none = 没有发现其他 Tailscale 客户端的迹象。
diag-check-tailscale-installed = 已安装另一个 Tailscale 客户端，但没有运行：{ $what }
diag-check-tailscale-running = 另一个 Tailscale 客户端正在运行：{ $what }。两者可以同时使用。
diag-check-tailscale-running-advice = 这台电脑可能会以相似的名称在同一个网络中出现两次。如果另一个客户端使用出口节点或到其他网络的路由，TailSocks 的连接也会经过它们。
diag-check-tailscale-unclear = 不知道此 tailscaled 是否属于 TailSocks：{ $what }。{ $reason }
diag-check-tailscale-unknown = 不知道是否有另一个 Tailscale 客户端在运行：{ $reason }
diag-check-netbird-running = NetBird 正在运行：{ $what }。TailSocks 与它并存工作。
diag-check-netbird-running-advice = 两者都可能使用 100.64.0.0/10 中的地址。开启断网保护时，TailSocks 会拒绝 NetBird 的地址，除非你在设置的断网保护下允许它的网络。
diag-check-clock-maybe-wrong = tailscaled 报告某台服务器的证书在此时无效。这台电脑的时钟可能不对。
diag-check-clock-maybe-wrong-advice = 请检查日期、时间和时区。
diag-check-byedpi-ok = 此安装包中的 ByeDPI 存在。
diag-check-byedpi-missing = 有账号使用此安装包中的 ByeDPI，但它不存在或无法运行。没有它，该账号无法启动。
diag-check-byedpi-missing-advice = 请重新安装 TailSocks。如果此安装包没有 ByeDPI，请在账号设置中选择它的程序，或在那里关闭 ByeDPI。
diag-check-share-ok = 其他设备可以使用的共享文件夹：{ $count }。网络规则决定谁可以读取或更改它们。
diag-check-share-shields = 文件夹已共享，但账号阻止了传入连接，因此没有人能访问它们。
diag-check-share-problem = 文件夹共享已开启，但没有共享任何内容：{ $reason }
diag-check-share-problem-advice = 共享文件夹页面会说明可以怎么做。
diag-check-share-folder = 已不存在或无法使用的共享文件夹：{ $count }
diag-check-share-folder-advice = 请恢复它们，或把它们从共享文件夹中移除。
diag-check-share-new = 其他程序添加或更改的文件夹：{ $count }。它们没有被共享。
diag-check-share-new-advice = 请在共享文件夹页面查看它们。在那里同意它们，或移除它们。
diag-check-lan-open = 代理已向本地网络开放，地址：{ $addresses }。那里的每个人都可以连接，但需要密码，而密码是未加密发送的。
diag-check-lan-closed = 代理在 { $address } 上对本地网络是关闭的：{ $reason }
diag-check-lan-closed-advice = 如果这是你想要的网络，请在代理设置中重新开放该地址。在这台电脑上它们仍然可用。
diag-check-lan-unknown = 不知道代理是否在 { $address } 上向本地网络开放。
diag-check-lan-problem = 来自本地网络的访问有问题：{ $reason }
diag-check-lan-problem-advice = 在解决之前，请在代理设置中将其关闭。
diag-check-dpi-both = 有账号开启了 ByeDPI，而此程序也在更改连接以绕过封锁：{ $what }。两者同时使用可能会破坏连接。
diag-check-dpi-both-advice = 如果无法连接控制服务器，请关闭其中一个。
diag-check-dpi-other = 此程序在更改连接以绕过封锁：{ $what }。所有账号都已关闭 ByeDPI，因此它们不会互相干扰。
diag-check-dpi-unknown = 有账号开启了 ByeDPI。不知道其他程序（如 zapret 或 GoodbyeDPI）是否也在更改连接：{ $reason }

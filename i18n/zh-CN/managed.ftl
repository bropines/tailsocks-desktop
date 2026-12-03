# Managing this computer from a phone. "Tailnet" is the account's network.

managed-title = 管理这台电脑
managed-line = 来自已配对的设备
managed-on = 允许已配对的设备管理这台电脑
managed-on-hint = 此账号的 tailnet 中，你用代码配对的设备可以在这里管理该账号。每个账号默认关闭，直到你开启。
managed-older = 后台程序版本过旧，无法使用此功能
managed-from = { $count ->
    [one] 可从 { $count } 台设备管理
   *[other] 可从 { $count } 台设备管理
}

# States
managed-state-unknown = 未知
managed-state-off = 已关闭
managed-state-off-unsaved = 已关闭，但重启后可能恢复
managed-state-unsaved = 已关闭，但配对未保存
managed-state-no-incoming = 已开启，但传入连接被阻止
managed-state-open = 向 tailnet 开放：端口 28115
managed-state-waiting = 已开启，等待账号运行
managed-state-starting = 正在开启
managed-state-failed = 已开启，但无法工作
managed-turning-on = 正在检查并开启…
managed-needs-account = 请先连接账号
managed-problem = 管理：出了什么问题
managed-unsaved = 配对未保存
managed-unsaved-hint = 会再次尝试。在此之前，已移除的设备可能在 TailSocks 重启后重新进入。
managed-unreachable = 没有设备能访问它
managed-off = 关闭
managed-off-hint = 开启过程中也可以使用。如果之前未能记录，会再次尝试。
managed-off-button = 关闭

# The question before it is on
managed-on-question = 允许已配对的设备管理“{ $name }”吗？
managed-on-who = 此账号的 tailnet 规则允许的每台设备，随后都可以访问这台电脑的 28115 端口。显示配对码期间，它们还可以尝试输入配对码。
managed-on-again = { $count ->
    [one] 之前配对的 { $count } 台设备仍然有效，它可以立即再次管理这台电脑。
   *[other] 之前配对的 { $count } 台设备仍然有效，它们可以立即再次管理这台电脑。
}
managed-on-port = 开启期间，tailnet 无法通过 28115 端口访问这里的任何其他程序。
managed-on-tun = 这只适用于代理模式。在 TUN 模式下它不起作用，也不会开放任何东西。
managed-on-yes = 开启
managed-unknown-rights = 尚不清楚已配对的设备可以做什么。请稍候。
managed-rights-owner = 你自己的设备成为所有者。所有者可以：{ $all }。
managed-rights-guest = 他人的设备和带标签的设备成为访客。访客可以：{ $all }。
managed-can-status = 查看此账号的状态、出口节点和警告，以及这台电脑的名称、系统和版本
managed-can-unpair = 结束自己的配对
managed-can-identify = 在这里显示自己的名称
managed-can-exit-nodes = 查看此账号可以使用哪些出口节点
managed-can-exit-node-set = 选择此账号的出口节点，使其流量经由该设备
managed-can-exit-node-clear = 在确定断网保护已关闭时，关闭出口节点。此账号的流量随后会直接发出
managed-can-settings = 查看此账号的 DNS、子网和本地网络设置，以及这台电脑向 tailnet 提供的内容
managed-can-settings-accept-dns = 开启和关闭 tailnet 的 DNS
managed-can-settings-accept-routes = 开启和关闭其他设备的子网
managed-can-settings-exit-node-lan-access-off = 关闭出口节点旁的本地网络访问
managed-can-settings-advertise-exit-node-off = 停止将这台电脑作为出口节点提供
managed-can-settings-advertise-routes-off = 停止提供子网
managed-can-settings-full-control-off = 关闭完全控制
managed-can-settings-advertise-exit-node = 将这台电脑作为出口节点提供，让他人使用它的互联网连接
managed-can-settings-advertise-routes = 提供任意子网，让他人访问这台电脑所在网络中的设备
managed-can-action-reconnect-relays = 重新连接中继
managed-can-confirm = 确认自己的更改
managed-changes-undone = 可能使设备断开连接、或会开放某些内容的更改，如果同一设备没有确认，60 秒后会被撤销。你在这里自己做的更改永远不会被撤销。开启断网保护时，设备可以选择另一个出口节点，但永远不能将其关闭、更改 tailnet 的 DNS 或开启子网。后台程序未运行时，不会撤销任何内容。
managed-rights-paired = 这对已经配对的设备同样适用。

# What they may do
managed-access = 已配对的设备可以做什么
managed-more = 此版本能做更多
managed-more-line = 已配对的设备暂时还不能做
managed-more-hint = 更新绝不会自行给已配对的设备更多权限。你可以查看新增的内容并选择允许。
managed-more-button = 查看…
managed-agree-question = 允许“{ $name }”已配对的设备做更多吗？
managed-agree-yes = 允许
managed-guests = 访客可以选择出口节点
managed-guests-hint = 访客是他人的设备和带标签的设备。关闭后，访客尚未确认的更改会被撤销。
managed-guests-question = 允许访客选择“{ $name }”的出口节点吗？
managed-guests-opens = 访客随后可以让此账号的流量经由此账号可用的任何出口节点，包括访客自己的设备。该设备能看到流量去向，并能读取和更改未加密的内容。开启断网保护时也是如此。
managed-guests-yes = 允许访客选择
managed-full = 所有者的完全控制
managed-full-hint = 所有者还可以把这台电脑及其网络作为出口节点提供。只能在这里开启，已配对的所有者可以将其关闭。关闭后，需要它的未确认更改会被撤销。
managed-full-question = 授予所有者对“{ $name }”的完全控制吗？
managed-full-opens = 所有者的设备随后可以让他人以这台电脑的地址使用其互联网连接，并访问其本地网络中的设备。tailnet 批准后即可生效，批准也可能自动完成。被盗的手机同样可以这样做。访客不会得到更多权限。
managed-full-yes = 授予完全控制

# An open change
managed-change = 来自设备的更改
managed-change-open = 尚未确认
managed-change-hint = 如果同一设备没有及时确认，它会被撤销。你也可以现在决定。如果你自己更改了同一项设置，则以你的为准。如果旧值现在可能不够安全，则不会自动撤销，由你来决定。
managed-change-left = { $seconds } 秒后撤销
managed-change-undoing = 正在撤销
managed-change-waits = 等待账号运行并连接
managed-change-again = 会再次尝试
managed-change-failed = 无法撤销
managed-change-failed-hint = 因此暂时保持原样。你可以保留它，或自己更改该设置。
managed-change-undo = 立即撤销
managed-change-keep = 保留
managed-change-lost = 更改的记录不正确
managed-change-lost-hint = 某台设备的更改可能没有被撤销，或在已结束后仍被撤销。请检查出口节点和其他设置。在你检查之前，设备不能更改任何内容。
managed-change-checked = 我已检查
managed-key-exit-node = 出口节点
managed-key-accept-dns = tailnet 的 DNS
managed-key-accept-routes = 其他设备的子网
managed-key-exit-node-lan-access = 出口节点旁的本地网络
managed-key-advertise-exit-node = 作为出口节点提供
managed-key-advertise-routes = 提供的子网
managed-key-full-control = 完全控制
managed-action-reconnect-relays = 重新连接中继
managed-value-none = 无
managed-none-exit = 无出口节点
managed-value-on = 开
managed-value-off = 关
managed-value-auto = 自动选择

# Pairing
managed-pair = 配对设备
managed-pair-hint = 显示一个代码，供另一台设备上的 TailSocks 使用。在那里打开这台电脑，输入或扫描该代码。
managed-pair-button = 显示代码…
managed-pair-not-open = 必须先开启
managed-code-question = 显示“{ $name }”的配对码吗？
managed-code-who = 10 分钟内，tailnet 规则允许的每台设备都可以尝试输入该代码。累计输错 5 次后，代码失效。第一台输入正确代码的设备即完成配对。
managed-code-class = 因此不要给其他任何人看。所有者在你移除之前一直保持配对，访客保持 24 小时。离开此页面时代码即失效。
managed-code-yes = 显示代码
managed-code-enter = 在另一台设备的 TailSocks 中输入或扫描
managed-code-left = { $time } 后失效
managed-code-wrong = { $name } 输入了错误的代码。剩余：{ $count }
managed-code-hide = 结束代码
managed-code-no-qr = 这台电脑的名称太长，无法生成二维码。请输入数字。
managed-last-code = 上一个代码
managed-ended-paired = 已配对：{ $name }（{ $class }）
managed-ended-locked = 因错误代码过多而结束，最后一次来自 { $name }
managed-ended-expired = 已超时
managed-ended-other = 已结束，原因未知

# Devices
managed-devices = 已配对的设备
managed-paired = 配对
managed-none = 没有已配对的设备
managed-until-removed = 直到你移除
managed-left = { $count } { $unit ->
    [minutes] 分钟
    [hours] 小时
   *[days] 天
}
managed-paired-at = 配对时间：{ $ago }
managed-used-at = 最近请求：{ $ago }
managed-remove = 移除

# What has happened
managed-seen = 我已看到
managed-journal = 日志
managed-journal-all = 显示全部
managed-event-paired = 已配对
managed-event-pair-failed = 代码错误
managed-event-pair-locked = 错误代码过多，代码已失效
managed-event-unpaired = 已结束自己的配对
managed-event-revoked = 已在此处移除
managed-event-revoked-all = 所有配对已在此处删除
managed-event-expired = 已超时
managed-event-reset = 配对已被删除
managed-event-identify = 请求在此处显示
managed-event-denied = 已拒绝
managed-event-exit-node = 已选择
managed-event-setting = 已更改
managed-event-action = 已执行此操作
managed-event-unsure = 此操作可能没有成功
managed-event-confirmed = 已确认自己的更改
managed-event-kept = 其更改已在此处保留
managed-event-taken = 其更改未被撤销，因为已在此处更改过
managed-event-gone = 其更改已随登录一起消失
managed-event-reverted = 其更改已被撤销
managed-event-not-reverted = 其更改无法撤销
managed-why-not-confirmed = 未确认
managed-why-restarted = 后台程序已重启
managed-why-turned-off = 此功能已关闭，或登录已变化
managed-why-pairing-ended = 其配对已结束
managed-why-right-ended = 它不再被允许这样做
managed-why-undone-here = 已在此处撤销
managed-why-other-value = 设置的值与设备请求的不同
managed-why-op-not-agreed = 你尚未允许此操作
managed-why-op-guest-exit-off = 访客不可选择出口节点
managed-why-op-old-version = 其 TailSocks 无法确认更改
managed-why-op-needs-full = 完全控制已关闭
managed-why-setting-unknown = 不是设备可以更改的设置
managed-why-setting-only-at-device = 只能在这里进行
managed-why-action-unknown = 电脑不会为设备执行此操作
managed-why-kill-switch = 断网保护已开启，或状态未知
managed-why-wrong-token = 密钥错误
managed-why-user-changed = 它现在属于别人
managed-why-class-lost = 它不再是所有者的设备
managed-why-op-never = 这绝不允许
managed-why-op-not-allowed = 它不被允许这样做
managed-why-unreadable = 文件已损坏
managed-why-not-writable = 文件无法写入
managed-why-missing = 文件已丢失，因此管理已关闭
managed-why-another-node = 这台电脑已作为另一台设备登录
managed-why-logged-out = 该账号已退出登录

# End all
managed-end = 结束所有远程管理
managed-end-hint = 针对所有账号：将其关闭，结束所有连接，并删除代码和配对。即使无法保存也能生效，但错误信息会说明这一点。
managed-end-button = 全部结束…
managed-end-question = 结束所有远程管理吗？
managed-end-all = 将同时对所有账号关闭。所有账号的代码和配对都会被删除。
managed-end-again = 要再次管理这台电脑，必须重新开启，并重新配对每台设备。
managed-end-yes = 全部结束

# In "What is reachable"
managed-fact = 管理这台电脑
managed-fact-hint = 开启期间，tailnet 规则允许的设备可以访问 28115 端口。只有已配对的设备才能做事，而且只能做其页面所列的事。
managed-port = 管理开启时关闭端口 28115
managed-port-hint = 关闭后，此端口适用普通的 tailnet 访问规则。如果管理停止，本机的其他用户可能会收到已配对设备的令牌。

# 访客的限时所有者权限 (F115)
managed-can-elevate-request = 请求限时的所有者权限。由你决定，系统会确认是你本人
managed-elevate = 所有者权限请求
managed-elevate-for = 请求 { $count } { $unit ->
    [minutes] 分钟
    [hours] 小时
   *[days] 天
}的所有者权限
managed-elevate-until-pairing = 请求直到其配对结束的所有者权限（最长 24 小时）
managed-elevate-hint = 权限有效期间，此设备可以做所有者能做的事，但不会超过你允许所有者做的范围。系统会要求你确认：Touch ID、Windows Hello 或此电脑的密码。权限会在时间结束、你结束它、其配对结束以及 TailSocks 重启时自动结束。
managed-elevate-allow = 允许…
managed-elevate-refuse = 拒绝
managed-elevated = 限时所有者权限
managed-elevated-left = 剩余 { $count } { $unit ->
    [minutes] 分钟
    [hours] 小时
   *[days] 天
}
managed-elevated-end = 立即结束
managed-event-elevate-asked = 请求所有者权限
managed-event-elevated = 已获得所有者权限
managed-event-elevate-refused = 已拒绝所有者权限请求
managed-event-elevate-ended = 所有者权限已结束
managed-why-time = 时间已到
managed-why-user = 你已决定
managed-why-pairing = 其配对已结束
managed-why-off = 管理已关闭
managed-why-cancelled = 确认已取消
managed-why-failed = 系统未确认你的身份
managed-reason-protected = 终止开关已开启或状态未知，撤销可能绕过出口节点。
managed-reason-exit_changed = 出口节点可能已更改，旧值可能绕过保护。请保留更改或自行选择设置。
managed-reason-around_changed = 使用旧出口节点时的本地网络、子网或 DNS 可能已更改。请保留更改或自行选择出口节点。
managed-reason-protection_changed = 终止开关设置可能已更改，旧值的保护可能较弱。请保留更改或自行选择设置。
managed-reason-incoming = 以前提供的内容可能阻止了传入连接，现在则可以访问。请保留更改或自行选择提供的内容。
managed-reason-connector = 无法确定此电脑是否仍为原来的应用连接器。请检查提供的地址，然后保留更改。
managed-reason-still_offered = 设备添加的地址仍在提供。请检查后保留更改。
managed-reason-not_asked = 设置既不是旧值也不是设备请求的值，且不知道是谁设置的。请检查后保留更改。
managed-reason-other_id = 无法确定是否仍以同一设备登录。请保留更改或自行选择设置。
managed-reason-not_known = 设备身份尚未知晓。账户连接后将撤销更改。
managed-reason-other_profile = 当前使用的是其他配置。恢复原配置时将撤销更改。
managed-reason-gone = 登录已不存在，无需撤销。
managed-reason-unchecked = 正在写入撤销操作，但无法确认它更改了什么以及对应哪个登录。请检查设置。
managed-reason-whose = 已设置旧值，但不知道是谁设置的。未作任何更改。
managed-reason-whose_ip = 旧出口节点按 IP 选择，无法确定当前 ID 是否为同一节点。请检查。
managed-reason-keep_unknown = 写入撤销操作后无法检查当前值。如仍要结束，请再次选择保留。
managed-reason-keep_value = 当前值不是设备请求的值。请检查下方的值，再次选择保留以保留该值。

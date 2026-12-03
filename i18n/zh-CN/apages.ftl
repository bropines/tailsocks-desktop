# The admin console: what waits, the logs and the services of a tailnet
apages-span = { $count } { $unit ->
    [minutes] 分钟
    [hours] 小时
   *[days] 天
}
apages-read = 读取

apages-attention = 待处理
apages-attention-read = 读取全部
apages-attention-line = 设备、用户和密钥
apages-attention-info = 刷新之前，本页只使用 TailSocks 已读取的列表，对超过 15 分钟的列表则不作判断。密钥和登录会显示从到期前 7 天到到期后 7 天的范围。
apages-not-all = 并非所有内容都已知，因此可能还有更多待处理项。
apages-nothing = 没有需要你处理的事项
apages-parts = 依据的内容
apages-known = 已知

admin-part-devices = 设备
admin-part-users = 用户
admin-part-keys = 密钥
admin-part-credential = 此配置的令牌或密钥
admin-part-server-keys = 服务器的 API 密钥

admin-unsure-missing = 尚未读取
admin-unsure-old = 太旧，无法判断现在有什么待处理
admin-unsure-partial = 此列表缺少部分条目
admin-unsure-failed = 上次无法读取
admin-unsure-approval = 部分条目不知道是否已批准
admin-unsure-routes = 部分设备的路由未知
admin-unsure-server = 此服务器从不提供这些全部信息
admin-unsure-own-key = 不知道此配置使用哪个密钥
admin-unsure-expiry = 服务器没有说明密钥何时到期

admin-wait-device-approval = 设备需要批准
admin-wait-user-approval = 用户需要批准
admin-wait-credential-refused = 服务器拒绝此配置的令牌或密钥。请输入新的
admin-wait-credential-expiry = 此配置的令牌或密钥
admin-wait-server-key-expiry = 服务器的一个 API 密钥
admin-wait-device-expiry = 设备的登录
admin-wait-key-expiry = 一个认证密钥
admin-wait-lock-error = Tailnet Lock 阻止了此设备
admin-wait-copied = 有多台电脑在使用此设备的密钥
admin-wait-routes = 等待批准的路由
admin-wait-update = 有更新的版本

apages-logs = 日志
apages-audit = 更改
apages-flows = 连接
apages-log-period = 时间段
apages-log-read = 读取日志
apages-log-info = TailSocks 只在你点击时才读取日志，并且不会将其保存到磁盘。每次最多显示 1000 条，最新的在前。日志能否读取，取决于 Tailscale 的套餐和令牌的权限。连接日志必须在 tailnet 的设置中开启。地址只显示主机部分，密钥和密码会被隐藏。
apages-log-range = 已读取的范围：从 { $from } 到 { $until }
apages-log-rest = 只读取了该时间段的一部分。
apages-log-older = 更早的条目
apages-log-other = 此日志是用其他筛选条件读取的。
apages-log-actor = 操作者
apages-log-actor-info = 登录名或名称的一部分，或 ID。
apages-log-target = 更改的对象
apages-log-target-info = 名称或 ID 的一部分。
apages-log-event = 事件
apages-log-event-info = 例如 NODE.UPDATE 或 NODE.UPDATE.MACHINE_NAME。
apages-log-time = 时间
apages-log-property = 属性
apages-log-origin = 来源
apages-log-details = 详情
apages-log-changes = 更改了什么
apages-audit-empty = 此时间段内没有更改
apages-flows-empty = 此时间段内没有连接
apages-flows-none = 没有条目，但这并不表示没有流量。
apages-flows-off = Tailscale 的连接日志目前已关闭。条目来自它开启期间。
apages-flows-unknown = TailSocks 无法判断 Tailscale 的连接日志是否已开启。
apages-flow-from = 来源
apages-flow-to = 目标
apages-flow-device = 设备
apages-flow-kind = 路径
apages-flow-protocol = 协议
apages-flow-traffic = 发送和接收

admin-flow-virtual = tailnet 内部
admin-flow-subnet = 子网路由器
admin-flow-exit = 出口节点
admin-flow-physical = 加密数据包

admin-action-login = 已登录
admin-action-logout = 已退出登录
admin-action-create = 已创建
admin-action-update = 已更改
admin-action-delete = 已删除
admin-action-cancel = 已取消
admin-action-revoke = 已撤销
admin-action-approve = 已批准
admin-action-suspend = 已暂停
admin-action-restore = 已恢复
admin-action-enable = 已开启
admin-action-disable = 已关闭
admin-action-accept = 已接受
admin-action-expired = 已过期
admin-action-verify = 已验证
admin-action-invite = 已邀请
admin-action-join = 已加入
admin-action-leave = 已离开
admin-action-resend = 已重新发送

admin-target-tailnet = Tailnet
admin-target-user = 用户
admin-target-group = 群组
admin-target-node = 设备
admin-target-api-key = 密钥
admin-target-invite = 邀请
admin-target-share = 共享的设备
admin-target-billing = 账单
admin-target-admin-console = 管理控制台
admin-target-webhook-endpoint = Webhook
admin-target-failed-request = 失败的请求

admin-actor-user = 用户
admin-actor-node = 设备
admin-actor-oauth-client = OAuth 客户端
admin-actor-automated-worker = 自动
admin-actor-logstream = 日志流
admin-actor-scim = SCIM

admin-origin-admin-console = 管理控制台
admin-origin-config-api = API
admin-origin-control = 控制服务器
admin-origin-identity-provider = 身份提供方
admin-origin-node = 设备
admin-origin-support-request = 支持请求

admin-property-acl = 访问策略
admin-property-acl-tags = 标签
admin-property-address = 地址
admin-property-allowed-ips = 路由
admin-property-auto-approved-routes = 自动批准的路由
admin-property-attributes = 属性
admin-property-dns-config = DNS
admin-property-email = 电子邮件
admin-property-exit-node = 出口节点
admin-property-feature = 功能
admin-property-file-sharing = Taildrop
admin-property-https = HTTPS
admin-property-key-expiry = 密钥到期
admin-property-key-expiry-time = 密钥到期
admin-property-magic-dns = MagicDNS
admin-property-machine-approval-needed = 设备批准
admin-property-machine-auth-needed = 设备批准
admin-property-user-approval-required = 用户批准
admin-property-machine-name = 名称
admin-property-max-key-duration = 密钥有效期
admin-property-network-flow-logging = 连接日志
admin-property-node-share = 共享的设备
admin-property-tailnet-invite = 邀请
admin-property-posture-integration = 设备检查
admin-property-user-role = 角色
admin-property-subscribed-events = Webhook 事件
admin-property-secret = 机密
admin-property-tka = Tailnet Lock

apages-users-all = 全部
apages-ipv4 = IPv4 地址
apages-ipv4-info = 100.64.0.0/10 中没有被其他设备使用的一个地址。Tailscale 自己保留了其中一些。
apages-reset-name = 重置名称
apages-reset-name-info = 设备的名称随后会重新跟随其自身的主机名。
admin-do-device-ipv4 = 更改设备的 IPv4 地址
admin-do-device-reset-name = 重置设备的名称
admin-effect-device-ipv4 = 通往此设备的连接会中断。其他设备只能通过新地址访问它，访问策略中使用旧地址的规则不再适用于它。有些程序可能在一段时间内仍使用旧地址。
admin-effect-device-reset-name = 设备会重新获得由其主机名生成的名称。如果已有其他设备使用该名称，Tailscale 会加上数字。使用旧名称的链接和设置会失效。

apages-services = Services
apages-svc-width = tcp:60000-65535 +99
apages-svc-new = 新建 Service
apages-svc-new-info = Service 在 tailnet 中有自己的名称和地址，可以由一台或多台设备提供。由访问策略决定谁可以访问它。要从这台电脑提供它，请使用其共享 Service 页面。
apages-svc-name = 名称
apages-svc-name-info = 小写字母、数字和 -。"web" 会变成 "svc:web"。
apages-svc-ports = 端口
apages-svc-ports-info = 用逗号分隔，例如 443 或 tcp:8000-8010。使用 do-not-validate 时，设备可以提供任意端口。
apages-svc-tags-info = 用逗号分隔。访问策略中的规则可以使用这些标签。
apages-svc-display = 显示名称
apages-svc-display-info = 最多 64 个字符。可以留空。
apages-svc-comment = 备注
apages-svc-comment-info = 最多 200 个字符。可以留空。
apages-svc-ip = IPv4 地址
apages-svc-ip-info = 留空则由 Tailscale 选择。之后无法在这里更改。
apages-svc-ips = 地址
apages-svc-hosts = 提供该 Service 的设备
apages-svc-no-hosts = 没有设备提供此 Service。
apages-svc-approved = 已批准
apages-svc-approve = 批准
apages-svc-unapprove = 取消批准
apages-svc-rename = Service 的名称
apages-svc-rename-info = 旧名称会对所有人立即失效。
apages-svc-delete = 删除 Service
apages-svc-delete-info = 任何人都将无法再访问它。

admin-do-service-create = 创建 Service
admin-do-service-edit = 更改 Service
admin-do-service-rename = 重命名 Service
admin-do-service-delete = 删除 Service
admin-do-service-approve = 批准设备提供 Service
admin-do-service-unapprove = 取消设备对 Service 的批准

admin-effect-service-create = 该 Service 会在 tailnet 中获得自己的名称和地址。一旦有设备提供它，就由访问策略决定谁可以访问它。
admin-effect-service-edit = 这对提供它的所有设备都有效。如果端口更改，这些设备必须改为提供新的端口。访问策略中使用其标签的规则可能会有不同的效果。
admin-effect-service-rename = 旧名称会对所有人立即失效。提供它的设备，以及访问策略中使用旧名称的规则，也必须随之更改。
admin-effect-service-delete = 其名称和地址会对所有人失效。此操作无法撤销，新建的 Service 可能会得到另一个地址。
admin-effect-service-approve = 此设备随后可以接收所有被允许访问该 Service 的人的流量。
admin-effect-service-unapprove = 此设备将不再收到该 Service 的流量。

admin-warn-any-port = 其设备可以提供任意端口，而不只是列出的端口。
admin-warn-hosts = 已批准或可能已批准的设备：{ $count }
admin-warn-hosts-unsure = 不知道哪些设备提供它。
admin-warn-last-host = 这是它唯一获批准的设备。将没有人能使用该 Service。

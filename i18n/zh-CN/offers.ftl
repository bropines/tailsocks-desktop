# Messages start with "offers-".
offers-title = 供其他设备使用
offers-title-line = 出口节点、子网、标签
offers-approval-hint = 除非规则自动批准，否则网络管理员还必须在控制服务器上批准此项。在此之前没有人能使用它。
offers-approval-unknown = 不知道是否已批准
offers-waiting = 等待管理员
offers-approved = 服务器已批准
offers-tun-hint = TUN 有自己的设置，此项不会更改它们。TUN 开启期间，这些设备的连接与这台电脑上其他程序的连接一样走 TUN 的路径。
offers-shields = 已阻止传入连接
offers-shields-line = 你提供的内容目前无法使用
offers-shields-hint = 在你于设置的“连接”下重新允许传入连接之前，没有人能使用出口节点、子网、应用连接器或 SSH。中继不受此影响。

# The internet and networks
offers-traffic = 互联网和网络
offers-exit = 提供互联网
offers-exit-hint = 这台电脑将成为出口节点。如果网络规则允许，设备可以选择它，然后通过它使用互联网。
offers-exit-used = 此处已选择一个出口节点
offers-routes = 提供的子网
offers-routes-hint = 其他设备可以通过这台电脑访问的网络，例如 192.168.1.0/24, 10.0.0.0/8。用逗号分隔。留空表示不提供。
offers-routes-self-hint = 如果这台电脑在这样的网络中有地址，即使其他端口对 tailnet 关闭，设备也可以通过该地址访问它的程序。
offers-routes-waiting = 尚未批准：{ $networks }
offers-connector = 应用连接器
offers-connector-hint = 设备通过这台电脑访问特定的网站和服务。管理员在网络规则中选择域名。tailscaled 会自行添加它们的地址。Headscale 可能不支持此功能。
offers-connector-off-hint = 关闭后，这台电脑提供的所有单个地址都会被撤回，包括你输入的地址。其他子网保留。
offers-connector-mac = Tailscale 在 macOS 上不正式支持此功能。它可能很慢或不稳定。
offers-connector-learned = 单个地址：{ $count }

# This computer
offers-access = 这台电脑
offers-ssh = Tailscale SSH 服务器
offers-ssh-hint = 他人可以登录这台电脑并使用其命令行，无需密码或 SSH 密钥。由网络的 SSH 规则决定谁可以登录。他们只能以运行 TailSocks 的用户身份登录。
offers-ssh-port-hint = 它占用这台电脑在 tailnet 中各地址的 22 端口，因此无法再访问那里的其他 SSH 服务器。对 tailnet 关闭其他端口并不会关闭它，阻止传入连接才会。
offers-ssh-refused-hint = 如果网络不再允许 SSH，在你关闭该服务器之前，tailscaled 不会更改此账号的任何设置，连出口节点也不会。你随时可以停止该账号。
offers-ssh-on = 其他人可以以 { $user } 的身份登录
offers-ssh-refused = 网络不允许，请关闭它
offers-user-unknown = 运行 TailSocks 的用户
offers-tags = 此设备的标签
offers-tags-hint = 网络规则可以用标签来说明设备能做什么。带标签的设备不属于任何人。用逗号分隔，例如：server, tag:home。管理员必须允许你的用户使用这些标签。
offers-tags-login-hint = 如果规则不允许更改，Tailscale 的服务器会终止登录，你需要重新登录。如果你移除所有标签，它也会这样做。Headscale 可能只在下次登录时才使用新标签。
offers-tags-same = 设备有这些标签
offers-tags-none = 服务器尚未授予
offers-tags-now = 设备现在有：{ $tags }
offers-posture = 上报这台电脑的数据
offers-posture-hint = 控制服务器可以索取这台电脑的序列号及其网络适配器的 MAC 地址。管理员可以在网络规则中使用它们。Tailscale 的设备检查需要此设置，Headscale 可能不支持。

# The relay
offers-relay-title = 其他设备之间的连接
offers-relay = 为其他设备提供中继
offers-relay-hint = 如果两台设备无法直连，它们可以通过这台电脑发送数据。数据是加密的，因此这台电脑无法读取。这会在这台电脑的所有网络中开放一个 UDP 端口。你的防火墙或路由器仍可能阻止它。
offers-relay-rules-hint = 网络规则必须允许设备使用此中继。Headscale 可能不支持。
offers-relay-refused = 控制服务器不允许
offers-relay-addresses = 另外位于 { $addresses }
offers-relay-port = 中继的 UDP 端口
offers-relay-port-hint = 从 0 到 65535。0 表示任意空闲端口，每次都不同。留空则关闭中继。

# The questions
offers-ask-account = 账号：{ $name }
offers-ask-offer = 提供
offers-ask-on = 开启
offers-ask-change = 更改
offers-ask-direct = 它们的连接直接从这台电脑发出，并使用它的地址。它们会绕过你在此选择的出口节点以及它的断网保护。你自己的连接不会改变。
offers-ask-exit = 通过这台电脑提供互联网？
offers-ask-exit-text = 批准后，此账号 tailnet 中的设备可以在网络规则允许时通过这台电脑使用互联网。网站会看到这台电脑的地址。只有当你同时把它的本地网络作为子网提供时，才能访问这些本地网络。
offers-ask-routes = 提供这些子网？
offers-ask-routes-text = 新增：{ $value }。批准后，此账号 tailnet 中的设备可以在网络规则允许时通过这台电脑访问那里的一切。如果这台电脑在那里有地址，这也包括它自己的程序，即使其他端口对 tailnet 关闭。
offers-ask-connector = 开启应用连接器？
offers-ask-connector-text = 此账号 tailnet 中的设备可以在网络规则允许时通过这台电脑访问管理员选择的域名。tailscaled 会自行提供它们的地址，管理员可以随时更改域名。这些服务会看到这台电脑的地址。关闭连接器时，所有单个地址都会被撤回，包括你输入的地址。
offers-ask-ssh = 允许他人通过 SSH 登录？
offers-ask-ssh-text = SSH 规则允许的此账号 tailnet 中的任何人都可以以 { $value } 的身份登录，无需密码或密钥。他们可以做该用户能做的事：读取和更改其文件（包括 TailSocks 的密钥和密码）、运行程序并使用其网络。管理员可以随时更改这些规则。阻止传入连接期间，没有人能登录。该服务器占用 tailnet 中的 22 端口，即使其他端口已关闭。
offers-ask-tags = 更改标签？
offers-ask-tags-text = 标签：{ $value }。带标签的设备不属于任何人，因此适用其他规则：例如，谁可以连接它，以及它能访问什么。如果规则不允许此更改，服务器可能会终止登录。此后经由 tailnet 的连接会中断，直到你重新登录。之后程序可能会直接连接，除非带断网保护的出口节点保护着它们。
offers-ask-no-tags-text = 所有标签都会被移除。Tailscale 的服务器随后会终止登录，经由 tailnet 的连接会中断，直到你重新登录。之后程序可能会直接连接，除非带断网保护的出口节点保护着它们。
offers-ask-posture = 上报这台电脑的数据？
offers-ask-posture-text = 此账号的控制服务器随后可以索取这台电脑的序列号及其网络适配器的 MAC 地址。它们保持不变，并可识别这台电脑。你可以关闭此项，但服务器可能会保留已有的数据。
offers-ask-relay = 开启中继？
offers-ask-relay-text = UDP 端口 { $value } 会在这台电脑的所有网络中开放，如果能从互联网访问，也包括互联网。0 表示任意空闲端口。此账号 tailnet 的规则所允许的设备可以通过它互相发送加密数据，这会占用你的带宽。它们会得知这台电脑的地址。为了找到这些地址，tailscaled 会绕过出口节点，直接询问网络的中继服务器。

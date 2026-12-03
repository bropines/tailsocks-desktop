# Messages start with "tv-". They are about sending a login key to a TV.
tv-title = 在电视上登录
tv-line = 用电视屏幕上的代码发送登录密钥
tv-line-runs = 正在发送密钥，或电视正在等待决定
tv-info = Android TV 上的 TailSocks 会显示用于登录的二维码。这台电脑会像手机一样，向它发送加密的登录密钥。在有人于电视上确认之前，电视上不会有任何变化。在发送任何内容之前，你会确切看到将发生什么。

# The code
tv-code = 代码
tv-code-info = 二维码包含的就是这段文字。你也可以输入或粘贴。有效期 10 分钟。只使用你自己电视屏幕上的代码：谁生成了代码，谁就会得到密钥。
tv-check = 检查代码
tv-check-do = 检查
tv-code-other = 这不是电视登录代码
tv-code-newer = 此代码来自更新版本的 TailSocks。请更新这台电脑上的 TailSocks
tv-code-damaged = 代码已损坏，或没有指向本地网络。请重新读取

# Where it leads
tv-found = 电视
tv-id = 会话名称
tv-id-info = 电视会在代码旁显示相同的名称。如果那里的不一样，说明这不是你电视的代码，请不要发送任何内容。
tv-lan = 在本地网络中
tv-way = 发送方式
tv-way-info = 这台电脑首先尝试本地网络。如果电视在那里没有应答，就使用中继。“仅本地网络”则从不使用中继。
tv-way-both = 网络、中继
tv-way-lan = 仅网络
tv-relay = 中继
tv-relay-info = 代码里只有中继的编号。中继列表在 tailcat.dev。如果查询中继，该网站会得知你的 IP 地址。网站和中继可能通过系统代理访问，但绝不会通过账号的代理，也不会绕过你对问题的回答。任何中继都无法读取密钥。TUN 开启时无法使用中继。
tv-relay-number = 编号 { $number }。要知道它的名称，需要询问 tailcat.dev
tv-relay-lookup = 查询
tv-looking-up = 正在向 tailcat.dev 询问中继…

# The key
tv-key-group = 密钥
tv-key = 登录密钥
tv-key-info = 请使用你网络中的认证密钥，或 Headscale 的预授权密钥。有效期一天的一次性密钥最安全。你可以在“账号”、“管理控制台”、“密钥”中创建。密钥绝不会被显示或保存。发送之后，输入框会清空，再次尝试时需要重新输入密钥。TailSocks 无法吊销该密钥。
tv-key-empty = 一次性密钥最安全
tv-key-known = 已输入登录密钥
tv-key-other = 未知的密钥类型。将按原样发送
tv-key-api = 这是 API 令牌。电视需要的是认证密钥
tv-key-bad = 密钥只包含拉丁字母、数字和符号，不含空格
tv-key-long = 作为密钥太长了
tv-server = 控制服务器
tv-server-line = 留空则使用电视自己的服务器
tv-server-info = 仅用于来自你自己服务器（例如 Headscale）的密钥。电视会在有人确认之前显示该地址。这台电脑不会连接它。
tv-server-bad = 地址的格式如下：https://example.com

# Sending
tv-send = 发送密钥
tv-send-line = 会先有一个确认
tv-send-incomplete = 请输入密钥，并检查服务器
tv-send-relay-first = 请先查询中继，或选择“仅网络”
tv-send-do = 发送…
tv-ask = 把密钥发送到电视 { $id } 吗？
tv-ask-yes = 发送密钥
tv-plan-receiver = 密钥会交给生成此代码的人。TailSocks 无法检查它出现在谁的屏幕上。只有当你的电视显示相同的会话名称 { $id } 时才发送。
tv-plan-lan = 在本地网络中：不经任何代理，直接发送到 { $addresses }。
tv-plan-relay = 经由中继，可来自任何网络：{ $relays }。
tv-plan-relay-after = 如果那里没有应答，则经由中继：{ $relays }。
tv-plan-sees = 中继以及生成代码的人会得知这台电脑的 IP 地址。中继无法读取密钥。电视和这台电脑也可能直接互相连接。
tv-plan-insecure = TLS 不会检查此中继的身份。密钥仍然是加密的。
tv-plan-proxy = 中继可能通过系统代理访问：{ $proxy }。直连则从不使用它。
tv-plan-no-proxy = 这台电脑的环境中没有为中继设置代理。在 Windows 上，仍可能使用系统的自动代理设置。
tv-plan-outside = 此连接会绕过所有账号的代理和断网保护，即使出口节点受到保护也一样。
tv-plan-protected = 以下账号的断网保护已开启，或可能已开启：{ $names }。它不保护此连接。
tv-plan-key-tailscale = 认证密钥：它以创建时选定的权限向你的网络添加设备。如果可重复使用，得到它的人在它过期之前可以添加更多设备。TailSocks 不知道它的设置。
tv-plan-key-client = OAuth 客户端密钥：它能做的远不止添加设备，而且往往不会过期。得到它的人可以使用它的全部权限。一次性认证密钥要安全得多。
tv-plan-key-headscale = Headscale 密钥：它向你的网络添加设备。如果可重复使用，得到它的人在它过期之前可以添加更多设备。TailSocks 不知道它的设置。
tv-plan-key-other = 未知的密钥类型：TailSocks 无法判断它允许什么。得到它的人可以做它允许的一切。
tv-plan-server = 电视也会得到控制服务器：{ $server }。
tv-plan-no-server = 电视保留自己的控制服务器。
tv-plan-name = 在电视上，这台电脑名为 { $name }。
tv-plan-once = 密钥只发送一次。需要有人在 3 分钟内于电视上确认。电视收到后，你无法在这里撤回。
tv-sending = 正在发送密钥…
tv-sending-lan = 正在本地网络中发送密钥…
tv-sending-relay = 正在经由中继发送密钥。这可能需要半分钟…
tv-stop = 停止
tv-offline = 与后台程序的连接已断开。目前不知道后续如何。请查看电视

# The digits
tv-compare = 请将数字与电视上的数字比对，并在电视上确认
tv-compare-never = 如果电视显示的是其他数字，说明它拿到的是别人的密钥。请在电视上拒绝。
tv-awaiting = 正在等待电视上的决定…
tv-over-lan = 已发送到 { $address }
tv-over-relay = 已经由中继发送
tv-stop-waiting = 停止等待

# How it ended
tv-accepted = 电视已接受
tv-refused = 电视没有接受密钥
tv-not-sent = 密钥未发送
tv-unknown = 不知道密钥是否被接受
tv-unknown-do = 电视可能已经拿到了密钥。如果它的屏幕询问某个密钥，请在那里拒绝。
tv-unknown-revoke = 如果不确定，请在你网络的管理控制台中吊销该密钥。
tv-changed = 你确认之后断网保护发生了变化，因此 TailSocks 停止了发送。
tv-again = 发送另一个密钥
tv-end-confirmed = 电视已拿到密钥并正在登录。是否成功，请在电视上查看。
tv-end-rejected = 有人在电视上拒绝了该密钥。
tv-end-expired = 没有人及时在电视上确认，因此电视已删除该密钥。
tv-end-cancelled = 电视在有人决定之前结束了登录，并已删除该密钥。
tv-end-lost = 电视收到了密钥，但连接在它做出决定之前就结束了。
tv-end-taken = 电视已经从另一台设备拿到了密钥。如果不是你的，请在电视上拒绝。
tv-end-unsupported = 电视无法使用此密钥。请更新两台设备上的 TailSocks。
tv-end-closed = 此代码已失效：已被使用、已过期或已关闭。请在电视上显示新的代码。
tv-end-unreachable = 电视没有应答。请检查它的代码是否仍在屏幕上，以及两台设备是否都已连接。
tv-end-wrong-network = 这台电脑不在电视所处的任何网络中。
tv-end-relay-unavailable = 在本地网络中没有连上电视，且无法使用中继。
tv-end-no-answer = 加密的密钥已发送，或已开始发送，但没有收到有效应答。
tv-end-invalid-payload = 无法为此代码加密该密钥。请在电视上显示新的代码。
tv-end-stopped = 在发送任何内容之前，你或 TailSocks 已将其停止。

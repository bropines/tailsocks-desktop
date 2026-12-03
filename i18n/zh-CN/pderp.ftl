# Messages start with "pderp-". They are about the DERP relay regions in the access policy.
pderp-intro = DERP 中继为无法直连的设备转发流量，并帮助它们找到直连路径。
pderp-cut-off = 使用被排除区域的设备会切换到其他区域。如果它们无法连接任何其他区域，可能会断开连接。
pderp-account = Tailscale 的区域和主区域来自“{ $name }”。
pderp-account-sees = 此账号只能看到部分设备。未下载也未测量任何内容。
pderp-tailscale = Tailscale 的区域
pderp-excluded-list = 文本中已排除
pderp-own = 文本中的区域
pderp-region = 区域 { $id }
pderp-used = 使用中
pderp-excluded = 已排除
pderp-last = 已知的最后一个，因此无法在此排除
pderp-unknown = 未知
pderp-not-listed = 名称未知
pderp-no-servers = 不知道它有哪些服务器
pderp-odd = 这是别的东西，不是区域
pderp-servers = 服务器：{ $count }
pderp-homes = 可见设备的主区域：{ $count }
pderp-exclude = 排除
pderp-yes = 在我的文本中排除
pderp-include = 重新使用
pderp-show = 在文本中显示映射
pderp-omit = OmitDefaultRegions 已开启，因此只使用文本中的区域，不使用 Tailscale 的任何区域。
pderp-none = 没有已知区域拥有服务器。无法直连的设备之间无法互相访问。

pderp-why-headscale = Headscale 使用其自身配置中的区域，而不是此映射。这里只显示文本中所写的内容。
pderp-why-account = 不知道 Tailscale 的区域：这需要这台电脑上有一个已连接到此 tailnet 的账号。你只能重新使用已排除的区域。
pderp-why-devices = 不知道 Tailscale 的区域，因为无法读取这台电脑的设备。你只能重新使用已排除的区域。
pderp-why-version = 不知道哪些区域属于 Tailscale。请刷新策略。在此之前，你只能重新使用已排除的区域。

pderp-lock-spelling = 该部分应拼写为“derpMap”。在此之前，你只能以文本方式更改它。
pderp-lock-shape = 映射中有意料之外的值。在更正之前，你只能以文本方式更改它。
pderp-lock-twice = 映射中某项出现了两次，因此不清楚哪一个生效。在此之前，你只能以文本方式更改它。
pderp-lock-unclear = 另一个部分重复出现或拼写有误。请先在文本中更正。

pderp-ask = 排除 { $name }？
pderp-ask-homes = 这是可见设备的主区域：{ $count }。它们会切换到其他区域。
pderp-ask-more = 以及更多：{ $count }
pderp-ask-own = 只剩下文本中的区域。如果它们失效，无法直连的设备将无法互相访问。
pderp-ask-others = 此账号看不到的其他设备也可能使用此区域。
pderp-ask-text = 这只会更改你的文本。保存之前还会有单独的询问。

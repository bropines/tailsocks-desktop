# Messages start with "pserver-". They are about what the server says about this computer's access, before and after a policy is saved.
pserver-title = 服务器对这台电脑的说法
pserver-info = 当前的整个策略也会一并发送，以比较双方各允许什么。
pserver-info-who = 如果这台电脑在 tailnet 中，还会发送其用户的登录名，以及它的地址和端口 22、443。
pserver-info-headscale = Headscale 无法说明谁能访问这台电脑。不会询问它，因此这一项保持未知。
pserver-not-asked = 没有向服务器询问谁能访问这台电脑，因此这一项未知。
pserver-not = 这只是服务器对这台电脑的应答。其他设备、其他传入端口和 Tailscale SSH 未被检查。

pserver-before-lost = 据服务器所说，现在允许的某些内容将会失去
pserver-before-unknown = 不知道是否会失去某些内容
pserver-before-wider = 据服务器所说，允许的内容将比现在更多
pserver-before-same = 服务器对这些问题的答案没有变化
pserver-before-absent = 这台电脑不在此 tailnet 中，因此没有可询问的内容

pserver-ask-user = { $name } 可以访问什么
pserver-ask-port = 谁可以访问 { $name }
pserver-nobody = 这台电脑
pserver-is-lost = 会失去某些内容
pserver-is-unknown = 未知
pserver-is-wider = 更多
pserver-is-same = 没有差别
pserver-rewritten = 规则的写法不同，但含义相同。

pserver-lost = 将会失去：{ $what }
pserver-gained = 将会新增：{ $what }
pserver-less = 应有但没有：{ $what }
pserver-extra = 不应有但有：{ $what }
pserver-device = { $name }，端口 { $ports }
pserver-device-both = { $name }，端口 { $ports }（端口 { $both } 没有差别）
pserver-wildcard = “*”，端口 { $ports }。这也涵盖路由器后面的网络和互联网。
pserver-word = { $word }（TailSocks 不知道这些是哪些设备）
pserver-more = 另有未列出的条目：{ $count }

pserver-why-devices = 无法读取全部设备，因此不知道哪一台是这台电脑
pserver-why-account = 不知道此账号是哪台设备
pserver-why-unsupported = Headscale 无法回答这个问题。没有为此发送任何内容。
pserver-why-way = 不知道这些问题会如何到达服务器。没有为它们发送任何内容。
pserver-why-limit = 问题太多。有这么多没有询问
pserver-why-version = 服务器现在有另一份策略，因此没有询问
pserver-why-changed = 这台电脑或到服务器的路径已变化或未知，因此没有询问服务器
pserver-why-no-save = 没有可比较的内容：该次保存已不再记得，或已检查过
pserver-why-before = 保存前有些答案未知，因此没有可与之比较的内容

pserver-after-title = 保存后的检查
pserver-after-info = 策略已保存。此检查不会再次保存任何内容，也不会撤销任何内容。
pserver-asking = 正在向服务器询问这台电脑…
pserver-after-lost = 据服务器所说，本应允许的某些内容未被允许
pserver-after-unknown = 不知道访问是否符合预期
pserver-after-wider = 据服务器所说，允许的内容比预期更多
pserver-after-same = 服务器对这些问题的答案符合预期
pserver-after-absent = 这台电脑不在此 tailnet 中，因此没有可询问的内容
pserver-outdated = 自此次检查以来有内容发生了变化，因此其结果不再适用。不知道访问是否符合预期。

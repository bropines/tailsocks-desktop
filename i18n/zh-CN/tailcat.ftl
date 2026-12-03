# Messages start with "tailcat-". Ports are text, so that no language writes
# them like an amount.
tailcat-title = TailCat
tailcat-about = TailCat 无需账号即可连接两台电脑。客户端把 TailCat 服务器的端口在这里提供出来，或通过 SOCKS5 代理经由它上网。服务器的地址是机密：如果服务器允许任何人接入，拿到地址的人都可以使用它，直到服务器换了新地址。这些流量不经过任何账号、出口节点和断网保护。中继可能会使用系统代理，但直连绝不使用。不支持 UDP，并且 TailCat 不会与 TUN 同时启动。
tailcat-row = 已开启：{ $on } / { $count }
tailcat-row-none = 没有隧道
tailcat-tunnels = 隧道
tailcat-none = 还没有隧道
tailcat-none-line = 在另一台电脑上启动 TailCat 服务器，然后在这里添加它的地址。
tailcat-add = 添加隧道
tailcat-gone = 此隧道已不存在。
tailcat-unknown = 后台程序太旧，不支持 TailCat。

# The state
tailcat-state = 状态
tailcat-state-offline = 目前未知
tailcat-state-stopped = 已停止
tailcat-state-starting = 正在连接…
tailcat-state-silent = 运行中，但不报告状态
tailcat-state-connected = 已连接
tailcat-state-direct = 直连，{ $ms } ms
tailcat-state-relay = 经中继连接，{ $ms } ms
tailcat-state-no-answer = 无响应。服务器可能已关闭，或不认识此密钥
tailcat-state-waiting = 已结束，正在重新启动
tailcat-state-ask = 未运行，等待你的答复
tailcat-state-failed = 失败
tailcat-state-other = 未知状态：{ $state }
tailcat-start = 启动…
tailcat-stop = 停止
tailcat-give-up = 以后也不要启动它
tailcat-give-up-line = 它仍处于开启状态
tailcat-stop-first = 请先停止它

# One tunnel
tailcat-here = 在这台电脑上
tailcat-to = 到服务器上的 { $to }
tailcat-socks = SOCKS5 代理
tailcat-socks-info = 这会复制带用户名和密码的代理地址。主机为“server.tailcat”即服务器本身。其他地址需要服务器是出口节点。这台电脑会在隧道之外解析它们的域名。不支持 UDP。
tailcat-server = 服务器
tailcat-address = 服务器地址
tailcat-address-info = 地址以“tc”开头。它是机密，因此绝不会显示。TailSocks 把它保存在只有你能读取的文件中。
tailcat-key = 此客户端的密钥
tailcat-key-info = 请把此公钥添加到服务器的允许客户端列表中。这样，其他拿到该地址的人就无法连接。每条隧道有自己的密钥。
tailcat-relay = 中继
tailcat-relay-forget = 忘记
tailcat-change = 设置
tailcat-change-do = 更改…
tailcat-remove = 移除隧道
tailcat-remove-do = 移除…

# The form
tailcat-form-title = 隧道
tailcat-form-name = 名称
tailcat-form-keep = 留空则保留旧值
tailcat-form-forwards = 端口
tailcat-form-forwards-info = “8080”会把服务器的 8080 端口在这里作为 127.0.0.1:8080 提供出来。“18080:80”使用这里的 18080 端口对应其 80 端口。“3001:192.168.1.5:3001”需要服务器是出口节点。多个端口用逗号分隔。这台电脑上的每个程序和每个用户都可以不用密码使用这些端口。它们不会自行更改，并且对你 tailnet 中的设备是关闭的。
tailcat-form-socks = SOCKS5 端口
tailcat-form-socks-info = 可选。127.0.0.1 上经由服务器的代理。TailSocks 始终会为它设置用户名和密码。
tailcat-form-port = SOCKS5 端口是 1 到 65535 之间的数字
tailcat-form-no-name = 请输入名称
tailcat-form-no-address = 请输入服务器的地址
tailcat-form-no-ports = 请输入端口或 SOCKS5 端口
tailcat-form-save-title = 保存不会启动它
tailcat-form-save = 保存

# Questions
tailcat-ask-start = 启动“{ $name }”？
tailcat-start-yes = 启动
tailcat-plan-forward = 这台电脑上的 { $from } 将指向服务器上的 { $to }。
tailcat-plan-users = 这台电脑上的每个程序和每个用户都可以不用密码使用这些端口。
tailcat-plan-socks = SOCKS5 代理 { $address } 将通向服务器。如果它是出口节点，该代理也能访问其后的一切。它需要密码。这台电脑会在隧道之外解析网站的域名。
tailcat-plan-outside = 这些流量不经过任何账号、出口节点和断网保护。
tailcat-plan-protected = 这些账号的断网保护已开启，或不知道是否开启：{ $names }。它不会保护此隧道。
tailcat-plan-site = 尚不知道中继。TailSocks 会先向 https://{ $site } 询问。该网站会看到这台电脑的真实地址。之后就知道中继了。
tailcat-plan-relay = 中继：{ $relays }
tailcat-plan-sees = 中继会看到这台电脑的真实地址并可以传输流量，但无法读取其内容。直连时，另一台电脑也会看到真实地址。
tailcat-plan-insecure = TLS 不会检查此中继是谁，因此途中的人可以冒充它。只有在中继是你自己的时才使用。
tailcat-plan-proxy = 系统代理 { $proxy } 可能用于中继及其查询，但绝不用于直连。
tailcat-ask-remove = 移除此隧道？
tailcat-ask-remove-text = 它的地址、密钥和密码会从这台电脑上删除。此操作无法撤销。
tailcat-remove-yes = 移除

# A server
tailcat-form-kind = 这台电脑是
tailcat-form-client = 客户端
tailcat-form-server = 服务器
tailcat-form-targets = 要共享的端口
tailcat-form-targets-info = 客户端只能访问这台电脑上 127.0.0.1 的这些 TCP 端口，例如“22, 8080”。TailSocks 的代理和隧道不能共享：否则客户端会进入你的网络，也会经过你的出口节点。
tailcat-form-no-targets = 请至少输入一个端口
tailcat-form-access = 谁可以连接
tailcat-form-access-info = 使用已列出的密钥时，仅有地址是不够的。列表为空表示无人可连，此时服务器不会启动。
tailcat-form-listed = 已列出的密钥
tailcat-form-anyone = 任何人
tailcat-form-keys = 客户端的密钥
tailcat-form-keys-info = 公钥以“nodekey:”开头。TailSocks 在每个客户端隧道的页面上显示其公钥。多个密钥用逗号分隔。
tailcat-for-clients = 给客户端
tailcat-targets = 共享的端口
tailcat-who = 谁可以连接
tailcat-who-listed = 只有持有已列出密钥的客户端。密钥：{ $count }
tailcat-who-anyone = 任何拥有该地址的人
tailcat-own-address = 给客户端的地址
tailcat-own-address-info = 地址是机密，因此绝不会显示。只把它交给应当连接的人。它会一直有效，直到你创建另一个。
tailcat-no-address = 还没有地址
tailcat-new-address = 另一个地址
tailcat-create = 创建…
tailcat-create-yes = 创建地址
tailcat-state-no-client = 运行中，目前没有连接
tailcat-state-serving = 运行中，打开的连接：{ $count }
tailcat-plan-targets = 互联网上的其他电脑将能访问这台电脑的这些端口，除此之外别无他物：{ $targets }
tailcat-ask-create = 创建地址？
tailcat-ask-create-site = TailSocks 会向 https://tailcat.dev 询问其中继，然后询问每个中继的响应时间。它们都会看到这台电脑的真实地址。最快的一个将成为此服务器的中继。其中一部分可能会使用系统代理。
tailcat-ask-create-old = 如果服务器已有地址，它将失效，持有已列出密钥的客户端也一样。在你启动服务器之前不会共享任何内容。
tailcat-ask-anyone = 允许任何拥有该地址的人连接？
tailcat-ask-anyone-text = 每个拿到该地址的人都可以使用这台电脑的这些端口：{ $ports }。其中包括被他人转交了地址的人。该地址会一直有效，直到你创建另一个。
tailcat-anyone-yes = 允许任何人连接

# On the other pages
tailcat-waits = TailCat：“{ $name }”等待你的答复
tailcat-waits-text = 此隧道未运行。自你允许后它有些变化：断网保护或其中继。请查看现在启动会发生什么。
tailcat-waits-show = 打开隧道
tailcat-to-udp = UDP，到服务器上的 { $to }
tailcat-form-udp-forwards = UDP 端口
tailcat-form-udp-forwards-info = 可选。写法与上面的端口相同，但用于 UDP，例如 DNS 用“5353:53”。UDP 端口可以与 TCP 端口同号。这里看不到服务器是否共享它：如果没有共享，就不会有任何回应。
tailcat-plan-forward-udp = UDP：本机的 { $from } 将通向服务器上的 { $to }。
tailcat-form-udp-targets = 要共享的 UDP 端口
tailcat-form-udp-targets-info = 可选。本机 127.0.0.1 的 UDP 端口，例如“53, 51820”。规则与 TCP 端口相同。
tailcat-udp-targets = 已共享的 UDP 端口
tailcat-plan-udp-targets = 互联网上的其他计算机将能访问本机的这些 UDP 端口：{ $targets }

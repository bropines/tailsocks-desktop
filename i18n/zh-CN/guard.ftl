# Messages start with "guard-". They are about the kill switch beside an exit node that is gone.

guard-title = 直接连接
guard-line = 已允许：出口节点不可用
guard-info = 所选出口节点不可用且断网开关已关闭，因此使用此账号代理的程序可能会直接连接。开启断网开关后，它们会被拒绝，直到出口节点重新可用。
guard-turn-on = 开启断网开关
guard-question = 开启 { $name } 的断网开关？
guard-confirm = 开启
guard-blocks = 没有经过出口节点的路由期间，通过此账号代理的连接和名称查询会被拒绝，直到它恢复或你选择另一个出口节点。
guard-direct = 直接连接，直到它恢复
guard-direct-line = 现在不选择任何出口节点，它恢复后会再次选择同一个出口节点
guard-direct-info = 使用此账号代理的程序随后会直接连接，并显示这台电脑的地址。出口节点恢复后，TailSocks 会自行再次选择同一个出口节点。你自己选择出口节点或停止账号，会结束等待。仅在断网开关关闭时可用。
guard-direct-go = 直接连接
guard-waiting = 直接连接，直到 { $name } 恢复
guard-waiting-line = 直接连接：等待出口节点
guard-waiting-auto = 自动直接连接：等待出口节点
guard-waiting-ending = 正在重新选择出口节点
guard-waiting-info = 没有选择出口节点，因此使用此账号代理的程序会直接连接。该出口节点一恢复，TailSocks 就会自行再次选择它；如果你开启断网开关或停止账号，则会立即选择。
guard-return = 立即重新选择

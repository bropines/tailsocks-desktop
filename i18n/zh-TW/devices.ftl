# Messages start with "devices-".

# The account of both screens
devices-unknown = 尚不知道有哪些帳號。
devices-outdated = 這是最後已知的狀態，可能已過時。
devices-open-accounts = 開啟帳號
devices-account-stopped = 帳號「{ $name }」已關閉。開啟它即可查看它的裝置。
devices-account-waiting = 帳號「{ $name }」未在執行。它會被再次啟動。
devices-account-failed = 無法啟動帳號「{ $name }」。
devices-account-connecting = 帳號「{ $name }」正在連線…
devices-account-loading = 正在載入「{ $name }」的裝置…
devices-account-login = 帳號「{ $name }」尚未登入。
devices-account-approval = 此裝置必須由「{ $name }」的 tailnet 管理員核准。
devices-account-off = 帳號「{ $name }」已中斷連線。連線後即可查看它的裝置。
devices-account-other = 帳號「{ $name }」未連線。它的狀態是 { $state }。

# Both lists
devices-search = 依名稱、位址或系統搜尋
devices-online = 在線
devices-offline = 離線
devices-state-unknown = 未知
devices-was-online = 曾在線
devices-was-offline = 曾離線
devices-not-found = 找不到任何結果
devices-clear = 清除搜尋
devices-elsewhere = 其他篩選中：{ $count }
devices-show-elsewhere = 顯示
devices-filter = 篩選
devices-more = 更多
devices-search-short = 搜尋
devices-choose = 選擇一部裝置
devices-kind-all = 全部
devices-kind-online = 在線
devices-kind-mine = 我的
devices-kind-shared = 已分享
devices-kind-tagged = 有標籤
devices-kind-mullvad = Mullvad
devices-kind-own = 自己的

# Devices
devices-this = 本裝置
devices-expired = 金鑰已過期
devices-sort-state = 在線優先
devices-sort-name = 依名稱
devices-empty = 看不到其他裝置
devices-copy = 複製
devices-copy-name = 名稱
devices-copy-full-name = 完整名稱
devices-copy-ipv4 = IPv4 位址
devices-copy-ipv6 = IPv6 位址
devices-copy-ssh = SSH 指令
devices-ssh-nc = 經由此帳號的代理連線，需要 nc（在 Linux 上為其 OpenBSD 版本）。
devices-ssh-windows = 只有在 ssh 已設定為使用此帳號的代理時才有效：SOCKS5 { $proxy }。

# The page of one device. A reason is the end of the sentences that use it.
devices-of-account = 帳號「{ $name }」
devices-send = 傳送檔案…
devices-send-not = 無法傳送檔案給它：{ $reason }
devices-use-as-exit = 用作出口節點
devices-use-as-exit-not = 無法用作出口節點：{ $reason }
devices-exit-this = 已選為出口節點
devices-open-exit-nodes = 開啟出口節點
devices-reason-not-current = TailSocks 的背景程式沒有回應
devices-reason-offline = 它已離線
devices-reason-busy = 此帳號的出口節點正在變更中
devices-reason-no-id = 它沒有 ID

# Exit nodes. What begins with "devices-kill-" is the short line for the
# message of the settings with the same end.
devices-kill = 終止開關
devices-kill-dns = DNS
devices-kill-off = 關閉：流量可能繞過出口節點
devices-kill-not-running = 未執行：目前不保護任何東西
devices-kill-unknown = 不知道目前是否有效
devices-kill-no-exit = 已開啟，但沒有出口節點：流量可能直接送出
devices-kill-ready = 已開啟，未回報任何封鎖
devices-kill-blocking = 封鎖連線：沒有經由出口節點的路由
devices-kill-direct-dns = 剛才直接查詢了名稱
devices-exit-now = 出口節點
devices-exit-no-kill = 終止開關已關閉。若出口節點無法運作，經由此帳號代理的連線可能會直接送出。
devices-exit-last = 最後已知的選擇：{ $name }
devices-exit-was = 最後已知的選擇
devices-exit-proxy = 在代理模式下，出口節點只適用於使用此帳號代理的程式。
devices-exit-none = 無出口節點
devices-exit-selected = 已選擇：{ $name }
devices-exit-selected-none = 未選擇出口節點
devices-exit-switching = 正在切換到 { $name }…
devices-exit-turning-off = 正在關閉出口節點…
devices-exit-failed = 無法切換到 { $name }：{ $reason }
devices-exit-none-failed = 無法關閉出口節點：{ $reason }
devices-exit-not-reported = TailSocks 已接受變更，但仍是另一個選擇在生效。
devices-exit-close = 關閉
devices-exit-unavailable = 所選的出口節點無法使用
devices-exit-offline = { $name } 已離線。
devices-exit-not-offered = { $name } 沒有提供出口節點。
devices-exit-missing = 此帳號看不到 ID 為 { $name } 的裝置。
devices-exit-choose = 請在下方選擇另一個，或將它關閉。
devices-exit-empty = 沒有裝置提供出口節點
devices-exit-empty-why = 必須有裝置提供，而且管理員必須允許。

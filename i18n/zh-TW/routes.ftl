# Messages start with "routes-".
routes-title = 檢查路由
routes-line = 流量和 DNS 實際去向
routes-hint = 透過執行系統內建的唯讀工具，查看系統自己回報的路由、DNS 和代理。不會變更或傳送任何內容，也不需要特殊權限。讀取不到的內容會顯示為「未知」，而不會顯示為正常。
routes-copy = 複製為文字
routes-copy-hint = 將以上所有內容複製為文字，用於報告。公開位址和名稱等私人資料會被隱藏。分享前請先閱讀。
routes-copy-button = 複製

routes-verdicts = 摘要
routes-verdict-hint = 根據下方的事實得出。
routes-v-all-tun = 所有流量都經過 Tailscale 介面（{ $subject }）
routes-v-part-tun = 只有一部分流量經過 Tailscale 介面（{ $subject }）
routes-v-tailnet-only = 只有 tailnet 位址經過 Tailscale（{ $subject }）
routes-v-proxy-only = 只有使用代理的應用程式經過 Tailscale
routes-v-other-vpn = 另一個 VPN 佔用了預設路由（{ $subject }）
routes-v-no-route = 這台電腦沒有通往網際網路的路由
routes-v-routes-unknown = 不知道流量去向
routes-v-dns-leak = 所有流量都經過 Tailscale 時，DNS 仍可能洩漏到 { $subject }
routes-v-dns-tailnet = 所有 DNS 伺服器都經由 Tailscale 存取
routes-v-dns-system = DNS 送往網路提供的伺服器（{ $subject }）
routes-v-dns-unknown = 不知道 DNS 去向
routes-v-new = 未知：{ $code }

routes-ways = 路由
routes-ways-hint = 每個位址使用的介面和閘道由系統依照自己的路由表和規則選擇。不會向這些位址傳送任何內容。「Tailscale」表示該介面有 Tailscale 位址。「像另一個 VPN」表示它連接兩個端點，或名稱像 VPN 的介面。偽裝成乙太網路的 VPN 無法辨識。
routes-default = 預設路由，{ $family }
routes-public = 網際網路，{ $family }
routes-range = tailnet 位址 { $range }
routes-peer = tailnet 中的裝置 { $address }
routes-magicdns = MagicDNS 100.100.100.100
routes-resolver = DNS 伺服器 { $address }
routes-none = 沒有路由
routes-via = 經由 { $gateway }
routes-mark-tailscale = Tailscale
routes-mark-vpn = 像另一個 VPN
routes-mark-scoped = 僅限指定介面的應用程式

routes-dns = DNS
routes-dns-hint = 系統查詢名稱所用的伺服器，依系統的順序排列。系統可能同時查詢多個，應用程式也可能使用自己的 DNS。
routes-dns-all = 所有名稱的伺服器
routes-resolver-n = 伺服器 { $n }
routes-magic = MagicDNS
routes-magic-hint = 100.100.100.100 是否在系統的伺服器之中。
routes-magic-default = 用於所有名稱
routes-magic-split = 僅用於部分名稱
routes-magic-no = 未使用
routes-search = 搜尋網域
routes-rules = 個別網域的 DNS
routes-rules-hint = 分流 DNS 或 NRPT 規則：該網域下的名稱送往這些伺服器。

routes-proxy = 代理
routes-proxy-hint = 系統或本程式環境指定的代理。應用程式是否使用由應用程式決定。密碼已隱藏。
routes-proxy-none = 未設定代理
routes-rule = 路由表規則
routes-rule-hint = 用於選擇路由表的 Linux 規則，例如 wg-quick 加入的。三條標準規則不顯示。

routes-read = 資訊來源
routes-read-title = 系統工具
routes-read-ok = 全部 { $count } 項都已讀取
routes-read-bad = 有 { $count } 項來源讀取失敗
routes-read-hint = 讀取失敗的部分會讓上方的事實不完整。

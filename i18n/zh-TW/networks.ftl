# Messages start with "networks-", and the title is "networks".

networks = 繞過 Kill Switch 的網路
networks-hint = 啟用 Kill Switch 時，NetBird 等其他 VPN 和區域網路可能無法透過此帳號的代理連線。與你在這裡允許的網路的連線會直接進行，繞過出口節點，即使出口節點正常運作也一樣。預設不會允許任何網路。
networks-off-hint = 如果網路所屬的 VPN 已關閉，與其位址的連線會走一般網路。那裡的這些位址可能屬於別人。
networks-first-hint = tailnet 裝置的位址，以及此帳號使用的子網路，一律走 tailnet。在帳號得知它們之前，不會允許任何網路。
networks-dns-hint = 允許網路中的 DNS 伺服器也會被直接查詢，但不使用 HTTPS。選擇出口節點時，它只會收到公開名稱，以及 tailnet 本身傳給它的名稱。
networks-allowed = 已允許的網路
networks-none = 沒有網路
networks-count = 繞過 Kill Switch：{ $count }
networks-remove = 移除
networks-allow = 允許

networks-found = 其他 VPN 的網路
networks-search = 搜尋網路
networks-search-hint = 不會搜尋外觀像乙太網路的 VPN、公共網路和單一位址。找到的項目都不會自動允許。
networks-found-none = 未找到其他網路
networks-found-error = 並非全部都找到：{ $reason }
networks-not-connected = 未知：沒有連線
networks-unclear = 無法從回應中讀取網路。
networks-again = 重新尋找
networks-program = { $program }，位於介面 { $interface }。程式是根據執行中的內容和介面推測的。
networks-interface = 位於介面 { $interface }。

# Each warning in a few words, and as a whole
networks-tailnet-short = tailnet 的位址
networks-tailnet = 它包含 tailnet 的位址。它們仍會走 tailnet，而不是另一個網路：{ $what }
networks-tailnet-unknown-short = tailnet 的位址：未知
networks-tailnet-unknown = 不知道它是否包含 tailnet 的位址。
networks-public-short = 網際網路上的位址
networks-public = 它包含網際網路上的位址。它們的擁有者會看到這台電腦的位址，而不是出口節點的位址。
networks-dns-short = 帳號的 DNS 伺服器
networks-dns = 帳號的這些 DNS 伺服器在其中：{ $servers }。如果帳號查詢它們，它們以及途中的網路都可以看到名稱和這台電腦的位址。
networks-cgnat-short = 已經允許整個 100.64.0.0/10
networks-cgnat = 「保護」已經允許整個 100.64.0.0/10，tailnet 除外。請關閉它，才能只允許個別網路。

networks-add = 另一個網路
networks-add-hint = 例如家裡的網路：192.168.1.0/24

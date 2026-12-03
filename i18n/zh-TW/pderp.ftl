# Messages start with "pderp-". They are about the DERP relay regions in the access policy.
pderp-intro = DERP 中繼會為無法直連的裝置轉送流量，並協助它們找到直連路徑。
pderp-cut-off = 使用被排除區域的裝置會改用另一個區域。如果它們連不到任何其他區域，可能會失去連線。
pderp-account = Tailscale 的區域和主區域來自「{ $name }」。
pderp-account-sees = 此帳號只看得到部分裝置。沒有下載或測量任何內容。
pderp-tailscale = Tailscale 的區域
pderp-excluded-list = 在文字中排除
pderp-own = 文字中的區域
pderp-region = 區域 { $id }
pderp-used = 使用中
pderp-excluded = 已排除
pderp-last = 這是最後一個已知區域，因此無法在這裡排除
pderp-unknown = 未知
pderp-not-listed = 其名稱未知
pderp-no-servers = 不知道它有哪些伺服器
pderp-odd = 這是其他東西，不是區域
pderp-servers = 伺服器：{ $count }
pderp-homes = 可見裝置的主區域：{ $count }
pderp-exclude = 排除
pderp-yes = 在我的文字中排除
pderp-include = 重新使用
pderp-show = 在文字中顯示地圖
pderp-omit = OmitDefaultRegions 已開啟，因此只會使用文字中的區域，不使用任何 Tailscale 的區域。
pderp-none = 沒有任何已知的區域有伺服器。無法直連的裝置彼此無法連線。

pderp-why-headscale = Headscale 使用它自己設定中的區域，而不是此地圖。這裡只顯示文字中所寫的內容。
pderp-why-account = 不知道 Tailscale 的區域：需要此電腦在此 tailnet 中有已連線的帳號。你只能重新使用已排除的區域。
pderp-why-devices = 不知道 Tailscale 的區域，因為無法讀取這台電腦的裝置。你只能重新使用已排除的區域。
pderp-why-version = 不知道哪些區域屬於 Tailscale。請重新整理政策。在此之前，你只能重新使用已排除的區域。

pderp-lock-spelling = 此區段應拼寫為「derpMap」。在此之前，你只能以文字變更。
pderp-lock-shape = 地圖中有非預期的值。在更正之前，你只能以文字變更。
pderp-lock-twice = 地圖中有重複的項目，因此不清楚哪一個算數。在此之前，你只能以文字變更。
pderp-lock-unclear = 另一個區段重複或拼錯。請先在文字中更正。

pderp-ask = 要排除 { $name } 嗎？
pderp-ask-homes = 這是可見裝置的主區域：{ $count } 台。它們會改用另一個區域。
pderp-ask-more = 以及更多：{ $count }
pderp-ask-own = 只剩下文字中的區域。如果它們失效，無法直連的裝置彼此會失去連線。
pderp-ask-others = 此帳號看不到的其他裝置也可能使用這個區域。
pderp-ask-text = 這只會變更你的文字。在你儲存之前，還會有另外的詢問。

# Messages start with "more-".
more-search = 搜尋設定
more-search-none = 找不到任何結果
more-search-none-line = 請試試其他字詞，用中文或英文皆可。
more-unknown = 請啟動帳號並登入
more-old-layer = 背景程式版本過舊，請替換

# With the kill switch
more-lan = 出口節點失效時的區域網路
more-lan-hint = 在沒有經由出口節點的路徑時，使用代理的程式可以繞過它連到區域位址，例如印表機。網路中的裝置屆時會看到這些連線與這台電腦的位址。出口節點正常時，這類位址會經由它。無須重新啟動，立即生效。
more-lan-needs = 沒有終止開關時不會有任何變化
more-exit-auto = 出口節點不見時改為直連
more-exit-auto-hint = 若所選的出口節點持續 20 秒無法使用，TailSocks 會改為不選擇任何節點，讓使用代理的程式直接連線並顯示這台電腦的位址。節點回來時會自動重新選擇。你自己選擇出口節點，或停止帳號，就會結束等待。僅限終止開關關閉時。
more-exit-auto-kill = 終止開關開啟時無法使用
more-exit-auto-unknown = 不知道終止開關是否已關閉

# The proxies
more-tailnet-title = 來自 tailnet 的存取
more-open-socks = 向 tailnet 開放 SOCKS5
more-open-http = 向 tailnet 開放 HTTP 代理
more-open-hint = 若網路規則允許，此帳號 tailnet 中的裝置之後就能把這台電腦當作代理。它們存取網際網路、區域網路與 tailnet 時，就如同這台電腦本身，並套用相同的規則，包括終止開關。其他帳號的代理維持關閉。
more-open-effect = 代理開放期間，它不會連到這台電腦本身 (localhost)，即使是這台電腦上的程式也一樣。變更約一秒後生效。你關閉代理時，其他裝置經由它的連線會結束。
more-open-udp = 其他裝置需要網路規則，才能對這台電腦的隨機連接埠使用 UDP。其他連接埠被關閉時（見下方）無法運作。你關閉 SOCKS5 後，它可能會在一分鐘內拒絕對這台電腦的 UDP。
more-open-no-password = 無密碼開放
more-open-password = 有密碼
more-udp = 保護 SOCKS5 對 tailnet 的 UDP
more-udp-hint = 程式連線時 SOCKS5 會要求密碼，但對隨後的 UDP 則不會。開啟此項後，它只接受來自程式所在裝置的 UDP。這只在 SOCKS5 向 tailnet 開放時才有意義。除非 UDP 在另一台裝置上無法運作，否則請保持開啟。
more-udp-off = 此保護已關閉
more-udp-off-hint = SOCKS5 向 tailnet 開放期間，其中的另一台裝置可能不需密碼就透過代理傳送資料，或冒充某個程式並取得它的回應。對另一台裝置上的程式，這台電腦上的程式也可能這麼做。其他帳號仍受保護。
more-ports-title = 這台電腦的其他連接埠
more-strict = 向 tailnet 關閉其他連接埠
more-strict-hint = 一般情況下，若網路規則允許，tailnet 中的裝置可以連到這台電腦上的其他程式。開啟此項後，它們只能連到下方開放的連接埠與你已開放的代理。
more-ports = 開放的連接埠
more-ports-hint = 只有在其他連接埠被關閉時才有意義。請以逗號分隔輸入數字，UDP 請加上 udp:，例如：5555, udp:1234。代理的連接埠有各自的設定。
more-stop = 無法確認關閉時就停止
more-stop-hint = 若 TailSocks 無法向 tailnet 關閉某些內容（例如因為磁碟已滿），它會警告你並持續嘗試。開啟此項後，它也會在一分鐘後（最多一分半）停止此帳號。所有連線都會結束，只有你能再次啟動它。否則，它可能持續可被連到，直到關閉成功或你停止帳號。你開放的內容絕不會導致帳號停止。

# Others
more-dns = tailnet 的 DNS (MagicDNS)
more-dns-hint = 它只會改變 100.100.100.100 的回應，這是程式經由代理詢問的對象。沒有它，就不會使用 tailnet 的 DNS 伺服器及其針對個別網域的規則。代理自己查詢的名稱不受它影響。無須重新啟動，立即生效。
more-port = 優先使用連接埠 443
more-port-hint = 有些網路會丟棄連到控制伺服器連接埠 80 的連線。若連接埠 443 在你的網路中無法運作，請關閉此項：之後會先嘗試連接埠 80。
more-port-http = 伺服器使用 http:// 位址
more-watch-title = 接收檔案
more-watch = 更早察覺傳送者消失
more-watch-hint = 若裝置在傳送 Taildrop 檔案時故障，該檔案的名稱可能會被佔用兩小時以上。開啟此項後，最多 75 秒就會釋放。速度慢的裝置仍可完成，但若裝置約有一分鐘沒有網路，檔案也可能中斷。
more-restarts = 失敗後連續重新啟動的次數
more-restarts-hint = tailscaled 重新啟動的次數上限：0 到 99，通常為 5。0 代表不限制。執行超過一分鐘後，計數會重新開始。你停止的帳號不會自行啟動。
more-restarts-wrong = 請輸入 0 到 99 的數字。

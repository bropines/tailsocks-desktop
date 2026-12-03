# Messages start with "offers-".
offers-title = 供其他裝置使用
offers-title-line = 出口節點、子網路、標籤
offers-approval-hint = 網路的管理員也必須在控制伺服器上核准這些設定，除非網路規則自動核准。在此之前沒有人能使用。
offers-approval-unknown = 不知道是否已核准
offers-waiting = 等待管理員
offers-approved = 已由伺服器核准
offers-tun-hint = TUN 有自己的設定，這裡不會變更它們。TUN 開啟期間，這些裝置的連線會走 TUN 的路徑，就像這台電腦上的其他程式一樣。
offers-shields = 已封鎖傳入連線
offers-shields-line = 你提供的內容目前無法使用
offers-shields-hint = 在你於設定的「連線」下重新允許傳入連線之前，沒有人能使用出口節點、子網路、應用程式連接器或 SSH。中繼不受此影響。

# The internet and networks
offers-traffic = 網際網路與網路
offers-exit = 提供網際網路
offers-exit-hint = 這台電腦會成為出口節點。如果網路規則允許，裝置可以選擇它，然後透過它使用網際網路。
offers-exit-used = 這裡已選擇了出口節點
offers-routes = 提供的子網路
offers-routes-hint = 其他裝置可以透過這台電腦連到的網路，例如 192.168.1.0/24, 10.0.0.0/8。請用逗號分隔。欄位留空表示不提供任何網路。
offers-routes-self-hint = 如果這台電腦在這類網路中有位址，裝置也可以透過該位址連到它的程式，即使其他連接埠已對 tailnet 關閉。
offers-routes-waiting = 尚未核准：{ $networks }
offers-connector = 應用程式連接器
offers-connector-hint = 裝置透過這台電腦連到某些網站和服務。管理員在網路規則中選擇網域。tailscaled 會自行加入它們的位址。Headscale 可能不支援此功能。
offers-connector-off-hint = 關閉時，這台電腦提供的所有單一位址都會撤回，包括你輸入的。其他子網路會保留。
offers-connector-mac = Tailscale 在 macOS 上並未正式支援此功能。它可能很慢或不穩定。
offers-connector-learned = 單一位址：{ $count }

# This computer
offers-access = 這台電腦
offers-ssh = Tailscale SSH 伺服器
offers-ssh-hint = 人們可以登入這台電腦並使用其命令列，不需要密碼或 SSH 金鑰。由網路的 SSH 規則決定誰可以登入。他們只能以執行 TailSocks 的使用者身分登入。
offers-ssh-port-hint = 它會佔用這台電腦在 tailnet 中位址的連接埠 22，因此無法在那裡連到另一個 SSH 伺服器。對 tailnet 關閉其他連接埠並不會關閉它，封鎖傳入連線才會。
offers-ssh-refused-hint = 如果網路不再允許 SSH，在你關閉該伺服器之前，tailscaled 不會變更此帳號的任何設定，連出口節點也一樣。你隨時可以停止帳號。
offers-ssh-on = 其他人可以以 { $user } 的身分登入
offers-ssh-refused = 網路不允許，請將它關閉
offers-user-unknown = 執行 TailSocks 的使用者
offers-tags = 此裝置的標籤
offers-tags-hint = 網路規則可以用標籤來說明裝置能做什麼。帶有標籤的裝置不屬於任何人。請用逗號分隔，例如：server, tag:home。管理員必須允許你的使用者使用這些標籤。
offers-tags-login-hint = 如果規則不允許變更，Tailscale 伺服器會結束登入，你必須重新登入。如果你移除所有標籤，也會這樣。Headscale 可能要到下次登入才會使用新標籤。
offers-tags-same = 裝置有這些標籤
offers-tags-none = 伺服器尚未提供
offers-tags-now = 裝置現在有：{ $tags }
offers-posture = 回報這台電腦的資料
offers-posture-hint = 控制伺服器可以要求取得這台電腦的序號和其網路卡的 MAC 位址。管理員可以在網路規則中使用它們。Tailscale 的裝置檢查需要此設定，Headscale 可能不支援。

# The relay
offers-relay-title = 其他裝置之間的連線
offers-relay = 為其他裝置提供中繼
offers-relay-hint = 如果兩台裝置無法直連，它們可以透過這台電腦傳送資料。資料已加密，因此這台電腦無法讀取。這會在這台電腦的所有網路上開啟一個 UDP 連接埠。你的防火牆或路由器仍可能封鎖它。
offers-relay-rules-hint = 網路規則必須允許裝置使用此中繼。Headscale 可能不支援。
offers-relay-refused = 控制伺服器不允許
offers-relay-addresses = 也在 { $addresses }
offers-relay-port = 中繼的 UDP 連接埠
offers-relay-port-hint = 從 0 到 65535。0 表示任一空閒連接埠，每次都不同。欄位留空則關閉中繼。

# The questions
offers-ask-account = 帳號：{ $name }
offers-ask-offer = 提供
offers-ask-on = 開啟
offers-ask-change = 變更
offers-ask-direct = 它們的連線會直接從這台電腦送出，並使用這台電腦的位址。它們會繞過你在這裡選擇的出口節點，也會繞過它的 Kill Switch。你自己的連線不會改變。
offers-ask-exit = 要透過這台電腦提供網際網路嗎？
offers-ask-exit-text = 核准後，如果網路規則允許，此帳號 tailnet 中的裝置可以透過這台電腦使用網際網路。網站會看到這台電腦的位址。只有在你也將它的區域網路作為子網路提供時，才可以連到它們。
offers-ask-routes = 要提供這些子網路嗎？
offers-ask-routes-text = 新增：{ $value }。核准後，如果網路規則允許，此帳號 tailnet 中的裝置可以透過這台電腦連到那裡的一切。如果這台電腦在那裡有位址，這也包括它自己的程式，即使其他連接埠已對 tailnet 關閉。
offers-ask-connector = 要開啟應用程式連接器嗎？
offers-ask-connector-text = 如果網路規則允許，此帳號 tailnet 中的裝置可以透過這台電腦連到管理員所選的網域。tailscaled 會自行提供它們的位址，管理員可以隨時變更網域。這些服務會看到這台電腦的位址。關閉連接器時，所有單一位址都會撤回，包括你輸入的。
offers-ask-ssh = 要允許其他人透過 SSH 登入嗎？
offers-ask-ssh-text = 此帳號 tailnet 的 SSH 規則所允許的任何人，都可以以 { $value } 的身分登入，不需要密碼或金鑰。他們可以做此使用者能做的事：讀取和變更其檔案（包括 TailSocks 的金鑰和密碼）、執行程式，以及使用其網路。管理員可以隨時變更這些規則。封鎖傳入連線期間，沒有人能登入。伺服器會佔用 tailnet 中的連接埠 22，即使其他連接埠已關閉。
offers-ask-tags = 要變更標籤嗎？
offers-ask-tags-text = 標籤：{ $value }。帶有標籤的裝置不屬於任何人，因此會套用其他規則：例如誰可以連到它，以及它可以連到什麼。如果規則不允許此變更，伺服器可能會結束登入。屆時經由 tailnet 的連線會中斷，直到你重新登入。之後程式可能會直接連線，除非有帶 Kill Switch 的出口節點保護它們。
offers-ask-no-tags-text = 將移除所有標籤。Tailscale 伺服器隨後會結束登入，經由 tailnet 的連線會中斷，直到你重新登入。之後程式可能會直接連線，除非有帶 Kill Switch 的出口節點保護它們。
offers-ask-posture = 要回報這台電腦的資料嗎？
offers-ask-posture-text = 此帳號的控制伺服器之後可以要求取得這台電腦的序號和其網路卡的 MAC 位址。它們不會改變，且能識別這台電腦。你可以關閉此功能，但伺服器可能會保留已取得的資料。
offers-ask-relay = 要開啟中繼嗎？
offers-ask-relay-text = UDP 連接埠 { $value } 會在這台電腦的所有網路上開啟，如果可以從網際網路連到，也包括網際網路。0 表示任一空閒連接埠。此帳號 tailnet 的規則所允許的裝置，可以透過它互相傳送加密資料，這會使用你的頻寬。它們會得知這台電腦的位址。為了找到它們，tailscaled 會直接向網路的中繼伺服器詢問，繞過出口節點。

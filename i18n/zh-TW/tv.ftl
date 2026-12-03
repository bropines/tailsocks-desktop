# Messages start with "tv-". They are about sending a login key to a TV.
tv-title = 在電視上登入
tv-line = 搭配電視畫面上的代碼傳送登入金鑰
tv-line-runs = 正在傳送金鑰，或有電視正在等待決定
tv-info = Android TV 上的 TailSocks 會顯示用於登入的 QR 碼。這台電腦會像手機一樣，向它傳送加密的登入金鑰。在有人於電視上確認之前，電視上不會有任何變化。在傳送任何內容之前，你都會看到將發生的確切過程。

# The code
tv-code = 代碼
tv-code-info = QR 碼中含有這段文字。你也可以輸入或貼上它。有效期限為 10 分鐘。請只使用你自己電視畫面上的代碼：製作該代碼的人會取得金鑰。
tv-check = 檢查代碼
tv-check-do = 檢查
tv-code-other = 這不是電視登入代碼
tv-code-newer = 此代碼來自較新版本的 TailSocks。請更新這台電腦上的 TailSocks
tv-code-damaged = 代碼已損毀，或沒有指向區域網路。請重新讀取

# Where it leads
tv-found = 電視
tv-id = 工作階段名稱
tv-id-info = 電視會在代碼旁顯示相同的名稱。若那裡的名稱不同，這就不是你電視的代碼，請不要傳送任何內容。
tv-lan = 在區域網路中
tv-way = 傳送方式
tv-way-info = 這台電腦會先嘗試區域網路。若電視在那裡沒有回應，就使用中繼。「僅限區域網路」則絕不使用中繼。
tv-way-both = 網路、中繼
tv-way-lan = 僅限網路
tv-relay = 中繼
tv-relay-info = 代碼中只有中繼的編號。中繼清單位於 tailcat.dev。若你查詢中繼，該網站會得知你的 IP 位址。網站與中繼可能透過系統的代理連線，但絕不會透過帳號的代理，也不會繞過你對問題的回答。沒有任何中繼能讀取金鑰。開啟 TUN 時無法使用中繼。
tv-relay-number = 編號 { $number }。要知道它的名稱，需向 tailcat.dev 查詢
tv-relay-lookup = 查詢
tv-looking-up = 正在向 tailcat.dev 查詢中繼…

# The key
tv-key-group = 金鑰
tv-key = 登入金鑰
tv-key-info = 請使用你網路的授權金鑰，或 Headscale 的預先授權金鑰。有效期限為一天的一次性金鑰最安全。你可以在「帳號」、「管理主控台」、「金鑰」中建立。金鑰絕不會顯示或儲存。傳送之後欄位會清空，若要再試一次，必須重新輸入金鑰。TailSocks 無法撤銷金鑰。
tv-key-empty = 一次性金鑰最安全
tv-key-known = 已輸入登入金鑰
tv-key-other = 未知類型的金鑰。將原樣傳送
tv-key-api = 這是 API 權杖。電視需要的是授權金鑰
tv-key-bad = 金鑰只含有拉丁字母、數字與符號，不含空格
tv-key-long = 這對金鑰來說太長了
tv-server = 控制伺服器
tv-server-line = 留空則保留電視自己的伺服器
tv-server-info = 僅適用於來自你自己的伺服器（例如 Headscale）的金鑰。在有人確認之前，電視會顯示該位址。這台電腦不會連到它。
tv-server-bad = 位址的格式如下：https://example.com

# Sending
tv-send = 傳送金鑰
tv-send-line = 會先詢問
tv-send-incomplete = 請輸入金鑰，並檢查伺服器
tv-send-relay-first = 請先查詢中繼，或選擇「僅限網路」
tv-send-do = 傳送…
tv-ask = 要將金鑰傳送給電視 { $id } 嗎？
tv-ask-yes = 傳送金鑰
tv-plan-receiver = 金鑰會交給製作此代碼的人。TailSocks 無法確認它原本顯示在誰的畫面上。只有在你的電視顯示相同的工作階段名稱時才傳送：{ $id }。
tv-plan-lan = 在區域網路中：不經任何代理，直接傳送到 { $addresses }。
tv-plan-relay = 透過中繼，可從任何網路：{ $relays }。
tv-plan-relay-after = 若那裡沒有回應，則透過中繼：{ $relays }。
tv-plan-sees = 中繼與製作代碼的人會得知這台電腦的 IP 位址。中繼無法讀取金鑰。電視與這台電腦也可能直接互相連線。
tv-plan-insecure = TLS 不會檢查此中繼的身分。金鑰仍然是加密的。
tv-plan-proxy = 中繼可能透過系統的代理連線：{ $proxy }。直接連線則絕不使用它。
tv-plan-no-proxy = 這台電腦的環境中沒有為中繼設定代理。在 Windows 上，仍可能使用系統的自動代理設定。
tv-plan-outside = 此連線會繞過所有帳號的代理與終止開關，即使出口節點受到保護也一樣。
tv-plan-protected = 終止開關已開啟，或可能已開啟，涉及：{ $names }。它不會保護此連線。
tv-plan-key-tailscale = 授權金鑰：它會以建立時選擇的權限，將裝置加入你的網路。若可重複使用，取得它的人在它過期前都能加入更多裝置。TailSocks 不知道它的設定。
tv-plan-key-client = OAuth 用戶端密鑰：它能做的遠不只新增裝置，而且往往不會過期。取得它的人能使用它的所有權限。一次性授權金鑰安全得多。
tv-plan-key-headscale = Headscale 金鑰：它會將裝置加入你的網路。若可重複使用，取得它的人在它過期前都能加入更多裝置。TailSocks 不知道它的設定。
tv-plan-key-other = 未知類型的金鑰：TailSocks 無法判斷它允許什麼。取得它的人能做它允許的一切。
tv-plan-server = 電視也會取得控制伺服器：{ $server }。
tv-plan-no-server = 電視會保留它自己的控制伺服器。
tv-plan-name = 在電視上，這台電腦的名稱是 { $name }。
tv-plan-once = 金鑰只會傳送一次。必須有人在 3 分鐘內於電視上確認。電視一旦收到，你就無法在這裡收回。
tv-sending = 正在傳送金鑰…
tv-sending-lan = 正在區域網路中傳送金鑰…
tv-sending-relay = 正在透過中繼傳送金鑰。這可能需要半分鐘…
tv-stop = 停止
tv-offline = 與背景程式的連線已中斷。目前不知道後續如何進行。請查看電視

# The digits
tv-compare = 請將數字與電視上的數字比對，然後在電視上確認
tv-compare-never = 若電視顯示其他數字，表示它拿到的是別人的金鑰。請在電視上拒絕。
tv-awaiting = 正在等待電視上的決定…
tv-over-lan = 已傳送到 { $address }
tv-over-relay = 已透過中繼傳送
tv-stop-waiting = 停止等待

# How it ended
tv-accepted = 電視已接受
tv-refused = 電視沒有接受金鑰
tv-not-sent = 金鑰未傳送
tv-unknown = 不知道金鑰是否已被接受
tv-unknown-do = 電視可能已取得金鑰。若它的畫面詢問有關金鑰的問題，請在那裡拒絕。
tv-unknown-revoke = 若你不確定，請在你網路的管理主控台中撤銷該金鑰。
tv-changed = 在你同意之後，有終止開關被變更，因此 TailSocks 停止了傳送。
tv-again = 傳送另一把金鑰
tv-end-confirmed = 電視已取得金鑰並正在登入。是否成功，你可以在電視上看到。
tv-end-rejected = 有人在電視上拒絕了金鑰。
tv-end-expired = 沒有人及時在電視上確認，因此電視已刪除金鑰。
tv-end-cancelled = 電視在有人決定之前結束了登入，並已刪除金鑰。
tv-end-lost = 電視收到了金鑰，但連線在它做出決定之前就結束了。
tv-end-taken = 電視已經有來自另一台裝置的金鑰。若那不是你的，請在電視上拒絕。
tv-end-unsupported = 電視無法使用此金鑰。請更新兩台裝置上的 TailSocks。
tv-end-closed = 此代碼已失效：它已被使用、已過期或已關閉。請在電視上顯示新的代碼。
tv-end-unreachable = 電視沒有回應。請檢查它的代碼是否仍在畫面上，以及兩台裝置是否都已連線。
tv-end-wrong-network = 這台電腦不在電視的任何網路中。
tv-end-relay-unavailable = 在區域網路中連不到電視，也無法使用中繼。
tv-end-no-answer = 加密金鑰已傳送，或已開始傳送，但沒有收到有效的回應。
tv-end-invalid-payload = 無法為此代碼加密金鑰。請在電視上顯示新的代碼。
tv-end-stopped = 在任何內容傳送之前，你或 TailSocks 已將其停止。

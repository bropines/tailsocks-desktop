# Messages start with "pserver-". They are about what the server says about this computer's access, before and after a policy is saved.
pserver-title = 伺服器對這台電腦的說法
pserver-info = 目前完整的政策也會一併傳送，以比較兩者各允許什麼。
pserver-info-who = 如果這台電腦在 tailnet 中，也會傳送其使用者的登入名稱，以及它的位址與連接埠 22 和 443。
pserver-info-headscale = Headscale 無法說明誰可以連到這台電腦。它不會被詢問，因此這一項保持未知。
pserver-not-asked = 未向伺服器詢問誰可以連到這台電腦，因此這一項未知。
pserver-not = 這只是伺服器對這台電腦的回答。不會檢查其他裝置、其他傳入連接埠和 Tailscale SSH。

pserver-before-lost = 依伺服器所述，目前允許的某些內容將會失去
pserver-before-unknown = 不知道是否會失去某些內容
pserver-before-wider = 依伺服器所述，允許的範圍將比現在更大
pserver-before-same = 伺服器對這些問題的回答不會改變
pserver-before-absent = 這台電腦不在此 tailnet 中，因此沒有可詢問的內容

pserver-ask-user = { $name } 可以連到什麼
pserver-ask-port = 誰可以連到 { $name }
pserver-nobody = 這台電腦
pserver-is-lost = 有東西會失去
pserver-is-unknown = 未知
pserver-is-wider = 範圍更大
pserver-is-same = 沒有差異
pserver-rewritten = 規則的寫法不同，但意思相同。

pserver-lost = 將會失去：{ $what }
pserver-gained = 將會新增：{ $what }
pserver-less = 預期有，但不存在：{ $what }
pserver-extra = 預期沒有，但存在：{ $what }
pserver-device = { $name }，連接埠 { $ports }
pserver-device-both = { $name }，連接埠 { $ports }（連接埠 { $both } 沒有差異）
pserver-wildcard = 「*」，連接埠 { $ports }。這也涵蓋路由器後方的網路和網際網路。
pserver-word = { $word }（TailSocks 不知道這些是哪些裝置）
pserver-more = 另有未列出的項目：{ $count } 個

pserver-why-devices = 無法讀取所有裝置，因此不知道哪一個是這台電腦
pserver-why-account = 不知道此帳號是哪一台裝置
pserver-why-unsupported = Headscale 無法回答這個問題。沒有為此傳送任何內容。
pserver-why-way = 不知道這些問題會如何到達伺服器。沒有為它們傳送任何內容。
pserver-why-limit = 問題太多。這麼多的問題未被詢問
pserver-why-version = 伺服器現在有另一份政策，因此未被詢問
pserver-why-changed = 這台電腦或通往伺服器的路徑已變更或未知，因此未詢問伺服器
pserver-why-no-save = 沒有可比較的對象：此次儲存已不再記得，或已檢查過
pserver-why-before = 儲存前有些回答是未知的，因此沒有可比較的對象

pserver-after-title = 儲存後檢查
pserver-after-info = 政策已儲存。此檢查不會再次儲存任何內容，也不會復原任何內容。
pserver-asking = 正在向伺服器詢問這台電腦…
pserver-after-lost = 依伺服器所述，預期的某些內容未被允許
pserver-after-unknown = 不知道存取是否如預期
pserver-after-wider = 依伺服器所述，允許的範圍比預期更大
pserver-after-same = 伺服器對這些問題的回答符合預期
pserver-after-absent = 這台電腦不在此 tailnet 中，因此沒有可詢問的內容
pserver-outdated = 自此次檢查以來有內容已變更，因此其結果不再適用。不知道存取是否如預期。

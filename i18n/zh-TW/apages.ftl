# The admin console: what waits, the logs and the services of a tailnet
apages-span = { $count } { $unit ->
    [minutes] 分鐘
    [hours] 小時
   *[days] 天
}
apages-read = 讀取

apages-attention = 待處理
apages-attention-read = 全部讀取
apages-attention-line = 裝置、使用者和金鑰
apages-attention-info = 在你重新整理之前，這一頁只會使用 TailSocks 已讀取的清單。對於超過 15 分鐘的清單，它不會說明任何事。金鑰和登入會顯示到期前 7 天至到期後 7 天的範圍。
apages-not-all = 並非所有內容都已知，因此可能還有更多待處理項目。
apages-nothing = 沒有需要你處理的事項
apages-parts = 依據的資料
apages-known = 已知

admin-part-devices = 裝置
admin-part-users = 使用者
admin-part-keys = 金鑰
admin-part-credential = 此設定檔的權杖或金鑰
admin-part-server-keys = 伺服器的 API 金鑰

admin-unsure-missing = 尚未讀取
admin-unsure-old = 太舊，無法判斷目前有什麼待處理
admin-unsure-partial = 這份清單缺少部分項目
admin-unsure-failed = 上次無法讀取
admin-unsure-approval = 部分項目不知道是否已核准
admin-unsure-routes = 部分裝置的路由未知
admin-unsure-server = 此伺服器不會提供這一切資訊
admin-unsure-own-key = 不知道此設定檔使用哪個金鑰
admin-unsure-expiry = 伺服器不會告知金鑰何時到期

admin-wait-device-approval = 裝置需要核准
admin-wait-user-approval = 使用者需要核准
admin-wait-credential-refused = 伺服器拒絕了此設定檔的權杖或金鑰。請輸入新的
admin-wait-credential-expiry = 此設定檔的權杖或金鑰
admin-wait-server-key-expiry = 伺服器的 API 金鑰
admin-wait-device-expiry = 裝置的登入
admin-wait-key-expiry = 授權金鑰
admin-wait-lock-error = Tailnet Lock 封鎖了此裝置
admin-wait-copied = 有多台電腦使用此裝置的金鑰
admin-wait-routes = 等待核准的路由
admin-wait-update = 有較新的版本

apages-logs = 記錄
apages-audit = 變更
apages-flows = 連線
apages-log-period = 期間
apages-log-read = 讀取記錄
apages-log-info = TailSocks 只會在你按下時讀取記錄，且不會把它儲存到磁碟。一次最多顯示 1000 筆項目，最新的在前。Tailscale 的方案和權杖的權限決定能否讀取記錄。連線記錄必須在 tailnet 的設定中開啟。位址只會顯示其主機，金鑰和密碼會被隱藏。
apages-log-range = 已讀取的範圍：從 { $from } 到 { $until }
apages-log-rest = 只讀取了期間的一部分。
apages-log-older = 較舊的項目
apages-log-other = 這份記錄是以其他篩選條件讀取的。
apages-log-actor = 操作者
apages-log-actor-info = 登入名稱或名稱的一部分，或 ID。
apages-log-target = 變更的對象
apages-log-target-info = 名稱或 ID 的一部分。
apages-log-event = 事件
apages-log-event-info = 例如 NODE.UPDATE 或 NODE.UPDATE.MACHINE_NAME。
apages-log-time = 時間
apages-log-property = 屬性
apages-log-origin = 來源
apages-log-details = 詳細資料
apages-log-changes = 變更內容
apages-audit-empty = 這段期間沒有變更
apages-flows-empty = 這段期間沒有連線
apages-flows-none = 沒有項目，但這並不表示沒有流量。
apages-flows-off = Tailscale 的連線記錄目前已關閉。項目來自記錄開啟的期間。
apages-flows-unknown = TailSocks 無法得知 Tailscale 的連線記錄是否已開啟。
apages-flow-from = 來源
apages-flow-to = 目的地
apages-flow-device = 裝置
apages-flow-kind = 路徑
apages-flow-protocol = 協定
apages-flow-traffic = 傳送與接收

admin-flow-virtual = tailnet 內部
admin-flow-subnet = 子網路路由器
admin-flow-exit = 出口節點
admin-flow-physical = 加密封包

admin-action-login = 已登入
admin-action-logout = 已登出
admin-action-create = 已建立
admin-action-update = 已變更
admin-action-delete = 已刪除
admin-action-cancel = 已取消
admin-action-revoke = 已撤銷
admin-action-approve = 已核准
admin-action-suspend = 已暫停
admin-action-restore = 已還原
admin-action-enable = 已開啟
admin-action-disable = 已關閉
admin-action-accept = 已接受
admin-action-expired = 已過期
admin-action-verify = 已驗證
admin-action-invite = 已邀請
admin-action-join = 已加入
admin-action-leave = 已離開
admin-action-resend = 已重新傳送

admin-target-tailnet = Tailnet
admin-target-user = 使用者
admin-target-group = 群組
admin-target-node = 裝置
admin-target-api-key = 金鑰
admin-target-invite = 邀請
admin-target-share = 共用裝置
admin-target-billing = 帳務
admin-target-admin-console = 管理主控台
admin-target-webhook-endpoint = Webhook
admin-target-failed-request = 失敗的請求

admin-actor-user = 使用者
admin-actor-node = 裝置
admin-actor-oauth-client = OAuth 用戶端
admin-actor-automated-worker = 自動
admin-actor-logstream = 記錄串流
admin-actor-scim = SCIM

admin-origin-admin-console = 管理主控台
admin-origin-config-api = API
admin-origin-control = 控制伺服器
admin-origin-identity-provider = 身分識別提供者
admin-origin-node = 裝置
admin-origin-support-request = 支援請求

admin-property-acl = 存取政策
admin-property-acl-tags = 標籤
admin-property-address = 位址
admin-property-allowed-ips = 路由
admin-property-auto-approved-routes = 自動核准的路由
admin-property-attributes = 屬性
admin-property-dns-config = DNS
admin-property-email = 電子郵件
admin-property-exit-node = 出口節點
admin-property-feature = 功能
admin-property-file-sharing = Taildrop
admin-property-https = HTTPS
admin-property-key-expiry = 金鑰到期
admin-property-key-expiry-time = 金鑰到期
admin-property-magic-dns = MagicDNS
admin-property-machine-approval-needed = 裝置核准
admin-property-machine-auth-needed = 裝置核准
admin-property-user-approval-required = 使用者核准
admin-property-machine-name = 名稱
admin-property-max-key-duration = 金鑰有效時間
admin-property-network-flow-logging = 連線記錄
admin-property-node-share = 共用裝置
admin-property-tailnet-invite = 邀請
admin-property-posture-integration = 裝置檢查
admin-property-user-role = 角色
admin-property-subscribed-events = Webhook 事件
admin-property-secret = 機密
admin-property-tka = Tailnet Lock

apages-users-all = 全部
apages-ipv4 = IPv4 位址
apages-ipv4-info = 來自 100.64.0.0/10 且沒有其他裝置使用的位址。Tailscale 會自己保留其中一部分。
apages-reset-name = 重設名稱
apages-reset-name-info = 裝置的名稱之後會再次跟隨它自己的主機名稱。
admin-do-device-ipv4 = 變更裝置的 IPv4 位址
admin-do-device-reset-name = 重設裝置的名稱
admin-effect-device-ipv4 = 連到這台裝置的連線會中斷。其他裝置只能透過新位址連到它，存取政策中使用舊位址的規則也不再適用於它。有些程式可能仍會使用舊位址一段時間。
admin-effect-device-reset-name = 裝置會再次取得由其主機名稱產生的名稱。若另一台裝置已使用該名稱，Tailscale 會加上數字。使用舊名稱的連結和設定會失效。

apages-services = Services
apages-svc-width = tcp:60000-65535 +99
apages-svc-new = 新 Service
apages-svc-new-info = Service 在 tailnet 中有自己的名稱和位址，一台或多台裝置可以提供它。存取政策決定誰可以連到它。若要從這台電腦提供它，請使用其共用 Services 頁面。
apages-svc-name = 名稱
apages-svc-name-info = 小寫字母、數字和 -。「web」會變成「svc:web」。
apages-svc-ports = 連接埠
apages-svc-ports-info = 以逗號分隔，例如 443 或 tcp:8000-8010。使用 do-not-validate 時，裝置可以提供任何連接埠。
apages-svc-tags-info = 以逗號分隔。存取政策中的規則可以使用這些標籤。
apages-svc-display = 顯示名稱
apages-svc-display-info = 最多 64 個字元。可以留空。
apages-svc-comment = 備註
apages-svc-comment-info = 最多 200 個字元。可以留空。
apages-svc-ip = IPv4 位址
apages-svc-ip-info = 留空讓 Tailscale 選擇。之後無法在這裡變更。
apages-svc-ips = 位址
apages-svc-hosts = 提供此 Service 的裝置
apages-svc-no-hosts = 沒有裝置提供此 Service。
apages-svc-approved = 已核准
apages-svc-approve = 核准
apages-svc-unapprove = 移除核准
apages-svc-rename = Service 的名稱
apages-svc-rename-info = 舊名稱會立即對所有人失效。
apages-svc-delete = 刪除 Service
apages-svc-delete-info = 之後沒有人能連到它。

admin-do-service-create = 建立 Service
admin-do-service-edit = 變更 Service
admin-do-service-rename = 重新命名 Service
admin-do-service-delete = 刪除 Service
admin-do-service-approve = 核准裝置提供 Service
admin-do-service-unapprove = 移除裝置對 Service 的核准

admin-effect-service-create = Service 會在 tailnet 中取得自己的名稱和位址。一旦有裝置提供它，存取政策就決定誰可以連到它。
admin-effect-service-edit = 這適用於所有提供它的裝置。若連接埠變更，這些裝置必須提供新的連接埠。使用其標籤的存取政策規則可能會有不同的作用。
admin-effect-service-rename = 舊名稱會立即對所有人失效。提供它的裝置，以及存取政策中使用舊名稱的規則，也必須一併變更。
admin-effect-service-delete = 它的名稱和位址會對所有人失效。這無法復原，新的 Service 可能會取得不同的位址。
admin-effect-service-approve = 這台裝置之後可以接收所有被允許連到該 Service 的人的流量。
admin-effect-service-unapprove = 這台裝置不會再收到該 Service 的流量。

admin-warn-any-port = 它的裝置可以提供任何連接埠，而不只是列出的那些。
admin-warn-hosts = 已核准或可能已核准的裝置：{ $count }
admin-warn-hosts-unsure = 不知道哪些裝置提供它。
admin-warn-last-host = 這是它唯一已核准的裝置。之後沒有人能使用該 Service。

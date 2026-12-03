# Managing this computer from a phone. "Tailnet" is the account's network.

managed-title = 管理這台電腦
managed-line = 來自已配對的裝置
managed-on = 讓已配對的裝置管理這台電腦
managed-on-hint = 以代碼配對、屬於此帳號 tailnet 的裝置，可在此管理這個帳號。每個帳號在你開啟之前都是關閉的。
managed-older = 背景程式版本過舊，無法使用此功能
managed-from = { $count ->
    [one] 可由 { $count } 台裝置管理
   *[other] 可由 { $count } 台裝置管理
}

# States
managed-state-unknown = 未知
managed-state-off = 關閉
managed-state-off-unsaved = 關閉，但重新啟動後可能會恢復
managed-state-unsaved = 關閉，但配對未儲存
managed-state-no-incoming = 開啟，但傳入連線被封鎖
managed-state-open = 向 tailnet 開放：連接埠 28115
managed-state-waiting = 開啟，等待帳號執行
managed-state-starting = 正在開啟
managed-state-failed = 開啟，但無法運作
managed-turning-on = 正在檢查並開啟…
managed-needs-account = 請先連線帳號
managed-problem = 管理：出了什麼問題
managed-unsaved = 配對未儲存
managed-unsaved-hint = 會再次嘗試。在此之前，已移除的裝置可能在 TailSocks 重新啟動後再次進入。
managed-unreachable = 沒有裝置能連到它
managed-off = 關閉
managed-off-hint = 在開啟的過程中也能使用。若先前無法記錄，會再次嘗試。
managed-off-button = 關閉

# The question before it is on
managed-on-question = 要讓已配對的裝置管理「{ $name }」嗎？
managed-on-who = 此帳號 tailnet 的規則所允許的每一台裝置，之後都能連到這台電腦的連接埠 28115。顯示配對碼期間，它們也能嘗試輸入代碼。
managed-on-again = { $count ->
    [one] 先前配對的 { $count } 台裝置仍然有效。它能立即再次管理這台電腦。
   *[other] 先前配對的 { $count } 台裝置仍然有效。它們能立即再次管理這台電腦。
}
managed-on-port = 開啟期間，tailnet 無法透過連接埠 28115 連到這裡的任何其他程式。
managed-on-tun = 這僅適用於代理模式。在 TUN 模式下它不會有作用，也不會開啟任何內容。
managed-on-yes = 開啟
managed-unknown-rights = 尚不知道已配對的裝置可以做什麼。請稍候。
managed-rights-owner = 你自己的裝置會成為擁有者。擁有者可以：{ $all }。
managed-rights-guest = 他人的裝置與有標籤的裝置會成為訪客。訪客可以：{ $all }。
managed-can-status = 查看此帳號的狀態、出口節點與警告，以及這台電腦的名稱、系統與版本
managed-can-unpair = 結束自己的配對
managed-can-identify = 在這裡顯示自己的名稱
managed-can-exit-nodes = 查看此帳號可使用哪些出口節點
managed-can-exit-node-set = 選擇此帳號的出口節點，讓它的流量經由該裝置
managed-can-exit-node-clear = 在確定終止開關已關閉時關閉出口節點。此帳號的流量之後會直接送出
managed-can-settings = 查看此帳號的 DNS、子網路與區域網路設定，以及這台電腦向 tailnet 提供的內容
managed-can-settings-accept-dns = 開啟或關閉 tailnet 的 DNS
managed-can-settings-accept-routes = 開啟或關閉其他裝置的子網路
managed-can-settings-exit-node-lan-access-off = 關閉出口節點旁的區域網路存取
managed-can-settings-advertise-exit-node-off = 停止將這台電腦提供為出口節點
managed-can-settings-advertise-routes-off = 停止提供子網路
managed-can-settings-full-control-off = 關閉完整控制
managed-can-settings-advertise-exit-node = 將這台電腦提供為出口節點，讓其他人使用它的網際網路連線
managed-can-settings-advertise-routes = 提供任何子網路，讓其他人能存取這台電腦所在網路中的裝置
managed-can-action-reconnect-relays = 重新連線到中繼
managed-can-confirm = 確認自己的變更
managed-changes-undone = 可能使裝置斷線或會開放某些內容的變更，若同一台裝置未在 60 秒內確認，就會被復原。你自己在這裡做的變更絕不會被復原。有終止開關時，裝置可以改選另一個出口節點，但無法關閉它、變更 tailnet 的 DNS 或開啟子網路。背景程式未執行時，不會復原任何內容。
managed-rights-paired = 這也適用於已配對的裝置。

# What they may do
managed-access = 已配對的裝置可以做什麼
managed-more = 此版本可以做得更多
managed-more-line = 已配對的裝置目前還不能這麼做
managed-more-hint = 更新絕不會自動讓已配對的裝置獲得更多權限。你可以查看新增的內容並決定是否允許。
managed-more-button = 查看…
managed-agree-question = 要允許「{ $name }」已配對的裝置做更多事嗎？
managed-agree-yes = 允許
managed-guests = 訪客可以選擇出口節點
managed-guests-hint = 訪客是他人的裝置與有標籤的裝置。若關閉此項，訪客尚未確認的變更會被復原。
managed-guests-question = 要讓訪客選擇「{ $name }」的出口節點嗎？
managed-guests-opens = 訪客之後能讓此帳號的流量經由此帳號可用的任何出口節點送出，也包括訪客自己的裝置。該裝置能看到流量的去向，並能讀取與修改未加密的內容。即使終止開關已開啟，這也能運作。
managed-guests-yes = 讓訪客選擇
managed-full = 擁有者的完整控制
managed-full-hint = 擁有者也能將這台電腦及其網路提供為出口節點。這只能在這裡開啟。已配對的擁有者可以將它關閉，之後需要它的未確認變更就會被復原。
managed-full-question = 要賦予「{ $name }」的擁有者完整控制嗎？
managed-full-opens = 擁有者的裝置之後能讓其他人以這台電腦的位址使用它的網際網路連線，並存取它區域網路中的裝置。只要 tailnet 核准就會生效，這也可能自動發生。遭竊的手機同樣能這麼做。訪客不會因此獲得更多權限。
managed-full-yes = 賦予完整控制

# An open change
managed-change = 來自裝置的變更
managed-change-open = 尚未確認
managed-change-hint = 若同一台裝置未及時確認，就會被復原。你也可以現在就決定。若你自己變更同一項設定，則以你的為準。若舊值現在可能較不安全，就不會自動復原，而是由你決定。
managed-change-left = { $seconds } 秒後復原
managed-change-undoing = 正在復原
managed-change-waits = 等待帳號執行並連線
managed-change-again = 會再次嘗試
managed-change-failed = 無法復原
managed-change-failed-hint = 所以目前維持原樣。你可以保留它，或自己變更該設定。
managed-change-undo = 立即復原
managed-change-keep = 保留
managed-change-lost = 變更的記錄不正確
managed-change-lost-hint = 裝置的變更可能未被復原，或在已結束後仍被復原。請檢查出口節點與其他設定。在你檢查之前，裝置無法變更任何內容。
managed-change-checked = 我已檢查
managed-key-exit-node = 出口節點
managed-key-accept-dns = tailnet 的 DNS
managed-key-accept-routes = 其他裝置的子網路
managed-key-exit-node-lan-access = 出口節點旁的區域網路
managed-key-advertise-exit-node = 提供為出口節點
managed-key-advertise-routes = 提供的子網路
managed-key-full-control = 完整控制
managed-action-reconnect-relays = 重新連線到中繼
managed-value-none = 無
managed-none-exit = 無出口節點
managed-value-on = 開啟
managed-value-off = 關閉
managed-value-auto = 自動選擇

# Pairing
managed-pair = 配對裝置
managed-pair-hint = 顯示一組代碼，供另一台裝置上的 TailSocks 使用。請在那裡開啟這台電腦，然後輸入或掃描代碼。
managed-pair-button = 顯示代碼…
managed-pair-not-open = 必須先開啟
managed-code-question = 要顯示「{ $name }」的配對碼嗎？
managed-code-who = 在 10 分鐘內，tailnet 的規則所允許的每一台裝置都能嘗試輸入代碼。累計錯誤 5 次後即會結束。第一台輸入正確代碼的裝置會完成配對。
managed-code-class = 因此請勿給其他人看。擁有者會一直保持配對，直到你移除；訪客則為 24 小時。你離開此頁面時，代碼就會失效。
managed-code-yes = 顯示代碼
managed-code-enter = 在另一台裝置上的 TailSocks 中輸入或掃描
managed-code-left = { $time }後結束
managed-code-wrong = { $name } 輸入了錯誤的代碼。剩餘：{ $count }
managed-code-hide = 結束代碼
managed-code-no-qr = 這台電腦的名稱太長，無法放進 QR 碼。請輸入數字。
managed-last-code = 上一組代碼
managed-ended-paired = 已配對：{ $name }（{ $class }）
managed-ended-locked = 因錯誤代碼過多而結束，最後一次來自 { $name }
managed-ended-expired = 已超過時間
managed-ended-other = 已結束，原因不明

# Devices
managed-devices = 已配對的裝置
managed-paired = 配對
managed-none = 沒有已配對的裝置
managed-until-removed = 直到你移除
managed-left = 為期 { $count } { $unit ->
    [minutes] 分鐘
    [hours] 小時
   *[days] 天
}
managed-paired-at = 配對時間：{ $ago }
managed-used-at = 最後請求：{ $ago }
managed-remove = 移除

# What has happened
managed-seen = 我已看過
managed-journal = 日誌
managed-journal-all = 顯示全部
managed-event-paired = 已配對
managed-event-pair-failed = 代碼錯誤
managed-event-pair-locked = 錯誤代碼過多，代碼已結束
managed-event-unpaired = 已結束它的配對
managed-event-revoked = 已在這裡移除
managed-event-revoked-all = 所有配對已在這裡刪除
managed-event-expired = 已超過時間
managed-event-reset = 配對已被刪除
managed-event-identify = 要求在這裡顯示
managed-event-denied = 已拒絕
managed-event-exit-node = 已選擇
managed-event-setting = 已變更
managed-event-action = 已執行此操作
managed-event-unsure = 這可能沒有成功
managed-event-confirmed = 已確認它的變更
managed-event-kept = 它的變更已在這裡保留
managed-event-taken = 它的變更不會被復原，因為已在這裡變更過
managed-event-gone = 它的變更已隨登入一併消失
managed-event-reverted = 它的變更已被復原
managed-event-not-reverted = 它的變更無法復原
managed-why-not-confirmed = 未確認
managed-why-restarted = 背景程式已重新啟動
managed-why-turned-off = 此功能已關閉，或登入已變更
managed-why-pairing-ended = 它的配對已結束
managed-why-right-ended = 它已不再被允許這麼做
managed-why-undone-here = 已在這裡復原
managed-why-other-value = 設定的值與裝置要求的不同
managed-why-op-not-agreed = 你尚未允許這項操作
managed-why-op-guest-exit-off = 訪客不得選擇出口節點
managed-why-op-old-version = 它的 TailSocks 無法確認變更
managed-why-op-needs-full = 完整控制已關閉
managed-why-setting-unknown = 不是裝置可以變更的設定
managed-why-setting-only-at-device = 這只能在這裡進行
managed-why-action-unknown = 電腦不會為裝置執行這項操作
managed-why-kill-switch = 終止開關已開啟，或狀態未知
managed-why-wrong-token = 金鑰錯誤
managed-why-user-changed = 它現在屬於別人
managed-why-class-lost = 它已不是擁有者的裝置
managed-why-op-never = 這絕對不可能
managed-why-op-not-allowed = 它不得這麼做
managed-why-unreadable = 檔案已損毀
managed-why-not-writable = 無法寫入檔案
managed-why-missing = 檔案已不存在，因此管理功能已關閉
managed-why-another-node = 這台電腦已以另一台裝置的身分登入
managed-why-logged-out = 帳號已登出

# End all
managed-end = 結束所有遠端管理
managed-end-hint = 針對所有帳號：關閉此功能、結束所有連線，並刪除代碼與配對。即使無法儲存也能運作，但屆時錯誤訊息會說明。
managed-end-button = 全部結束…
managed-end-question = 要結束所有遠端管理嗎？
managed-end-all = 所有帳號會同時關閉此功能。所有帳號的代碼與配對都會被刪除。
managed-end-again = 若要再次管理這台電腦，必須重新開啟，並重新配對每一台裝置。
managed-end-yes = 全部結束

# In "What is reachable"
managed-fact = 管理這台電腦
managed-fact-hint = 開啟期間，tailnet 規則所允許的裝置都能連到連接埠 28115。只有已配對的裝置能執行操作，而且只限它的頁面上列出的項目。
managed-port = 管理開啟時關閉連接埠 28115
managed-port-hint = 關閉後，此連接埠適用一般的 tailnet 存取規則。如果管理停止，本機的其他使用者可能會收到已配對裝置的權杖。

# 訪客的限時擁有者權限 (F115)
managed-can-elevate-request = 要求限時的擁有者權限。由你決定，系統會確認是你本人
managed-elevate = 擁有者權限要求
managed-elevate-for = 要求 { $count } { $unit ->
    [minutes] 分鐘
    [hours] 小時
   *[days] 天
}的擁有者權限
managed-elevate-until-pairing = 要求直到其配對結束的擁有者權限（最長 24 小時）
managed-elevate-hint = 權限有效期間，此裝置可以做擁有者能做的事，但不會超過你允許擁有者做的範圍。系統會要求你確認：Touch ID、Windows Hello 或這部電腦的密碼。權限會在時間結束、你結束它、其配對結束以及 TailSocks 重新啟動時自動結束。
managed-elevate-allow = 允許…
managed-elevate-refuse = 拒絕
managed-elevated = 限時擁有者權限
managed-elevated-left = 剩餘 { $count } { $unit ->
    [minutes] 分鐘
    [hours] 小時
   *[days] 天
}
managed-elevated-end = 立即結束
managed-event-elevate-asked = 要求擁有者權限
managed-event-elevated = 已取得擁有者權限
managed-event-elevate-refused = 已拒絕擁有者權限要求
managed-event-elevate-ended = 擁有者權限已結束
managed-why-time = 時間已到
managed-why-user = 你已決定
managed-why-pairing = 其配對已結束
managed-why-off = 管理已關閉
managed-why-cancelled = 確認已取消
managed-why-failed = 系統未確認你的身份
managed-reason-protected = 終止開關已開啟或狀態未知，復原可能繞過出口節點。
managed-reason-exit_changed = 出口節點可能已變更，舊值可能繞過保護。請保留變更或自行選擇設定。
managed-reason-around_changed = 使用舊出口節點時的本機網路、子網路或 DNS 可能已變更。請保留變更或自行選擇出口節點。
managed-reason-protection_changed = 終止開關設定可能已變更，舊值的保護可能較弱。請保留變更或自行選擇設定。
managed-reason-incoming = 先前提供的內容可能封鎖了傳入連線，現在則可存取。請保留變更或自行選擇提供的內容。
managed-reason-connector = 無法確定此電腦是否仍為原來的應用程式連接器。請檢查提供的位址，再保留變更。
managed-reason-still_offered = 裝置加入的位址仍在提供。請檢查後保留變更。
managed-reason-not_asked = 設定既不是舊值也不是裝置要求的值，且不知道是誰設定的。請檢查後保留變更。
managed-reason-other_id = 無法確定是否仍以同一裝置登入。請保留變更或自行選擇設定。
managed-reason-not_known = 裝置身分尚未知曉。帳號連線後將復原變更。
managed-reason-other_profile = 目前使用其他設定檔。恢復原設定檔時將復原變更。
managed-reason-gone = 登入已不存在，無需復原。
managed-reason-unchecked = 正在寫入復原操作，但無法確認它變更了什麼以及對應哪個登入。請檢查設定。
managed-reason-whose = 已設定舊值，但不知道是誰設定的。未作任何變更。
managed-reason-whose_ip = 舊出口節點按 IP 選擇，無法確定目前 ID 是否為同一節點。請檢查。
managed-reason-keep_unknown = 寫入復原操作後無法檢查目前值。若仍要結束，請再次選擇保留。
managed-reason-keep_value = 目前值不是裝置要求的值。請檢查下方的值，再次選擇保留以保留該值。

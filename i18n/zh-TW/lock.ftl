# Messages start with "lock-". They are about Tailnet Lock.

lock-title = Tailnet Lock
lock-line = 裝置的簽章
lock-state = 簽章檢查
lock-state-hint = 啟用 Tailnet Lock 後，裝置必須有受信任金鑰的裝置為它簽署，才能連線到其他裝置。單靠控制伺服器無法加入裝置。以下是此裝置所知道的相關資訊。
lock-again = 再次檢查
lock-connect = 只有在帳號已連線時才能得知
lock-on = 開啟
lock-off = 在此裝置上關閉
lock-off-hint = 此裝置不檢查任何簽章。若 tailnet 中已啟用鎖定、但無法載入其資料，tailscaled 也會顯示這個狀態。
lock-unavailable = 此伺服器未提供
lock-unavailable-hint = 控制伺服器沒有向此裝置提供 Tailnet Lock，因此它不檢查任何簽章。Headscale 沒有此鎖定功能。Tailscale 則視方案而定。
lock-unclear = 應用程式無法理解回應

# This device
lock-device = 本裝置
lock-self = 簽章
lock-can-sign = 已簽署，且能為其他裝置簽署
lock-is-signed = 已簽署
lock-locked-out = 未簽署：它無法連到其他裝置
lock-key = 用於簽署的金鑰
lock-key-hint = 此金鑰是公開的。若要讓此裝置能為其他裝置簽署，請把它交給會將其加入受信任金鑰的人。
lock-no-key = 尚無
lock-sign-me = 給受信任裝置的指令
lock-sign-me-hint = 它會為此裝置簽署。請在有受信任金鑰的裝置上執行。

# The trusted keys
lock-keys = 受信任的金鑰
lock-keys-title = 金鑰 { $count }
lock-keys-own = 此裝置的
lock-keys-auth = 授權金鑰的
lock-keys-device = 其他裝置的
lock-keys-votes = 票數：{ $count }

# Devices that are not let in
lock-waiting = 等待簽署
lock-waiting-none = 沒有裝置在等待
lock-not-signer = 此裝置無法為它們簽署
lock-not-signer-hint = 它的金鑰不受信任。「複製」會複製為該裝置簽署的指令。請在有受信任金鑰的裝置上執行。
lock-ask = 簽署…
lock-sign = 簽署
lock-signing = 簽署中…
lock-signed = 「{ $name }」的簽章已被接受
lock-signed-line = 清單會在 tailscaled 得知後變更
lock-refused = 儘管已簽署仍被封鎖
lock-refused-why = 無法在此簽署它們
lock-refused-hint = 這些裝置的簽章不被接受。可能是製作簽章的金鑰已不再受信任、裝置有較新的金鑰，或有人複製了它的金鑰。tailscaled 不會說明是哪一種，所以請先查明。「複製」會複製裝置的金鑰。
lock-more = 未顯示的裝置：{ $count }

# The question
lock-question = 要簽署「{ $name }」嗎？
lock-question-changed = 此裝置不再以這把金鑰等待。請關閉此視窗並重新查看清單。
lock-question-means = 簽章會讓此裝置進入 tailnet。之後它可以連到你的裝置與其他人的裝置，範圍以 tailnet 的規則為限。這無法在此輕易復原。
lock-question-check = 名稱可能是偽造的。請把完整的金鑰與裝置本身上的金鑰比對。

# What is only possible with commands
lock-commands = 其他變更
lock-commands-where = 只能使用 Tailscale 自己的指令
lock-commands-hint = TailSocks 不會開啟或關閉鎖定，也不會變更受信任的金鑰。請使用官方的 Tailscale 程式：在已有或即將有受信任金鑰的裝置上操作。要開啟鎖定，請提供受信任的金鑰。之後它會顯示用於關閉鎖定的密鑰，而且只顯示一次。請將它們保存在安全的地方。TailSocks 永遠不需要它們，所以絕不要在這裡輸入。
lock-init = 開啟鎖定
lock-add = 信任另一把金鑰
lock-remove = 停止信任某把金鑰
lock-disable = 為所有人關閉鎖定

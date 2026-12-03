# Messages start with "aserver-". They are about what only a Headscale has.
aserver-title = 伺服器
aserver-register = 等待中的裝置
aserver-link = 連結或金鑰
aserver-link-info =
    裝置在等待時會顯示它，例如執行「tailscale up」之後。Headscale 對應的指令也可以使用。
    若是 QR 碼，請使用讀取它們的頁面，複製連結，再貼到這裡。TailSocks 絕不會開啟該連結。請只使用你剛從裝置本身看到的連結。
aserver-owner-info = 這台裝置將屬於這位使用者。
aserver-let-in = 讓它加入
aserver-let-in-info = 你會先看到將會發生什麼事。
aserver-refuse = 拒絕
aserver-refuse-info = 裝置無法使用這個金鑰加入 tailnet。它可以用另一個金鑰再次要求。
aserver-needs-029 = 需要 Headscale 0.29 或更新版本。沒有你的同意，裝置無論如何都不會加入。
aserver-asks-server = 伺服器：{ $value }
aserver-asks-link = 連結中的伺服器：{ $value }
aserver-asks-user = 使用者：{ $value }
aserver-asks-key = 金鑰結尾：{ $value }
aserver-device = 裝置：{ $value }
aserver-understood = 我已確認這個連結是屬於這台伺服器的
aserver-keys = API 金鑰
aserver-no-keys = 伺服器沒有顯示任何金鑰
aserver-key-no-end = 伺服器沒有說明何時到期
aserver-key-unsure = TailSocks 無法得知這個設定檔使用哪個金鑰，因此無法在這裡讓任何金鑰到期
aserver-key-create = 新的 API 金鑰
aserver-key-create-info = 供管理伺服器的程式使用。你只會看到這個金鑰一次。
aserver-key-days-info = 經過這段時間後，金鑰就會失效。
aserver-key-valid = 有效 { $days } 天
aserver-key-understood = 我了解這個金鑰可以在伺服器上做任何事
aserver-key-new = 新的 API 金鑰
aserver-key-lost = 視窗已被隱藏，所以 TailSocks 已忘記新金鑰。若它在清單中，請讓它到期並重新建立一個。

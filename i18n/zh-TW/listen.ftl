# Messages start with "listen-".
listen-title = 程式的連接埠
listen-line = 點擊後才會查看
listen-hint = 找出這台電腦上的程式等待連線的 TCP 連接埠，包括只在 localhost 上監聽的：在代理模式下，tailscaled 會把連線轉交給 127.0.0.1。它不會對它們開啟任何連線，也不會變更任何內容。不會尋找 UDP，因此那裡仍可能有可被連到的內容。
listen-reach = 「開放」指的是此帳號的設定所允許的。tailnet 的規則決定哪些裝置能連線。若 Serve 使用相同的連接埠，它們連到的是 Serve 所分享的內容。這對區域網路沒有任何說明。
listen-look = 查看
listen-found = TCP 連接埠：{ $count }
listen-no-program = 不知道是哪個程式
listen-open = 依規則向 tailnet 開放
listen-maybe = 開放，除非傳入連線被封鎖
listen-blocked = 傳入連線已被封鎖
listen-closed = 對 tailnet 關閉
listen-incomplete = 系統不會顯示其他使用者的連接埠

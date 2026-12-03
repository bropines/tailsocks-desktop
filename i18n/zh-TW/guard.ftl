# Messages start with "guard-". They are about the kill switch beside an exit node that is gone.

guard-title = 直接連線
guard-line = 已允許：出口節點無法使用
guard-info = 所選的出口節點無法使用，且 kill switch 已關閉，因此使用這個帳號代理的程式可能會直接連線。開啟 kill switch 後，在出口節點恢復運作之前，它們會被拒絕。
guard-turn-on = 開啟 kill switch
guard-question = 要開啟 { $name } 的 kill switch 嗎？
guard-confirm = 開啟
guard-blocks = 在沒有經過出口節點的路由期間，透過這個帳號代理的連線和名稱查詢都會被拒絕，直到它恢復或你選擇另一個為止。
guard-direct = 先直接連線，直到它恢復
guard-direct-line = 目前不選擇任何節點，它恢復後再次選擇同一個出口節點
guard-direct-info = 使用這個帳號代理的程式之後會直接連線，並顯示這台電腦的位址。出口節點恢復時，TailSocks 會自行再次選擇同一個。你自己選擇出口節點，或停止帳號，就會結束等待。僅在 kill switch 關閉時適用。
guard-direct-go = 直接連線
guard-waiting = 直接連線，直到 { $name } 恢復
guard-waiting-line = 直接連線：等待出口節點
guard-waiting-auto = 自動直接連線：等待出口節點
guard-waiting-ending = 正在重新選擇出口節點
guard-waiting-info = 未選擇出口節點，因此使用這個帳號代理的程式會直接連線。一旦這個出口節點恢復，TailSocks 就會自行再次選擇它；若你開啟 kill switch 或停止帳號，則會立即處理。
guard-return = 立即重新選擇

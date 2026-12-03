# Messages start with "console-".
console-title = 在終端機中使用 Tailscale 指令
console-line = 僅適用於此帳號
console-hint =
    TailSocks 隨附與其相符的 tailscale 程式。這裡會顯示一個以此帳號使用它的指令。TailSocks 只會複製它，絕不會執行。
    此指令適用於 sh、bash、zsh 和 fish。
console-show = 顯示指令…
console-asking = 正在取得路徑…
console-question = 「{ $name }」的指令
console-copy = 複製
console-real = 上方的指令只會顯示狀態。但其他 tailscale 指令會變更此帳號的實際設定，而且 TailSocks 不會事先詢問。例如，它們可以登出帳號、關閉它的出口節點，或讓某些內容可從 tailnet 或網際網路存取。
console-around = 有些指令（例如 netcheck）會自行連線到網際網路。它們不使用代理、出口節點或 Kill Switch。
console-replace = 若要使用其他指令，請取代結尾的「status」。
console-running = 只有在帳號執行時才有效。更新後，或 TailSocks 被移動後，請重新複製。
console-missing = tailscale 程式不在 tailscaled 旁邊。請重新下載整個 TailSocks 套件。
console-windows = Windows 上沒有指令：帳號未執行時，這台電腦的其他使用者可能會代替它回應，並取得你傳送的內容。
console-unknown = TailSocks 不知道此帳號的指令

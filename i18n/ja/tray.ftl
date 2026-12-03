# Messages start with "tray-".
tray-show = TailSocks を開く
tray-tooltip = TailSocks: { $total } 件中 { $connected } 件が接続中{ $problems ->
        [0] { "" }
       *[other] 、問題: { $problems }
    }
tray-tooltip-link = TailSocks: { $state }
tray-link-version = バックグラウンドプログラムのバージョンが異なります
tray-link-failed = バックグラウンドプログラムが動作していません
tray-account = { $name }: { $state }
tray-state-off = オフ
tray-state-starting = 起動中
tray-state-waiting = 動作せず、再試行中
tray-state-failed = 動作していません
tray-state-connected = 接続済み
tray-state-connecting = 接続中
tray-state-disconnected = 切断
tray-state-login = ログインが必要です
tray-state-approval = ネットワーク管理者の承認待ち
tray-state-other = 状態: { $state }
tray-state-problem = { $state }、問題があります
tray-turn-on = オンにする
tray-turn-off = オフにする
tray-connect = 接続
tray-disconnect = 切断
tray-login = ログイン…
tray-exit = 出口ノード: { $name }
tray-exit-none = なし
tray-exit-unknown = 利用不可
tray-exit-offline = { $name }（オフライン）
tray-exit-all = すべての出口ノード…
tray-quit = 終了（アカウントは動作し続けます）
tray-stop-all = すべてのアカウントを停止して終了
tray-stopping = すべてのアカウントを停止中…
tray-error-account = { $name }: トレイメニューで選んだ操作は実行されませんでした。
tray-error-stop = すべてのアカウントを停止できなかったため、TailSocks は終了しませんでした。
tray-error-update = トレイアイコンを更新できなかったため、古い状態が表示されている可能性があります。

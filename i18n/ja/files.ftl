# Messages start with "files-".
files-title = ファイル
files-window = 送信用の専用ウィンドウを開く
files-window-short = 専用ウィンドウ
files-window-title = ファイルを送信
files-window-close = このウィンドウがなくても送信は続きます
files-window-close-info = このウィンドウは閉じても構いません。送信は続きます。TailSocks の「ファイル」ページで確認できます。TailSocks に他のウィンドウがない場合は、トレイに残ります。トレイにアイコンがない場合は終了しますが、送信は止まりません。
files-window-asking = ファイルを引き渡し中…
files-window-asking-info = TailSocks のバックグラウンドプログラムがファイルを受け取っています。応答があり次第、このウィンドウは閉じます。拒否された場合は、その理由がここに表示されます。
files-window-close-now = 待たずに閉じる
files-window-main = TailSocks を開く
files-window-no-account = まだアカウントがありません。先に TailSocks で追加してください。
files-window-notices = TailSocks で未確認のメッセージ: { $count }
files-no-window = このシステムでは送信用の専用ウィンドウを開けなかったため、ここでデバイスを選んでください。
files-last-known = 最後に確認された状態:
files-too-many = 一度に引き渡すファイルが多すぎます: { $count }。このウィンドウで選んでください。
files-drop = ファイルをドロップして送信先を選択
files-old = バックグラウンドプログラムが古すぎます
files-no-taildrop = ファイルの送受信ができません。このウィンドウの上部か設定で入れ替えてください。
files-tab-send = 送信
files-tab-received = 受信
files-tab-history = 履歴

# Sending
files-send-title = ファイルを送信
files-choose = ファイルを選択…
files-choose-hint = { $os ->
        [linux] または、デスクトップが対応していれば、ファイルをこのウィンドウにドラッグしてください。「送信」をクリックするまで何も送られません。
       *[other] または、ファイルをこのウィンドウにドラッグしてください。「送信」をクリックするまで何も送られません。
    }
files-no-dialog = システムのファイルダイアログを開けませんでした。Linux では xdg-desktop-portal または zenity が必要です。ファイルをここにドラッグするか、次のコマンドも使えます: tailsocks send
files-remove = 削除
files-remove-all = すべて削除
files-chosen = 選択中: { $count } 件、{ $size }
files-more = ほか { $count } 件
files-is-folder = フォルダは送信できません。アーカイブを作成して送信してください。
files-missing = そのようなファイルはありません。
files-not-regular = 通常のファイルではありません。
files-unreadable = 読み取れません。
files-device = 送信先のデバイス
files-no-files = ファイルを選択してください。
files-no-device = デバイスを選択してください。
files-bad-files = 送信できないファイルを削除してください。
files-device-gone = 選択したデバイスは一覧にありません。
files-outdated = TailSocks のバックグラウンドプログラムに接続できません。
files-offline = オフライン
files-other-user = 他のユーザーのデバイスで、ネットワークのルールで許可されていません
files-not-allowed = このネットワークでは Taildrop がオフです
files-no-taildrop-there = このデバイスでは Taildrop を使えません
files-not-ready = このアカウントは接続されていません
files-send = 送信
files-send-to = { $name } に送信

# What is or was sent
files-sends-title = 送信したファイル
files-to = 宛先: { $name }
files-queued = 待機中
files-sending = 送信中
files-finishing = デバイスが保存中
files-busy = デバイスがビジー
files-busy-info = デバイスは、同じ名前のファイルの以前の転送でまだ処理中です。TailSocks は再試行します。
files-error-busy = デバイスが拒否しました: 以前の転送が開いたままです
files-error-busy-info = デバイスには、同じ名前のファイルの以前の転送がまだ開いたままなので、今回の転送を拒否しました。数時間続くことがあります。別の名前で送信するか、そのデバイスで Tailscale または TailSocks を再起動してからもう一度試してください。
files-error-maybe-there = すでに届いている可能性があります。先にデバイスを確認してください。
files-error-maybe-there-info = デバイスには、同じ名前のファイルの以前の転送がまだ開いたままで、そのファイル全体がすでに届いている可能性があります。そのため、この転送は自動では再試行されません。先にデバイスを確認してください。
files-done = 送信済み
files-failed = 未送信
files-canceled = キャンセル済み
files-unknown = 状態不明
files-cancel = キャンセル
files-retry = もう一度試す
files-progress = { $size } 中 { $done }
files-speed = { $speed }/s

# Receiving
files-problem-line = 受信ファイルの問題: { $reason }
files-folder = フォルダ
files-folder-other = 別のフォルダ
files-folder-default = 既定のフォルダ
files-folder-unknown = 不明
files-folder-change = 変更…
files-folder-own = 既定を使う
files-folder-open = フォルダを開く
files-waiting = { $count ->
        [one] { $count } 件のファイルを受信しましたが、まだフォルダにありません。安全に保持されており、TailSocks が再試行します。
       *[other] { $count } 件のファイルを受信しましたが、まだフォルダにありません。安全に保持されており、TailSocks が再試行します。
    }
files-problem = 受信ファイルに問題があります。すでに届いたものは安全です。
files-from = 送信元: { $name }
files-stalled = 何も届いていません
files-none = まだ受信したファイルはありません
files-not-received = 未受信
files-saved-as = { $name } として保存
files-open = 開く
files-show = フォルダで表示
files-moved = ファイルはもうありません: { $path }
files-no-folder-yet = フォルダがありません。最初のファイルが届いたときに既定のフォルダが作成されます。

# Sizes and times
files-size-b = { $n } B
files-size-kb = { $n } kB
files-size-mb = { $n } MB
files-size-gb = { $n } GB
files-ago-now = たった今
files-ago-minutes = { $n } 分前
files-ago-hours = { $n } 時間前
files-ago-days = { $n ->
        [one] { $n } 日前
       *[other] { $n } 日前
    }
files-settings-taildrop = Taildrop の設定
files-settings-drive = Taildrive の設定

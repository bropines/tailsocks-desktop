# Messages start with "accounts-".

accounts-several = すべてのアカウントを同時に接続できます。
accounts-buttons = 「切断」は tailnet から離れますが、プロキシは動作し続けます。「停止」はプロキシも終了し、ログインは維持されます。
accounts-choose = 他のページに表示
accounts-chosen = 他のページに表示中
accounts-choose-exit = エグジットノードを選択
accounts-settings = アカウント設定
accounts-more = その他の操作：{ $name }
accounts-failed = アカウントに対してこの操作を実行できませんでした

accounts-state-stopped = 停止中
accounts-state-starting = 起動中…
accounts-state-waiting = 問題が発生しました。まもなく再起動します。
accounts-state-failed = 動作しておらず、自動では再起動しません
accounts-state-no-state = コントロールサーバーを待っています。長くかかる場合は、もう一度ログインしてください。
accounts-state-needs-login = ログインが必要です
accounts-state-needs-approval = tailnet の管理者がこのデバイスを承認するのを待っています
accounts-state-disconnected = 切断
accounts-state-connecting = 接続中…
accounts-state-connected = 接続済み
accounts-state-other-user = このコンピューターの別のユーザーが使用中です
accounts-state-unknown = 不明な状態：{ $state }
accounts-last-known = 最後に判明していた状態：{ $state }

accounts-start = 開始
accounts-start-hint = このアカウントとそのプロキシを開始します
accounts-stop = 停止
accounts-stop-hint = このアカウントとそのプロキシを終了します。ログインは維持されます。
accounts-connect = 接続
accounts-connect-hint = tailnet に接続します
accounts-disconnect = 切断
accounts-disconnect-hint = tailnet から切断します。プロキシは動作し続けますが、tailnet には到達できません。

accounts-direct = ログインするまで、プログラムは直接接続します
accounts-login-direct = ログインしていません。ログインするまで、このアカウントのプロキシを使うプログラムは、Tailscale を使わずに直接接続します。これを防ぐには、アカウントを停止してください。
accounts-login = ログイン
accounts-login-hint = ブラウザーでログインするためのリンクを取得します
accounts-login-sent = コントロールサーバーを待っています…
accounts-open-browser = ブラウザーで開く
accounts-new-link = 新しいリンクを取得
accounts-new-link-title = “{ $name }” の新しいリンクを取得しますか？
accounts-new-link-text = 進行中のログインが中断され、そのリンクが使えなくなることがあります。
accounts-with-key = 認証キーでログイン
accounts-key-hint = TailSocks はキーを 1 回だけ使用し、保存しません。

accounts-socks = SOCKS5
accounts-http = HTTP
accounts-copy = コピー
accounts-copied = コピーしました
accounts-close = 閉じる
accounts-cancel = キャンセル

accounts-add = アカウントを追加
accounts-new = 新しいアカウント
accounts-name = 名前
accounts-own-server = 独自のサーバー（Headscale など）
accounts-server-address = コントロールサーバーのアドレス（http:// または https://）
accounts-more-options = 詳細設定
accounts-with-proxy = コントロールサーバー用のプロキシを選択済み
accounts-add-start = 追加して開始
accounts-unclear-answer = アカウントが追加されたか確実ではありません。応答を読み取れません：

accounts-remove = 削除…
accounts-remove-title = “{ $name }” を削除しますか？
accounts-remove-keys = このコンピューターがアカウントのキーを削除します。これは元に戻せません：このアカウントをここで再び使うには、追加して新しいデバイスとしてログインする必要があります。
accounts-remove-device = このデバイスは、そちらで削除するまで（たとえばコントロールサーバーの管理パネルで）tailnet に残ります。
accounts-remove-stop-first = 削除できるのは停止中のアカウントのみです。先に停止してください。
accounts-remove-now = 削除

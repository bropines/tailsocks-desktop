# Messages start with "listen-".
listen-title = プログラムのポート
listen-line = クリックしたときのみ調べます
listen-hint = このコンピューター上のプログラムが接続を待っている TCP ポートを探します。localhost だけで待っているものも含みます。プロキシモードでは、tailscaled は接続を 127.0.0.1 に渡します。接続は開かず、何も変更しません。UDP は調べないため、そこに到達可能なものが残っている場合があります。
listen-reach = “開放” は、このアカウントの設定が許すものです。どのデバイスが接続できるかは、tailnet のルールが決めます。Serve が同じポートを使っている場合は、代わりに Serve が共有しているものに到達します。ローカルネットワークについては何も示しません。
listen-look = 調べる
listen-found = TCP ポート: { $count }
listen-no-program = プログラム不明
listen-open = ルールに従って tailnet に開放
listen-maybe = 開放（受信接続がブロックされていない場合）
listen-blocked = 受信接続がブロックされています
listen-closed = tailnet に対して閉じています
listen-incomplete = システムは他のユーザーのポートを表示しません

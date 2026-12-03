# Messages start with "diag-".
diag-title = 診断
diag-tab-state = 状態
diag-tab-logs = ログ
diag-tab-report = レポート
diag-close = 閉じる
diag-no-service = バックグラウンドプログラムに接続できません
diag-needs-service = この操作には TailSocks のバックグラウンドプログラムが必要ですが、接続できません。
diag-old-service = 実行中の TailSocks のバックグラウンドプログラムがこのウィンドウより古く、まだこの機能に対応していない可能性があります。その場合は入れ替えてください。ボタンはこのウィンドウの上部か、設定の「TailSocks について」にあります。

diag-warnings = 警告
diag-warnings-none = Tailscale は問題を報告していません
diag-warnings-unknown = 実行中のアカウントがありません
diag-health-last-known = 最後に確認された警告
diag-since-now = 1 分未満
diag-since-minutes = { $count ->
        [one] { $count } 分間
       *[other] { $count } 分間
    }
diag-since-hours = { $count ->
        [one] { $count } 時間
       *[other] { $count } 時間
    }
diag-since-days = { $count ->
        [one] { $count } 日間
       *[other] { $count } 日間
    }

diag-checks = セットアップ
diag-checks-hint = チェックは確認するだけです。何も変更せず、何も送信しません。
diag-checks-again = もう一度チェック
diag-checks-fine = 問題なし
diag-checks-fine-count = 正常: { $count }
diag-checks-problems = 問題: { $count }
diag-checks-unknown = 不明: { $count }

diag-report = レポート
diag-report-line = コピーする前に内容を確認できます
diag-report-hint = バージョン、状態、設定 (はい・いいえと件数のみ)、チェック結果、ログの最後の行が含まれます。個人情報は含まれません。コピーする前にすべて確認できます。TailSocks はこれをどこにも送信しません。
diag-report-make = レポートを作成
diag-report-read = TailSocks はすべての個人情報を見分けられるわけではありません。共有する前にレポートを読んで確認してください。
diag-report-copy = コピー

diag-log-service = バックグラウンドプログラム
diag-log-search = 検索
diag-log-pause = 一時停止
diag-log-continue = 再開
diag-log-about = コピーと保存
diag-log-hide = 個人情報を隠す
diag-log-hide-hint = 個人情報は、ここ、検索、コピーや保存の内容で隠されます。ノードキー、ログインリンク、メールアドレス、tailnet 名、このコンピューターとそのユーザーの名前、パブリック IP アドレスが対象です。100.64.0.0/10 などのローカルなものは残ります。その他の個人情報が残ることもあります。ログイン用のキーとパスワードは常に隠されます。
diag-log-not-hidden = 個人情報がここに表示され、コピーやファイルにも含まれます。
diag-log-copy = 選択した行をコピー
diag-log-copy-all = 表示中の行をコピー
diag-log-copy-hint = 行をクリックすると選択できます。Shift を押しながらクリックすると、そこまでの表示中の行がすべて選択されます。何も選択していない場合は、表示中のすべての行がコピーされます。保存ではログ全体が対象です。
diag-log-save = 保存…
diag-log-older = 古い行を読み込む
diag-log-many = 行が非常に多い場合、このページには最新の行だけが残ります。すべての行はファイルに残ります。
diag-log-gap = 読み取れる前に削除された行があります。
diag-log-old = 新しい行がある可能性があります: バックグラウンドプログラムに接続できません。
diag-log-loading = ログを読み込み中…
diag-log-no-layer = バックグラウンドプログラムに接続できません
diag-log-no-layer-line = ログはバックグラウンドプログラムが読みます。応答があると行が表示されます。
diag-log-failed = ログを読み取れません
diag-log-again = TailSocks は数秒ごとに再試行します。
diag-log-empty = このログは空です
diag-log-empty-line = 新しい行は自動的にここに表示されます。
diag-log-filtered = フィルターによりすべての行が非表示です
diag-log-loaded = 読み込んだ行: { $count }
diag-log-reset = リセット
diag-level-all = すべての行
diag-level-warnings = 警告とエラー
diag-level-errors = エラー
diag-level-hint = レベルは単語から推測しています。レベルが不明な行は常に表示されます。
diag-save-path = ログ全体をこのファイルに保存 (フルパス):
diag-save-replace = すでにあるファイルを置き換える
diag-save = 保存
diag-saved = 保存しました: { $path }

# The warnings of tailscaled, as on Android.
diag-health-no-derp-connection = リレーに接続できません
diag-health-no-derp-home = リレーに接続できません
diag-health-derp-timed-out = リレーが応答しません
diag-health-derp-region-error = リレーのリージョンを利用できません
diag-health-not-in-map-poll = コーディネーションサーバーに到達できません
diag-health-mapresponse-timeout = コーディネーションサーバーが応答しません
diag-health-tls-connection-failed = セキュア接続に失敗しました
diag-health-network-status = ネットワークがありません
diag-health-no-udp4-bind = UDP を利用できません
diag-health-magicsock-receive-func-error = ネットワークエラー
diag-health-login-state = サインインが必要です
diag-health-tailsocks-login-unconfirmed = ログインサーバーがログインを確認していません
diag-health-dns-forward-failing = Tailscale DNS が応答しません
diag-health-local-log-config-error = ネットワークがログを要求しています
diag-health-local-log-config-error-text = このネットワークは、デバイスにログのアップロードを要求しています。TailSocks はそれを一切行わないため、tailscaled は切断されます。ネットワークの管理者は、ネットワークフローログをオフにできます。
diag-health-tailsocks-exit-guard = キルスイッチが通信をブロックしています
diag-health-tailsocks-exit-guard-text = 選択した出口ノードを経由する経路がないため、TailSocks は出口ノードを迂回する通信をブロックしています。接続中にこれが表示された場合は、少し待ってください。表示が続く場合は、別の出口ノードを選ぶか、オフにしてください。出口ノードを使わないと、ウェブサイトにはこのデバイスのアドレスが見えます。
diag-health-tailsocks-exit-guard-dns = DNS リクエストが直接送られています
diag-health-tailsocks-exit-guard-dns-text = DNS が出口ノード経由で動作しなかったため、許可されていた通りに TailSocks はこのデバイスから問い合わせました。DNS サーバーにはサイト名とこのデバイスのアドレスが見えます。サイトへの接続が出口ノードを迂回することはありません。

# The checks. A Go test compares these with go/internal/doctor/findings.go.
diag-check-check-not-finished = このチェックは時間内に完了しませんでした。
diag-check-check-not-finished-advice = もう一度試してください。ディスクかネットワークフォルダが応答していない可能性があります。
diag-check-check-failed = このチェックは失敗しました: { $reason }
diag-check-layer-ok = TailSocks のバックグラウンドプログラムは、このプログラムと同じバージョン番号です ({ $version })。
diag-check-layer-old = 実行中の TailSocks のバックグラウンドプログラム ({ $version }) は、このプログラム ({ $client }) より古いです。
diag-check-layer-old-advice = TailSocks ウィンドウ上部の「入れ替える」をクリックしてください。tailscaled またはその起動設定が変わっている場合、実行中のアカウントは一度再起動し、接続が一瞬切れます。
diag-check-layer-new = このプログラム ({ $client }) は、実行中の TailSocks のバックグラウンドプログラム ({ $version }) より古いです。
diag-check-layer-new-advice = このプログラムの新しいバージョンを起動してください。
diag-check-layer-unknown = バージョンを比較できません。バックグラウンドプログラム: { $version }、このプログラム: { $client }
diag-check-tailscaled-ok = TailSocks の tailscaled があります ({ $version })。
diag-check-tailscaled-missing = tailscaled がありません: { $path }
diag-check-tailscaled-missing-advice = TailSocks を再インストールしてください。
diag-check-tailscaled-other = TailSocks のそばにある tailscaled は TailSocks 用ではありません ({ $version })。キルスイッチに対応していません。
diag-check-tailscaled-other-advice = TailSocks を再インストールしてください。
diag-check-tailscaled-version = tailscaled のバージョンは { $version } ですが、TailSocks には { $wanted } が必要です。
diag-check-tailscaled-version-advice = TailSocks を再インストールしてください。
diag-check-tailscaled-unknown = tailscaled のバージョンが不明です: { $reason }
diag-check-daemon-ok = 実行中の tailscaled は正しいバージョンです ({ $version })。
diag-check-daemon-other = 実行中の tailscaled は TailSocks 用ではありません ({ $version })。キルスイッチに対応していません。
diag-check-daemon-other-advice = このアカウントを停止してから再度開始してください。プロキシ経由の接続は終了します。
diag-check-daemon-version = 実行中の tailscaled のバージョンはまだ { $version } で、{ $wanted } ではありません。
diag-check-daemon-version-advice = このアカウントを停止してから再度開始してください。プロキシ経由の接続は終了します。
diag-check-daemon-unknown = 実行中の tailscaled のバージョンが不明です: { $reason }
diag-check-rights-ok = データフォルダを開けるのはあなただけです。
diag-check-rights-open = あなた以外にも権限があります: { $path }。このコンピューターの他のユーザーが、そこの内容を見たり変更したりできる可能性があります。
diag-check-rights-open-advice = データフォルダを開けるのを自分だけに制限してください。
diag-check-rights-owner = これは別のユーザーのものです: { $path }
diag-check-rights-owner-advice = 自分を所有者にしてください。管理者として起動した後に起こります。
diag-check-rights-unknown = データフォルダを誰が開けるか不明です: { $reason }
diag-check-write-ok = データフォルダの権限で書き込みできます。
diag-check-write-no = TailSocks は { $path } に書き込めない可能性があります
diag-check-write-no-advice = 自分に書き込みを許可し、ディスクが読み取り専用でないことを確認してください。
diag-check-write-unknown = TailSocks がデータフォルダに書き込めるか不明です: { $reason }
diag-check-space-ok = データフォルダの空き容量は { $free } MB です。
diag-check-space-low = データフォルダの空き容量は { $free } MB しかありません。空きがないと、設定とキーを保存できません。
diag-check-space-low-advice = 空き容量を確保してください。
diag-check-space-unknown = 空き容量が不明です: { $reason }
diag-check-place-ok = データフォルダはローカルディスクにあり、OneDrive や iCloud Drive の既知のフォルダ内にはありません。
diag-check-place-network = データフォルダはネットワークフォルダ ({ $name }) にあります。設定とキーが失われる可能性があります。
diag-check-place-network-advice = TailSocks の実行中は何も移動しないでください。先にアカウントごとオフにしてください。
diag-check-place-cloud = データフォルダは { $name } にあります。キーがコピーされますが、2 台のコンピューターが同じキーを使ってはいけません。
diag-check-place-cloud-advice = TailSocks の実行中は何も移動しないでください。先にアカウントごとオフにしてください。
diag-check-place-unknown = データフォルダがローカルディスクにあるか不明です: { $reason }
diag-check-ports-unknown = どのポートが使用中か不明です: { $reason }
diag-check-port-ours = アカウントの tailscaled がポート { $port } を使用しています。
diag-check-port-free = ポート { $port } は空いています。
diag-check-port-others-unknown = あなたのプログラムはポート { $port } を使用していません。他のユーザーのプログラムが使用しているかは、システムからは分かりません。
diag-check-port-others-unknown-advice = 使用している場合は、アカウントの開始時にその旨が表示されます。
diag-check-port-missing = tailscaled は実行中ですが、そのポート { $port } で待ち受けているものがありません。
diag-check-port-missing-advice = 起動したばかりでなければ、ログを確認してください。
diag-check-port-busy = 別のプログラムがポート { $port } を使用しています: { $process }
diag-check-port-busy-advice = そのプログラムを終了してください。それまでこのアカウントは開始できない可能性があります。
diag-check-port-busy-unknown = 別のプログラムがポート { $port } を使用しています。名前は不明です。
diag-check-port-busy-unknown-advice = 別のユーザーのものかもしれません。終了するまで、このアカウントは開始できない可能性があります。
diag-check-port-user-unknown = ポート { $port } は使用中です。このアカウントの tailscaled によるものかは不明です。
diag-check-port-account-unknown = アカウントの tailscaled が不明なため、誰がポート { $port } を使うべきか不明です: { $reason }
diag-check-tailscale-none = 他の Tailscale クライアントは見つかりません。
diag-check-tailscale-installed = 別の Tailscale クライアントがインストールされていますが、実行されていません: { $what }
diag-check-tailscale-running = 別の Tailscale クライアントが実行中です: { $what }。両方を同時に使えます。
diag-check-tailscale-running-advice = このコンピューターが、似た名前で同じネットワークに 2 回現れることがあります。他のクライアントが出口ノードや他のネットワークへのルートを使っている場合、TailSocks の接続もそれらを経由します。
diag-check-tailscale-unclear = この tailscaled が TailSocks のものか不明です: { $what }。{ $reason }
diag-check-tailscale-unknown = 他の Tailscale クライアントが実行中か不明です: { $reason }
diag-check-netbird-running = NetBird が実行中です: { $what }。TailSocks はその横で動作します。
diag-check-netbird-running-advice = どちらも 100.64.0.0/10 のアドレスを使う可能性があります。キルスイッチが有効だと、設定のキルスイッチでそのネットワークを許可しない限り、TailSocks は NetBird のアドレスを拒否します。
diag-check-clock-maybe-wrong = tailscaled によると、サーバーの証明書が現在の時刻では有効ではありません。このコンピューターの時計が間違っている可能性があります。
diag-check-clock-maybe-wrong-advice = 日付、時刻、タイムゾーンを確認してください。
diag-check-byedpi-ok = このパッケージの ByeDPI があります。
diag-check-byedpi-missing = アカウントがこのパッケージの ByeDPI を使用していますが、見つからないか実行できません。ないとアカウントは開始しません。
diag-check-byedpi-missing-advice = TailSocks を再インストールしてください。このパッケージに ByeDPI がない場合は、アカウントの設定でそのプログラムを選ぶか、ByeDPI をオフにしてください。
diag-check-share-ok = 他のデバイスが使える共有フォルダ: { $count }。誰が読み取りや変更をできるかはネットワークのルールが決めます。
diag-check-share-shields = フォルダは共有されていますが、アカウントが受信接続をブロックしているため、誰もアクセスできません。
diag-check-share-problem = フォルダの共有はオンですが、共有されているものがありません: { $reason }
diag-check-share-problem-advice = 共有フォルダのページに、できることが表示されています。
diag-check-share-folder = なくなった、または使えない共有フォルダ: { $count }
diag-check-share-folder-advice = 元に戻すか、共有フォルダから削除してください。
diag-check-share-new = 別のプログラムが追加または変更したフォルダ: { $count }。共有されていません。
diag-check-share-new-advice = 共有フォルダのページで確認してください。そこで承認するか、削除してください。
diag-check-lan-open = プロキシはローカルネットワークの次のアドレスに公開されています: { $addresses }。そこにいる全員が接続できますが、パスワードが必要です。パスワードは暗号化されずに送信されます。
diag-check-lan-closed = プロキシは { $address } でローカルネットワークに公開されていません: { $reason }
diag-check-lan-closed-advice = 意図したネットワークであれば、プロキシの設定でアドレスをもう一度公開してください。このコンピューター上では引き続き動作します。
diag-check-lan-unknown = プロキシが { $address } でローカルネットワークに公開されているか不明です。
diag-check-lan-problem = ローカルネットワークからのアクセスに問題があります: { $reason }
diag-check-lan-problem-advice = 解決するまで、プロキシの設定で閉じておいてください。
diag-check-dpi-both = アカウントで ByeDPI がオンで、このプログラムも接続を変更してブロックを回避しています: { $what }。両方使うと接続が壊れることがあります。
diag-check-dpi-both-advice = コントロールサーバーに到達できない場合は、どちらかをオフにしてください。
diag-check-dpi-other = このプログラムは接続を変更してブロックを回避しています: { $what }。ByeDPI はすべてのアカウントでオフなので、互いに干渉しません。
diag-check-dpi-unknown = アカウントで ByeDPI がオンです。zapret や GoodbyeDPI など、別のプログラムも接続を変更しているか不明です: { $reason }

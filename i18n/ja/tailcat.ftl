# Messages start with "tailcat-". Ports are text, so that no language writes
# them like an amount.
tailcat-title = TailCat
tailcat-about = TailCat は、アカウントなしで 2 台のコンピューターを接続します。クライアントは、TailCat サーバーのポートをここで使えるようにするか、SOCKS5 プロキシでサーバーを経由します。サーバーのアドレスは秘密です。サーバーが誰でも受け入れる設定の場合、アドレスを知っている人は、サーバーが新しいアドレスになるまで使えます。この通信は、すべてのアカウント、出口ノード、キルスイッチの外側を通ります。システムのプロキシはリレーには使われることがありますが、直接接続には使われません。UDP には対応しておらず、TailCat は TUN と併用して起動しません。
tailcat-row = オン: { $count } 件中 { $on } 件
tailcat-row-none = トンネルなし
tailcat-tunnels = トンネル
tailcat-none = まだトンネルがありません
tailcat-none-line = 相手のコンピューターで TailCat サーバーを起動し、そのアドレスをここに追加してください。
tailcat-add = トンネルを追加
tailcat-gone = このトンネルはもう存在しません。
tailcat-unknown = バックグラウンドプログラムが古く、TailCat に対応していません。

# The state
tailcat-state = 状態
tailcat-state-offline = 現在は不明
tailcat-state-stopped = 停止中
tailcat-state-starting = 接続中…
tailcat-state-silent = 実行中ですが、状態を報告していません
tailcat-state-connected = 接続済み
tailcat-state-direct = 直接接続済み、{ $ms } ms
tailcat-state-relay = リレー経由で接続済み、{ $ms } ms
tailcat-state-no-answer = 応答がありません。サーバーがオフか、このキーを認識していない可能性があります
tailcat-state-waiting = 終了、再開待ち
tailcat-state-ask = 停止中、あなたの回答待ち
tailcat-state-failed = 失敗
tailcat-state-other = 不明な状態: { $state }
tailcat-start = 開始…
tailcat-stop = 停止
tailcat-give-up = 後でも開始しない
tailcat-give-up-line = まだオンになっています
tailcat-stop-first = 先に停止してください

# One tunnel
tailcat-here = このコンピューター
tailcat-to = サーバーの { $to } へ
tailcat-socks = SOCKS5 プロキシ
tailcat-socks-info = プロキシのアドレスをユーザー名とパスワードとともにコピーします。ホストが「server.tailcat」ならサーバー自身です。それ以外のアドレスには、出口ノードであるサーバーが必要です。このコンピューターが、トンネルの外側でそれらの名前を解決します。UDP には対応していません。
tailcat-server = サーバー
tailcat-address = サーバーのアドレス
tailcat-address-info = アドレスは「tc」で始まります。秘密なので表示されません。TailSocks は、あなただけが読めるファイルに保存します。
tailcat-key = このクライアントのキー
tailcat-key-info = この公開キーを、サーバーの許可クライアント一覧に追加してください。そうすれば、アドレスを知っている他の人は接続できません。トンネルごとに専用のキーがあります。
tailcat-relay = リレー
tailcat-relay-forget = 忘れる
tailcat-change = 設定
tailcat-change-do = 変更…
tailcat-remove = トンネルを削除
tailcat-remove-do = 削除…

# The form
tailcat-form-title = トンネル
tailcat-form-name = 名前
tailcat-form-keep = 空欄のままにすると、古い値を保持します
tailcat-form-forwards = ポート
tailcat-form-forwards-info = 「8080」は、サーバーのポート 8080 をここで 127.0.0.1:8080 として使えるようにします。「18080:80」は、ここのポート 18080 をサーバーのポート 80 に使います。「3001:192.168.1.5:3001」には、出口ノードであるサーバーが必要です。複数指定するにはカンマで区切ります。このコンピューターのすべてのプログラムとすべてのユーザーが、パスワードなしでこれらのポートを使えます。ポートは自動では変わらず、tailnet のデバイスには閉じています。
tailcat-form-socks = SOCKS5 ポート
tailcat-form-socks-info = 省略可。サーバーを経由する 127.0.0.1 のプロキシです。TailSocks は必ずユーザー名とパスワードを設定します。
tailcat-form-port = SOCKS5 ポートは 1 から 65535 の数字です
tailcat-form-no-name = 名前を入力してください
tailcat-form-no-address = サーバーのアドレスを入力してください
tailcat-form-no-ports = ポートまたは SOCKS5 ポートを入力してください
tailcat-form-save-title = 保存しても開始はされません
tailcat-form-save = 保存

# Questions
tailcat-ask-start = 「{ $name }」を開始しますか?
tailcat-start-yes = 開始
tailcat-plan-forward = このコンピューターの { $from } が、サーバーの { $to } につながります。
tailcat-plan-users = このコンピューターのすべてのプログラムとすべてのユーザーが、パスワードなしでこれらのポートを使えます。
tailcat-plan-socks = SOCKS5 プロキシ { $address } がサーバーにつながります。それが出口ノードの場合、プロキシはその背後のすべてにも到達します。パスワードが必要です。このコンピューターが、トンネルの外側でサイトの名前を解決します。
tailcat-plan-outside = この通信は、すべてのアカウント、出口ノード、キルスイッチの外側を通ります。
tailcat-plan-protected = これらのアカウントのキルスイッチはオンです。またはオンかどうか不明です: { $names }。キルスイッチはこのトンネルを保護しません。
tailcat-plan-site = リレーはまだ不明です。TailSocks はまず https://{ $site } に問い合わせます。サイトにはこのコンピューターの実際のアドレスが見えます。その後、リレーが分かります。
tailcat-plan-relay = リレー: { $relays }
tailcat-plan-sees = リレーにはこのコンピューターの実際のアドレスが見え、通信を運べますが、内容は読めません。直接接続では、相手のコンピューターにも実際のアドレスが見えます。
tailcat-plan-insecure = TLS はこのリレーが本物かを確認しないため、途中の誰かがなりすませます。リレーが自分のものである場合にのみ使ってください。
tailcat-plan-proxy = システムのプロキシ { $proxy } は、リレーとその検索には使われることがありますが、直接接続には使われません。
tailcat-ask-remove = このトンネルを削除しますか?
tailcat-ask-remove-text = アドレス、キー、パスワードがこのコンピューターから削除されます。元に戻せません。
tailcat-remove-yes = 削除する

# A server
tailcat-form-kind = このコンピューターは
tailcat-form-client = クライアント
tailcat-form-server = サーバー
tailcat-form-targets = 共有するポート
tailcat-form-targets-info = クライアントは、このコンピューターの 127.0.0.1 のこれらの TCP ポートにだけアクセスできます。例: 「22, 8080」。TailSocks のプロキシとトンネルは共有できません。クライアントが出口ノード経由も含めてあなたのネットワークに入れてしまうためです。
tailcat-form-no-targets = ポートを 1 つ以上入力してください
tailcat-form-access = 接続できる人
tailcat-form-access-info = キーを登録した場合、アドレスだけでは接続できません。リストが空だと誰も接続できず、サーバーは起動しません。
tailcat-form-listed = 登録したキー
tailcat-form-anyone = 誰でも
tailcat-form-keys = クライアントのキー
tailcat-form-keys-info = 公開キーは「nodekey:」で始まります。TailSocks は各クライアントのトンネルのページに表示します。複数指定するにはカンマで区切ります。
tailcat-for-clients = クライアント向け
tailcat-targets = 共有ポート
tailcat-who = 接続できる人
tailcat-who-listed = 登録したキーを持つクライアントのみ。キー: { $count }
tailcat-who-anyone = アドレスを知っている人は誰でも
tailcat-own-address = クライアント用アドレス
tailcat-own-address-info = アドレスは秘密なので表示されません。接続させたい人にだけ渡してください。別のアドレスを作成するまで有効です。
tailcat-no-address = まだアドレスがありません
tailcat-new-address = 別のアドレス
tailcat-create = 作成…
tailcat-create-yes = アドレスを作成
tailcat-state-no-client = 実行中、まだ接続なし
tailcat-state-serving = 実行中、開いている接続: { $count }
tailcat-plan-targets = インターネット上の他のコンピューターは、このコンピューターのこれらのポートにだけアクセスでき、他にはアクセスできません: { $targets }
tailcat-ask-create = アドレスを作成しますか?
tailcat-ask-create-site = TailSocks は https://tailcat.dev にリレーを問い合わせ、次に各リレーに応答時間を問い合わせます。すべてのリレーにこのコンピューターの実際のアドレスが見えます。最も速いものがこのサーバーのリレーになります。この一部にはシステムのプロキシが使われることがあります。
tailcat-ask-create-old = サーバーにすでにアドレスがある場合、それは使えなくなります。キーを登録したクライアントも同様です。サーバーを起動するまで、何も共有されません。
tailcat-ask-anyone = アドレスを知っている人は誰でも接続できるようにしますか?
tailcat-ask-anyone-text = アドレスを入手した全員が、このコンピューターのこれらのポートを使えます: { $ports }。他の誰かがアドレスを転送した相手も含まれます。別のアドレスを作成するまで、アドレスは有効です。
tailcat-anyone-yes = 誰でも接続できるようにする

# On the other pages
tailcat-waits = TailCat: 「{ $name }」があなたの回答を待っています
tailcat-waits-text = このトンネルは実行されていません。許可した後に、キルスイッチやリレーなど、何かが変わりました。いま開始すると何が起きるかを確認してください。
tailcat-waits-show = トンネルを開く
tailcat-to-udp = UDP、サーバーの { $to } へ
tailcat-form-udp-forwards = UDP ポート
tailcat-form-udp-forwards-info = 省略可。上のポートと同じ書き方で UDP 用です。例: DNS には「5353:53」。UDP ポートは TCP ポートと同じ番号でも構いません。サーバーが共有しているかどうかはここでは分かりません。共有していなければ何も返ってきません。
tailcat-plan-forward-udp = UDP: このコンピューターの { $from } はサーバーの { $to } につながります。
tailcat-form-udp-targets = 共有する UDP ポート
tailcat-form-udp-targets-info = 省略可。このコンピューターの 127.0.0.1 の UDP ポート。例:「53, 51820」。TCP ポートと同じ規則が適用されます。
tailcat-udp-targets = 共有中の UDP ポート
tailcat-plan-udp-targets = インターネット上の他のコンピューターが、このコンピューターの次の UDP ポートに届くようになります: { $targets }

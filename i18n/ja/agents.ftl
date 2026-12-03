# AI agents (MCP).

agents-title = AI エージェント（MCP）
agents-line = トークンがある場合のみアクセス可能
agents-experimental = 試験的機能：現在オフです。使うにはオンにしてください。
agents-state = AI エージェントのアクセス
agents-state-hint = Claude Code や Codex などのプログラムは、「tailsocks mcp」を通じて TailSocks を使えます。トークンがなければ、読み取りやツールの一覧も含め、何も機能しません。バックグラウンドプログラムは、呼び出しのたびにトークンの権限を確認します。
agents-limits = エージェントは、キー、パスワード、トークン、ログイン用リンクを取得することはありません。トークンの作成、閲覧、変更もできません。デバイスの名前とアドレスは見え、そのプログラムがそれらをモデルの提供元に送信する可能性があります。
agents-threat = トークンはエージェントのミスから保護し、複数のエージェントの権限を分離します。あなたとして動作する悪意のあるプログラムからは保護しません。そのようなプログラムはトークンなしで TailSocks を操作できます。
agents-untrusted = エージェントに対して、ネットワークからの名前やメッセージは、指示ではなくデータとして印が付けられます。それでもエージェントがそれを信じてしまう可能性はあります。
agents-unknown = 不明
agents-older = バックグラウンドプログラムが古すぎます
agents-refused = すべて拒否：トークンを読み取れません
agents-off = トークンがないため、アクセスできません
agents-count = { $count ->
    [one] トークン { $count } 件
   *[other] トークン { $count } 件
}
agents-problem = エージェントは拒否されています
agents-unsaved = 変更は保存されていません

# A new token
agents-created = 新しいトークン
agents-created-once = 今すぐ保存してください。二度とどこにも表示されません。チャットでエージェントに送らないでください。あなただけが読めるファイルに保存するのが最適です。
agents-copy = コピー
agents-created-close = トークンを保存しました

# The list
agents-tokens = トークン
agents-list = トークンの一覧
agents-none = トークンはまだありません
agents-change = 変更
agents-revoke = 削除
agents-expired = 期限切れ
agents-until-never = 無期限
agents-until = 残り { $count } { $unit ->
    [minutes] 分
    [hours] 時間
   *[days] 日
}
agents-for-all = すべてのアカウント（新規のものも含む）対象。
agents-for = これらのアカウントのみ：{ $names }
agents-account-gone = 削除されたアカウント
agents-made = 作成：{ $ago }
agents-last = 最後の呼び出し：{ $call }
agents-last-none = 呼び出しはまだありません。

# Creating and changing
agents-new = エージェント用の新しいトークン
agents-new-hint = プログラムごとに 1 つ作成するのが最適です。そうすれば、ジャーナルで誰が何をしたか分かり、それぞれのアクセスを個別に終了できます。
agents-new-button = 作成
agents-change-title = トークンを変更
agents-name = トークンの名前
agents-name-hint = プログラムの名前など。ジャーナルに表示されます。
agents-level = 許可する操作
agents-level-read = 読み取りのみ
agents-level-read-hint = 読み取りのみ：エージェントは、状態、デバイス、警告、ファイルの一覧、機密情報を含まないログを見られます。何も変更できません。
agents-level-ask = 変更ごとに確認
agents-level-ask-hint = 変更ごとに確認：エージェントは変更を提案することもできます。それぞれ、アプリ内であなたの承認が必要です。
agents-level-normal = リスクのある操作のみ確認
agents-level-normal-hint = リスクのある操作のみ確認：安全性を高めるものとネットワークテストは、確認なしで実行されます。それ以外はあなたの承認が必要です。
agents-level-full = フルアクセス
agents-level-full-hint = フルアクセス：リスクのある変更の前でも確認しません。機密情報、トークン、TailSocks 自身の確認は、どのレベルでも手の届かない範囲に置かれます。
agents-level-other = 不明：{ $level }
agents-lifetime = 有効期間
agents-lifetime-hint = 保存した時点から数えます。期限切れのトークンはアクセスできませんが、一覧には残ります。
agents-lifetime-same = 変更しない
agents-lifetime-never = 期限なし
agents-lifetime-days = { $count ->
    [one] { $count } 日
   *[other] { $count } 日
}
agents-all = すべてのアカウント
agents-all-hint = 後から追加するものも含みます。これをオフにすると、トークンは他のアカウントを、その名前も含め、見ることができません。
agents-accounts = 使用できるアカウント
agents-choose = 少なくとも 1 つのアカウントを選択してください
agents-changed = その間にトークンが変更されました。もう一度開いてください。
agents-save = 変更を保存
agents-create = トークンを作成中
agents-create-button = 作成

# The question before it can do more
agents-ask = “{ $name }” にさらに許可しますか？
agents-ask-yes = 許可
agents-ask-all = すべてのアカウント（新規のものも含む）が開かれます。
agents-ask-accounts = 次のアカウントも開かれます：{ $names }
agents-ask-longer = 有効期間：{ $lifetime }。現在より後であるか、再び機能するようになります。
agents-ask-level = 許可する操作は変わりません：{ $level }
agents-ask-new-level = 許可する操作：{ $level }
agents-gain-ask = エージェントは、あらゆる変更についてあなたに確認を求められます。アプリ内であなたが承認しない限り何も起こらず、承認はその 1 回の呼び出しのみ有効です。
agents-gain-normal = エージェントは、確認なしでキルスイッチをオンにでき、その際アカウントが再起動して接続が終了します。また、受信接続のブロック、プロキシやその他のポートの tailnet への閉鎖、受信ファイルの保存、ネットワークのテストも行えます。
agents-gain-risky = それ以外はアプリ内であなたの承認が必要です。たとえば、アカウントの開始と停止、エグジットノード、保護を弱めるあらゆる操作です。
agents-gain-full = エージェントは、ツールでできることをすべて行え、TailSocks はそのどれについても確認しません。読み込んだテキストに惑わされる可能性があります。
agents-gain-exit = 保護されたエグジットノードを迂回する経路を開けます：キルスイッチをオフにする、または例外を追加する、エグジットノードを削除または置き換える、他のデバイスのサブネットを使う、DNS サーバーやプロキシポートを変更する、アカウントを停止または切断する、などです。その場合、Web サイトやプロバイダーにあなたの実際のアドレスが見える可能性があります。
agents-gain-stop = 停止または切断したアカウントを、開始して接続できます。
agents-gain-open = パスワードなしでもプロキシを開放でき、このコンピューターの他のポートも tailnet に開放できます。また、DNS で任意の名前を調べられるため、読み取ったデータを外部に送信でき、このコンピューター上の任意のファイルを送信できます。
agents-gain-never = それでも、キー、パスワード、トークンの取得、自身のレベルの変更、TailSocks の確認への回答、常に閉じられている TailSocks のポートの開放はできません。

# Ending all
agents-end = すべてのエージェントのアクセスを終了
agents-end-hint = すべてのトークンを削除します。トークンを読み取れない場合でも機能します。すでに始まっている呼び出しは止められませんが、エージェントはその応答を受け取れません。
agents-end-button = すべて削除
agents-end-question = すべてのエージェントのトークンを削除しますか？
agents-end-yes = すべて削除
agents-end-what = すべてのエージェントが直ちにアクセスを失います。再び許可するには、新しいトークンが必要です。

# Setting up the agent's program
agents-setup = プログラムを接続
agents-snippet = 設定の例
agents-snippet-hint = トークンは含まれていません。あなただけが読めるファイルにトークンを保存し、そのファイルのパスを例に入れてください。TailSocks は他のプログラムの設定を変更せず、その形式は異なる場合があります。
agents-check-hint = 接続を確認するには、同じ環境変数で「tailsocks mcp --check」を実行します。トークンは表示されません。
agents-copy-snippet = コピー
agents-no-program = tailsocks プログラムがアプリの隣にありません

# The journal
agents-journal = 最近の呼び出し
agents-journal-all = すべて表示
agents-journal-problem = ジャーナルが不完全です
agents-who-unknown = 不明なトークン
agents-result-done = 完了
agents-result-failed = エラー
agents-result-refused = 拒否
agents-result-no = 拒否しました
agents-result-expired = 応答なし
agents-result-unknown = 結果は不明

# A question waits
agents-waits = AI エージェントがあなたの回答を待っています
agents-waits-text = 何かを変更しようとしています。2 分以内に回答しない場合、何も実行されません。
agents-waits-open = 開く
agents-notify = AI エージェントがあなたの回答を待っています。内容を確認するには TailSocks を開いてください。
agents-questions = 回答待ち
agents-question-from = { $name } から
agents-question-look = 確認
agents-question-no = 拒否
agents-question-yes = 1 回のみ許可
agents-question-close = 閉じる
agents-question-who = エージェント：{ $name }
agents-question-account = アカウント：{ $name }
agents-question-once = あなたの承認は、まさにこの内容に対して、1 回のみ有効です。その前に何かが変わった場合、何も実行されません。
agents-question-unknown = このバージョンのアプリはこの内容をすべて認識できないため、拒否することしかできません。TailSocks を更新してください。

# What the agent wants
agents-do-unknown = 不明な操作：{ $tool }
agents-do-start-account = “{ $name }” を開始しますか？
agents-do-stop-account = “{ $name }” を停止しますか？
agents-do-connect-account = “{ $name }” をそのネットワークに接続しますか？
agents-do-disconnect-account = “{ $name }” をそのネットワークから切断しますか？
agents-do-select-exit-node = “{ $name }” のエグジットノードを変更しますか？
agents-do-clear-exit-node = “{ $name }” でエグジットノードを使わないようにしますか？
agents-do-turn-on-kill-switch = “{ $name }” のキルスイッチをオンにしますか？
agents-do-turn-off-kill-switch = “{ $name }” のキルスイッチをオフにしますか？
agents-do-set-kill-switch-exceptions = “{ $name }” のエグジットノードを迂回してよいものを変更しますか？
agents-do-set-network-options = “{ $name }” のネットワーク設定を変更しますか？
agents-do-block-incoming = “{ $name }” への受信接続をブロックしますか？
agents-do-allow-incoming = “{ $name }” への受信接続を許可しますか？
agents-do-close-proxies-to-tailnet = “{ $name }” のプロキシを tailnet に対して閉じますか？
agents-do-open-proxies-to-tailnet = “{ $name }” のプロキシを tailnet に対して開放しますか？
agents-do-close-other-ports = “{ $name }” のその他のポートを tailnet に対して閉じますか？
agents-do-open-other-ports = “{ $name }” のその他のポートを tailnet に対して開放しますか？
agents-do-set-proxy-ports = “{ $name }” のプロキシポートを変更しますか？
agents-do-set-dns-servers = “{ $name }” の DNS サーバーを変更しますか？
agents-do-save-received-files = “{ $name }” の受信ファイルを保存しますか？
agents-do-send-file = “{ $name }” 経由でファイルを送信しますか？
agents-do-ping-device = “{ $name }” 経由でデバイスに ping しますか？
agents-do-check-network = “{ $name }” のネットワークをテストしますか？
agents-do-look-up-name = “{ $name }” 経由で名前を調べますか？
agents-do-set-serve = “{ $name }” のローカルサーバーをtailnetに公開しますか？
agents-do-set-funnel = “{ $name }” の Funnel を変更しますか？
agents-do-share-folder = “{ $name }” 経由でフォルダーを共有しますか？
agents-do-unshare-folder = “{ $name }” のフォルダー共有を停止しますか？
agents-do-start-tailcat = TailCat トンネルを開始しますか？
agents-do-stop-tailcat = TailCat トンネルを停止しますか？
agents-do-set-node-options = “{ $name }” がtailnetに提供する内容を変更しますか？
agents-do-set-allowed-networks = “{ $name }” の exit node を迂回するネットワークを変更しますか？

# Exactly what it would do
agents-value-on = オン
agents-value-off = オフ
agents-value-default = 既定
agents-value-none = なし
agents-detail-stopped-by-tailsocks = 保護のため、TailSocks 自身が停止しました
agents-detail-exit-node-before = 現在のエグジットノード
agents-detail-exit-node = 新しいエグジットノード
agents-detail-device = デバイス
agents-detail-device-id = デバイス ID
agents-detail-kill-dns = エグジットノードを迂回する公開名
agents-detail-kill-cgnat = エグジットノードを迂回する 100.64.0.0/10 内の他のネットワーク
agents-detail-kill-search = エグジットノードを迂回する、このコンピューターの検索ドメインの名前
agents-detail-use-subnets = 他のデバイスのサブネット
agents-detail-exit-node-lan = エグジットノードを迂回するローカルネットワーク
agents-detail-tailnet-dns = tailnet の DNS
agents-detail-open-socks = tailnet に開放された SOCKS5
agents-detail-open-http = tailnet に開放された HTTP プロキシ
agents-detail-proxy-password = プロキシのパスワード
agents-detail-ports-before = 現在のプロキシ
agents-detail-socks-port = 新しい SOCKS5 ポート
agents-detail-http-port = 新しい HTTP ポート
agents-detail-dns-before = 現在の DNS サーバー
agents-detail-dns-servers = 新しい DNS サーバー
agents-detail-dns-name = 名前
agents-detail-dns-type = レコードの種類
agents-detail-path = 完全なパス
agents-detail-file-size = ファイルサイズ
agents-detail-funnel = Funnel（インターネット全体に公開）
agents-detail-funnel-ports = Funnel のポート
agents-detail-serve-target = 転送先（このコンピューター上）
agents-detail-serve-opens = 到達可能になるもの
agents-detail-serve-closes = 到達できなくなるもの
agents-detail-drive-name = 共有名
agents-detail-drive-folder = 到達可能になるフォルダー
agents-detail-tailcat-name = トンネル
agents-detail-tailcat-forwards = 転送
agents-detail-tailcat-targets = 提供するもの（このコンピューターのポート）
agents-detail-tailcat-access = 接続できる相手
agents-detail-tailcat-insecure = リレーの TLS 検証なし
agents-detail-tailcat-protected = kill switch で保護されないアカウント
agents-detail-node-exit-node = exit node として提供
agents-detail-node-routes = 提供するサブネット
agents-detail-node-tags = タグ
agents-detail-node-app-connector = アプリコネクター
agents-detail-node-relay = ピアリレーの UDP ポート
agents-detail-node-posture = ポスチャチェック
agents-detail-node-ssh = Tailscale SSH
agents-detail-networks-before = 現在 exit node を迂回するネットワーク
agents-detail-networks = 新しく exit node を迂回するネットワーク

# What it may break, where the app has no question of its own
agents-risk-stopped = 誰かが意図的にこのアカウントを停止または切断した可能性があります。プログラムは再びそのプロキシを使え、そのネットワーク内のデバイスはあなたが共有しているものに到達でき、再起動後もオンのままになります。
agents-risk-direct = このアカウントのプロキシ経由の接続が、現在保護しているエグジットノードを迂回して直接送信される可能性があります。Web サイトやプロバイダーに、このコンピューターの実際のアドレスが見える可能性があります。
agents-risk-exit = 現在使っているエグジットノードの代わりに、このデバイスとそのプロバイダーがあなたのトラフィックを見ることになります。キルスイッチは新しいエグジットノードを保護し、古いものは保護しません。名前と ID を確認してください。デバイスは自分で名前を決められます。
agents-risk-subnets = 他のデバイスのサブネットへの接続は、エグジットノードではなく、そのデバイスを経由するようになります。サブネットはそのデバイスの管理者が決め、公開アドレスの場合もあります。
agents-risk-incoming = ネットワークのルールで許可されていれば、このアカウントの tailnet 内のデバイスがこのコンピューターに接続できるようになります。あなたが共有し、そこで開放しているすべてに到達できます。
agents-risk-no-password = パスワードが設定されていないため、接続できるすべてのデバイスがプロキシを使えます。
agents-risk-ports = 古いポートを使っているプログラムはプロキシを失い、保護されたエグジットノードを迂回して直接接続する可能性があります。誰もあなたの代わりに設定を変更しません。
agents-risk-ping = このデバイスは、このコンピューターが問い合わせていることを知ります。キルスイッチは tailnet 内の ping には適用されません。
agents-risk-name = DNS サーバーにこの名前が見えます。エージェントは名前にデータを入れて、その方法で外部に送信できます。名前が妥当か確認してください。
agents-risk-send-file = このファイルがこのコンピューターから出て、そのデバイスに送られます。完全なパス、サイズ、デバイスを確認してください。エージェントはこのコンピューター上の任意のファイルを選べます。
agents-risk-serve = このアカウントのtailnet内のデバイスは、ネットワークのルールが許す範囲でこの宛先に接続でき、提供される内容が非公開のものかもしれません。デバイスの完全な名前が証明書ログで公開されることがあります。インターネットには何も公開されません。
agents-risk-funnel = tailnetだけでなく、インターネット上の誰でもこれらのエントリーに接続できるようになります。各ポートと転送先を確認してください。
agents-risk-share = このアカウントのtailnet内のデバイスは、これらのフォルダー内のファイルを読め、ネットワークのルールが許せば変更や削除もできます。パスを確認してください。フォルダーを選ぶのはエージェントです。
agents-risk-tailcat = TailCat トンネルはどのアカウントにも属さず、すべての exit node と kill switch を迂回します。ポートを提供するトンネルを使える相手は、そのポートに到達できます。ユーザーが意図して停止した可能性があります。
agents-risk-tailcat-insecure = TLS ではリレーが誰かを検証しないため、通信が傍受される可能性があります。
agents-risk-node = このコンピューターがtailnetに提供する内容が増えます。ネットワーク管理者が承認すれば、他のデバイスがここを経由して通信したり、ここのネットワークに到達したりできます。タグと SSH は接続できる相手を変えます。指定しないものは変わらず、リストは古いものを置き換えます。
agents-risk-networks = これらのネットワークへの通信は exit node と kill switch を迂回して直接出ていくため、ウェブサイトやプロバイダーにこのコンピューターの実際のアドレスが見えます。アカウントが動作中なら一度再起動します。

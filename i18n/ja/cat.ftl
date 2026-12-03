# Messages start with "cat-". They are about more of TailCat: the tailcat
# command, the events, the clients and the QR code. The rest is in tailcat.ftl.
cat-command = tailcat コマンド
cat-command-info = 別のコンピューターから tailcat プログラムで、または TailSocks の「貼り付け」やスマートフォンから、同じサーバーに接続できます。コマンドにはアドレスが含まれ、アドレスは秘密です。コピーした内容を他のプログラムが読める場合があります。この方法で開始した SOCKS5 プロキシにはパスワードがありません。

# Paste
cat-paste = アドレスまたは tailcat コマンド
cat-paste-info = TailSocks はコピーしたテキストをデータとしてのみ読み取り、実行しません。TailCat のアドレスと、「tailcat forward」「tailcat socks」コマンド (同じサーバーに対する複数行を含む) を認識します。それ以外は拒否されます。フォームへの入力では、保存も開始もされません。ポートは常に 127.0.0.1 でのみ待ち受け、SOCKS5 プロキシには常にパスワードが設定されます。
cat-paste-do = 貼り付け
cat-paste-done = 入力しました。保存する前に確認してください
cat-paste-empty = クリップボードにテキストがありません
cat-paste-long = このテキストは長すぎます
cat-paste-none = TailCat のアドレスでも、そのためのコマンドでもありません
cat-paste-other = ここで使えるのは「tailcat forward」と「tailcat socks」だけです
cat-paste-option = コマンドに、TailSocks が対応していないオプションがあります
cat-paste-lan = このコマンドはネットワークにポートを開きますが、TailSocks は開きません
cat-paste-program = このコマンドはプログラムも起動しますが、TailSocks は起動しません
cat-paste-ports = コマンド内のポートがないか、正しくありません
cat-paste-any-port = ポート 0 は空いている任意のポートを意味します。ここで 1 つ選んでください
cat-paste-two = テキストに複数のサーバーが含まれています
cat-paste-two-proxies = テキストに複数の SOCKS5 ポートが含まれています

# Events
cat-events = イベント
cat-events-line = バックグラウンドプログラムの開始以降
cat-events-info = TailSocks 自身が把握した直近 50 件の変更です。メモリ上にのみ保持されます。TailCat ライブラリのログにはアドレスとキーが含まれるため、表示しません。
cat-events-show = 表示
cat-events-hide = 非表示
cat-events-none = まだイベントはありません
cat-events-serving = 実行中
cat-events-direct = 直接
cat-events-relay = リレー経由

# Clients
cat-state-clients = 実行中。開いている接続: { $count }、接続を持つクライアント: { $clients }

# The QR code
cat-qr = アドレスの QR コード
cat-qr-info = スマートフォンや別のコンピューターの TailSocks で読み取れます。コードにはアドレスが含まれ、アドレスは秘密です。このページを見ている間だけ表示され、保存されません。
cat-qr-show = 表示…
cat-qr-ask = 秘密のアドレスを含むコードを表示しますか?
cat-qr-ask-anyone = アドレスを入手した人は誰でも、このコンピューターのこれらのポートを使えます: { $ports }。コードの写真があれば十分で、他の人に渡すこともできます。別のアドレスを作成するまで、このアドレスは有効です。
cat-qr-ask-unknown = TailSocks は、そのサーバーが誰を受け入れるのか把握していません。誰でも受け入れる設定の場合、このコードの写真だけで使えてしまいます。別のアドレスを作成できるのは、その持ち主だけです。
cat-qr-yes = コードを表示
cat-qr-title = 「{ $name }」のアドレス
cat-qr-listed = このコードだけでは足りません。サーバーには、クライアントの登録済みキーも必要です。それでもコードは秘密にしてください。後で誰でも受け入れる設定にすると、これで足りるようになります。
cat-qr-anyone = このコードだけで誰でも使えます。他の人に画面が見えないようにしてください。
cat-qr-unknown = このコードだけで誰でも使える可能性があります。他の人に画面が見えないようにしてください。
cat-qr-long = アドレスが長すぎて QR コードにできません。コピーは引き続き可能です。

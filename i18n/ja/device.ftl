# Messages start with "device-". They are about more details of a device, its
# QR codes, and whose an address is.

# Details
device-ago = { $count }{ $unit ->
    [minutes] 分
    [hours] 時間
   *[days] 日
}前
device-group-can = 機能
device-relay = ホームリレー
device-relay-hint = デバイスが既定で使うリレーのリージョンです。実際に使われているものは “現在の接続” に表示されます。
device-handshake = 最後のハンドシェイク
device-write = 最後の送信
device-routes = サブネット
device-peer-api = PeerAPI
device-peer-api-hint = デバイス同士が、たとえば Taildrop のために使います。
device-services = サービス
device-services-hint = Web ページがある可能性のある TCP ポートです。デバイス自身がこれらとプログラム名を報告し、収集している tailnet は一部だけです。ポートがあなたに対して閉じている場合もあります。
device-user = ユーザー
device-created = 追加日時
device-node-key = 公開鍵
device-taildrop = Taildrop
device-taildrop-yes = ファイルを受信できます
device-ssh = Tailscale SSH
device-ssh-yes = そこで動作中です
device-ssh-hint = デバイス自身が報告しています。接続できるかどうかは、tailnet のルールによります。
device-capabilities = ケイパビリティ
device-capabilities-hint = コントロールサーバーがこのデバイスに与えたものの名前です。
device-grants = このデバイスへのアクセス
device-grants-hint = tailnet のルールが、そのデバイスにここで許可していることの名前です。たとえば、このコンピューター上のプログラムでの操作です。どのポートが開いているかは示しません。

# QR codes
device-qr = QR コード
device-qr-service = ポート { $port } のサービス
device-qr-where = tailnet でこのデバイスに到達できるデバイスでのみ機能します
device-qr-too-long = このテキストは、ここで QR コードにするには長すぎます。代わりにコピーしてください。
device-qr-show = 表示
device-qr-hint = 別のデバイスのカメラ用です。コードはここで作られ、このアドレスのみを含みます。
device-qr-internet = インターネット上の誰でもこのアドレスを開けます
device-qr-tailnet = ルールが許可していれば、tailnet 内のデバイスがこのアドレスを開けます

# Whose an address is
device-who = このアドレスは誰のものか
device-who-address = アドレス
device-who-address-hint = IP アドレス、または接続のポート付きのもの（例: 127.0.0.1:50123 や [fd7a::1]:443）。このコンピューター上のプログラムは、tailnet からの接続を、ポート付きの 127.0.0.1 として認識します。そのような接続が開いている間は、そのデバイスをここで見つけられます。
device-who-result = デバイス
device-who-ask = 検索
device-who-found = 見つかりました
device-who-nobody = デバイスが見つかりませんでした
device-who-open = デバイスを開く

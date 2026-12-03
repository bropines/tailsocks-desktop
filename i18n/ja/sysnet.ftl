# Messages start with "sysnet-".
sysnet-title = このコンピューターのネットワーク
sysnet-line = システムのルートと DNS
sysnet-hint = システムが自身について報告する内容を読み取ります。何も変更せず、何も送信せず、特別な権限も不要です。何かが機能しない理由は分かりません。

sysnet-ways = インターネットへの新しい接続
sysnet-tunnel = VPN のような：{ $names }
sysnet-normal = VPN のようではない：{ $names }
sysnet-mixed = インターネットの一部で異なる：{ $names }
sysnet-none = 経路がありません
sysnet-unknown = 不明：{ $reason }
sysnet-ways-hint = TailSocks は、インターネットの 2 つの範囲に対してシステムがどのアドレスを使うかを問い合わせ、そのアドレスを持つネットワークインターフェースを見つけます。パケットは送信されません。「VPN のような」とは、インターフェースが 2 点だけを接続しているという意味です。一部のモデムもそうで、通常のネットワークのように見える VPN もあります。一方の範囲にしか到達できない場合も「異なる」になります。VPN は、個々のプログラムを別の経路に送ることがあります。それはここでは分かりません。TailSocks のプロキシについての項目ではありません。

sysnet-dns = システムの DNS サーバー
sysnet-no-servers = 何も示されていません
sysnet-dns-nothing = DNS サーバー
sysnet-dns-missing = すべてを読み取れたわけではありません
sysnet-dns-file = /etc/resolv.conf から取得しています。このコンピューター上の systemd-resolved（127.0.0.53）のみが示されている場合は、その独自のファイルのサーバーも表示されます。それらはすべてのネットワークをまとめたものです。個別の名前用のサーバーや、このコンピューター上の別の DNS プログラムが問い合わせるものは、ここにはありません。
sysnet-dns-mac = /etc/resolv.conf から取得しています。macOS はそこに主要なサーバーを書き込みますが、ほとんどのプログラムはこのファイルを読みません。個別の名前用のサーバーや、一部の VPN のものはありません。名前にどのサーバーが使われるかは、ここでは分かりません。
sysnet-dns-adapters = 有効なネットワークアダプターから取得しています。Windows は複数のアダプターのサーバーに問い合わせることがあります。個別の名前のルール（NRPT）と DNS over HTTPS は読み取られません。
sysnet-dns-other = このアプリは、バックグラウンドプログラムがこれをどこから取得したか把握していません。欠けているものがあるかもしれません。

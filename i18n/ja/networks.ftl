# Messages start with "networks-", and the title is "networks".

networks = キルスイッチを通過するネットワーク
networks-hint = キルスイッチがあると、NetBird などの他の VPN やローカルネットワークには、このアカウントのプロキシ経由では到達できない場合があります。ここで許可したネットワークへの接続は、出口ノードが動作している間も、出口ノードを迂回して直接行われます。自動で許可されるものはありません。
networks-off-hint = ネットワークが属する VPN がオフの場合、そのアドレスへの接続は通常のネットワークに向かいます。そこでは他の誰かがそのアドレスを使っているかもしれません。
networks-first-hint = tailnet のデバイスのアドレスと、このアカウントが使うサブネットは、常に tailnet に向かいます。アカウントがそれらを把握するまで、何も許可されません。
networks-dns-hint = 許可したネットワーク内の DNS サーバーにも直接問い合わせますが、HTTPS では行いません。出口ノードが選択されている間は、公開名と、tailnet 自身がそこに送る名前だけを渡します。
networks-allowed = 許可するネットワーク
networks-none = ネットワークなし
networks-count = キルスイッチを通過: { $count }
networks-remove = 削除
networks-allow = 許可

networks-found = 他の VPN のネットワーク
networks-search = ネットワークを検索
networks-search-hint = Ethernet に見える VPN、公開ネットワーク、単一のアドレスは検索されません。見つかったものが自動で許可されることはありません。
networks-found-none = 他のネットワークは見つかりませんでした
networks-found-error = すべては見つかりませんでした: { $reason }
networks-not-connected = 不明: 接続がありません
networks-unclear = 回答からネットワークを読み取れませんでした。
networks-again = もう一度探す
networks-program = { $program }、インターフェース { $interface }。プログラムは、実行中のものとインターフェースからの推測です。
networks-interface = インターフェース { $interface }。

# Each warning in a few words, and as a whole
networks-tailnet-short = tailnet のアドレス
networks-tailnet = tailnet のアドレスが含まれています。それらは別のネットワークではなく、引き続き tailnet に向かいます: { $what }
networks-tailnet-unknown-short = tailnet のアドレス: 不明
networks-tailnet-unknown = tailnet のアドレスが含まれているか不明です。
networks-public-short = インターネット上のアドレス
networks-public = インターネット上のアドレスが含まれています。その所有者には、出口ノードではなくこのコンピューターのアドレスが見えます。
networks-dns-short = アカウントの DNS サーバー
networks-dns = アカウントの次の DNS サーバーが含まれています: { $servers }。アカウントがそれらに問い合わせると、そのサーバーや途中のネットワークに、名前とこのコンピューターのアドレスが見えます。
networks-cgnat-short = 100.64.0.0/10 全体はすでに許可されています
networks-cgnat = 「保護」により、tailnet を除く 100.64.0.0/10 全体がすでに許可されています。個別のネットワークだけを許可するには、それをオフにしてください。

networks-add = 別のネットワーク
networks-add-hint = たとえば自宅のネットワーク: 192.168.1.0/24

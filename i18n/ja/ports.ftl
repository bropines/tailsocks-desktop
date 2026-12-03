# Messages start with "ports-". Ports are text, so that no language writes
# them like an amount.
ports-title = プロキシのポート
ports-hint = 各アカウントには、127.0.0.1 上に専用の SOCKS5 と HTTP のポートがあります。自動で変わることはありません。他に使われていない 1024 から 65535 の数字を入力するか、TailSocks に空いているポートを選ばせてください。選ばれるのは一度だけで、その後は変わりません。
ports-now = SOCKS5 { $socks }、HTTP { $http }
ports-unknown = ポートが不明です
ports-save = 保存…
ports-free = 空いているポートを選ぶ…
ports-wrong = ポートは 1024 から 65535 の数字でなければなりません。
ports-same = SOCKS5 と HTTP に同じポート { $port } は使えません。
ports-used = ポート { $port } はアカウント「{ $name }」のものです。そのアカウントが停止している間も同様です。
ports-changing = ポートを変更中です。アカウントが実行中なら、その後再起動します。数秒かかります。
ports-question = 「{ $name }」のポートを変更しますか?
ports-change = { $proxy }: { $old } から、ポート { $port } へ
ports-change-free = { $proxy }: { $old } から、TailSocks が選ぶ別の空きポートへ
ports-restart = アカウントは一度再起動し、そのプロキシ経由のすべての接続が終了します。起動できない場合は停止したままになり、理由が表示されます。新しいポートは保存されたままで、もう一度変更できます。
ports-stopped = アカウントは停止中で、開始しません。
ports-programs = 古いポートで設定したプログラムは、自動では追従しません。新しいポートを入力してください。コピーしたアドレスやコマンド、ポート付きの SSH 設定、HTTP_PROXY などの変数も同様です。別のプログラムが古いポートを取得すると、それらの接続を受け取ってしまいます。
ports-system = このアカウントのシステムプロキシがオンの場合、古い HTTP ポートのままです。「アプリ」ページで古い設定に戻すまで、TailSocks は警告します。その後、新しいポートで再びオンにできます。
ports-browser = このアカウント用に TailSocks が開いたブラウザのウィンドウを閉じて、開き直してください。
ports-control = このアカウントを経由してコントロールサーバーに接続しているアカウントがある場合は、そちらと保存済みプロキシのポートも変更してください。
ports-confirm = 変更

# アカウントの HTTP プロキシはオフにできます。SOCKS5 は常にオンです。
http-title = HTTP プロキシ
http-use = HTTP プロキシ
http-use-hint = SOCKS5 は常にオンで、主な方法です。ブラウザー、システム、プログラム、チェックはまずこれを使います。HTTP プロキシは、SOCKS5 を使えないプログラム（たとえばプロキシにパスワードがあるときのブラウザー）のためだけのものです。オフにすると、tailscaled はそれなしで起動します。ポートはこのアカウントのために確保されたままで、再びオンにすると同じポートに戻ります。
http-line-on = オン、ポート { $port }
http-line-off = オフ、ポート { $port } は保持
http-line-off-new = オフ
apps-http-off = オフ
apps-http-off-hint = このアカウントの HTTP プロキシはオフです。SOCKS5 は常にオンです。プログラムが必要とする場合は、設定の「ローカルプロキシ」でオンにしてください。
apps-env-all = ALL_PROXY は SOCKS5 を使い、名前の解決もプロキシ経由で行います。無視するプログラムもあります。
apps-env-no-http = HTTP プロキシがオフのため、HTTP_PROXY と HTTPS_PROXY はありません。それしか知らないプログラムには HTTP プロキシが必要です。設定の「ローカルプロキシ」でオンにしてください。
apps-needs-http-button = HTTP プロキシをオンにする
apps-browser-needs-http = プロキシにパスワードがあります。このブラウザーは SOCKS5 にログインできないため HTTP プロキシが必要ですが、オフになっています。
apps-system-needs-http = プロキシにパスワードがあります。システムには SOCKS5 のログインがないため、システムプロキシにはアカウントの HTTP プロキシが必要ですが、オフになっています。
home-proxy-socks = SOCKS5:{ " " }{ $name }
backup-risk-http = HTTP プロキシがオンになります。このコンピューターの別のポートで 2 つ目のプロキシプロトコルが動作し、それを見つけたプログラムが使えるようになります。
apps-system-socks-note = システムには SOCKS5 プロキシが設定されます。システムの SOCKS 設定を無視して直接接続するプログラムもあります。その場合はブラウザープロファイルやターミナル用の設定を使ってください。
more-open-http-off = このアカウントの HTTP プロキシはオフなので、開くものがありません。上でオンにしてください。

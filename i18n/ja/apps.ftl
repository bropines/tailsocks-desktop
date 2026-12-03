# Messages start with "apps-".
apps-title = アプリ
apps-scope = プロキシを使うアプリだけが Tailscale を経由します。
apps-scope-tray = Tailscale 経由: プロキシを使うアプリのみ
apps-proxies = “{ $name }” のプロキシ
apps-device = デバイス
apps-no-device = このネットワークには、これに使える他のデバイスがありません。
apps-connection = 接続
apps-connect-first = 先にこのアカウントを接続してください
apps-not-connected = 先にこのアカウントを接続してください。接続されていない間、そのプロキシは動作しないか、tailnet を経由せずに直接接続します。
apps-copy = コピー
apps-copied = コピーしました

# The check
apps-check = 確認
apps-check-title = プロキシを確認
apps-check-website = デバイスの Web サイト
apps-check-hint = TailSocks は、ブラウザと同じように、このアカウントのプロキシ経由で http://device/ を開きます。リダイレクトには従いません。
apps-check-running = 確認中、最大 15 秒…
apps-check-failed = 確認を実行できませんでした。
apps-check-url = 確認したアドレス: { $url }
apps-check-answered = 動作しています: デバイスが HTTP コード { $status } で応答しました。
apps-check-redirect = デバイスがこのアドレスにリダイレクトしています。TailSocks はこれを開いていません:
apps-check-refused = プロキシとネットワークは動作しています: デバイスには到達しましたが、接続を拒否されました。おそらく Web サイト（ポート 80）がありません。
apps-check-timeout = デバイスが時間内に応答しませんでした。オフラインか、ネットワークのルールまたはファイアウォールが接続をブロックしている可能性があります。
apps-check-not-http = 接続はできましたが、応答が Web サイトのものに見えません。
apps-check-unreachable = プロキシは動作していますが、デバイスに接続できませんでした。
apps-check-no-proxy = このアカウントのプロキシは動作していません。
apps-check-other = 確認が不明な結果で終わりました: { $result }

# The browser
apps-browser-title = プロキシ経由のブラウザ
apps-browser-hint = このアカウントのプロキシを使う、別のブラウザプロファイルを開きます。通常のプロファイルは変わりません。そのブックマークやログイン情報はここにはありません。通常の Web サイトもプロキシを通ります（このコンピューター自身のアドレスを除く）。WebRTC の直接接続はオフのため、通話が動作しない場合があります。組織がブラウザを管理している場合は、そのプロキシ設定が優先されることがあります。
apps-browser-supported = Google Chrome、Chromium、Microsoft Edge、Brave、Vivaldi、Firefox で動作します。
apps-browser-snap = Linux では、Snap や Flatpak のブラウザは動作しません。プロファイルのフォルダーを使えないためです。
apps-browser-password = ブラウザがプロキシのユーザー名とパスワードを求めます。アカウントの設定の “プロキシのパスワード” で確認できます。
apps-browser-asks = プロキシのパスワードを求められます
apps-browser-finding = ブラウザを探しています…
apps-browser-none = 対応するブラウザが見つかりませんでした
apps-browser-open = 開く
apps-browser-opening = ブラウザを開いています
apps-browser-failed = ブラウザを開けませんでした
apps-browser-profiles = アカウントを削除した後も、プロファイルはここに残ります。ブラウザを閉じている間は、次のフォルダーを削除できます: { $folder }

# Settings for other programs
apps-snippets-title = 他のプログラム用の設定
apps-snippets-hint = プロキシのパスワードは含まれていません。
apps-ssh = SSH 設定ファイル (~/.ssh/config)
apps-ssh-note = これをファイルの先頭に追加し、Host 行の名前またはアドレスで接続してください。* はデバイス名を表します。他の SSH 接続は変わりません。プロキシにパスワードが必要な場合、tailsocks プログラムが自動で取得します。
apps-ssh-none = 利用できません
apps-ssh-missing = SSH の設定がありません。アプリの隣に tailsocks プログラムがないか、そのパスが使えないか、使えるデバイス名またはアドレスがありません。
apps-curl = curl
apps-curl-password = curl はプロキシのパスワードを自分で求めます。アカウントの設定の “プロキシのパスワード” で確認できます。既定のユーザー名は tailsocks です。異なる場合は置き換えてください。
apps-env-sh = 環境変数: sh、bash、zsh
apps-env-powershell = 環境変数: PowerShell
apps-env-cmd = 環境変数: cmd
apps-env-note = このターミナルウィンドウと、そこから起動したプログラムでのみ有効です。すべてのプログラムが使うわけではありません。通常の Web サイトもプロキシを通ります。このウィンドウから TailSocks を起動しないでください。
apps-env-password = USER と PASSWORD を、プロキシのユーザー名とパスワードに置き換えてください。アカウントの設定の “プロキシのパスワード” で確認できます。半角英数字はそのままにし、それ以外はコードで書いてください。たとえば @ は %40 です。ターミナルは、パスワード入りのコマンドを履歴に保存する場合があります。

# The system's proxy
apps-system-title = システムプロキシ
apps-system-hint = 既定では、TailSocks は変更しません。アカウントに対してオンにすると、システム設定に従うすべてのアプリがそのアカウントのプロキシを使い始めます。同時にオンにできるのは 1 つのアカウントだけです。
apps-system-only-default = 既定のデータフォルダーでのみ機能します。現在は別のフォルダーです。
apps-system-turn-on = “{ $name }” でオンにする…
apps-system-restore = 元の設定に戻す
apps-system-forget = 現状のままにする
apps-system-forget-hint = “現状のままにする” は、システムを何も変更しません。ただし TailSocks は元の設定を忘れ、戻せなくなります。
apps-system-checking = システム設定を確認しています…
apps-system-changing = 設定を変更しています。システムが許可を求める場合があります。
apps-system-on = “{ $name }” のシステムプロキシはオンです: { $proxy }
apps-system-partly = “{ $name }” のシステムプロキシは一部のみオンです（{ $proxy }）。TailSocks が変更したものは元に戻せます。
apps-system-old = システム設定はすでに以前の状態です。“{ $button }” をクリックして完了してください。
apps-system-changed = その後、他の誰かがこれらの設定を変更したため、TailSocks は触れません。システム設定で変更するか、現状のままにしてください。現在の設定:
apps-system-missing = このネットワークは現在ありません。そのため設定を元に戻せません。戻ってきた場合は、TailSocks のプロキシが設定されています。その時に削除できます。
apps-system-off-line = システムプロキシ: “{ $name }” は接続されていません
apps-system-moved-line = システムプロキシ: “{ $name }” のポートが変わりました
apps-system-off-warning = “{ $name }” のシステムプロキシはオンですが、このアカウントは接続されていません。アプリがインターネットに接続できないか、直接接続する可能性があります。
apps-system-moved = TailSocks は “{ $name }” のシステムプロキシを { $old } でオンにしましたが、このアカウントの HTTP プロキシは現在 { $new } にあります。アプリがインターネットに接続できない可能性があります。別のプログラムが古いポートを取得した場合、そのプログラムに接続が届きます。“アプリ” ページで “{ $button }” をクリックしてください。その後、システムプロキシを再びオンにできます。
apps-system-show = プロキシ設定を開く
apps-system-quit = アカウントは停止されませんでした: システムプロキシが TailSocks のままオンです。停止するとアプリがインターネットに接続できなくなる可能性があります。先に “アプリ” ページで元の設定に戻してください。それでもアカウントを停止するには、“すべてのアカウントを停止して終了” をもう一度選んでください。
apps-system-question = “{ $name }” のシステムプロキシをオンにしますか？
apps-system-changes = { $os ->
        [macos] VPN を除く、有効なすべてのネットワークサービスで、HTTP と HTTPS のプロキシが { $proxy } になります。自動構成 (PAC) とプロキシの自動検出はオフになります。例外と SOCKS プロキシはそのままです。後から追加されるサービスは変わりません。これらの設定を変更できるのは管理者だけです。
        [windows] お使いの Windows ユーザーの設定で、プロキシが { $proxy } になります。セットアップスクリプト (PAC) と自動検出はオフになります。例外はそのままです。VPN とダイヤルアップ接続には独自の設定があり、変更されません。
       *[other] GNOME の設定で、HTTP と HTTPS のプロキシが { $proxy } になり、モードは自動 (PAC) などから手動に変わります。例外はそのままです。KDE アプリには独自の設定があり、変更されません。
    }
apps-system-saved = TailSocks は先に元の設定を保存します。クラッシュ後でも、このページで元に戻せます。後から他の誰かが設定を変更した場合、TailSocks はその変更を上書きせず、表示します。
apps-system-effects = 通常の Web サイトもプロキシを通ります。インターネットに接続するのに別のプロキシが必要な場合、それが使えなくなる可能性があります。アカウントが切断または停止されている間は、アプリがインターネットに接続できないか、直接接続する可能性があります。TailSocks を終了しても、元の設定には戻りません。
apps-system-may-fail = 別の VPN や、このコンピューターを管理する組織が、これらの設定を置き換える場合があります。その場合、システムプロキシは動作しません。多くのアプリは、システムプロキシにパスワードを送れません。
apps-system-has-password = このプロキシにはパスワードがあり、TailSocks はそれをシステムに渡しません。パスワードを求めるアプリもあれば、接続できないアプリもあり、システムプロキシが動作しない場合もあります。
apps-system-confirm = オンにする
apps-system-not-done = すべては完了していません。
apps-problem-not-first = 同じデータフォルダーを使う別の TailSocks が実行中です。設定を変更できるのはそちらだけです。
apps-problem-already-on = システムプロキシはすでにオンです。先に元の設定に戻してください。
apps-problem-already-there = システムはすでにこのプロキシを使っていますが、TailSocks がオンにしたものではありません。戻るべき以前の設定がないため、何も変更しませんでした。
apps-problem-password = TailSocks は何も変更しませんでした。システムの現在のプロキシにはパスワードがあり、TailSocks はそれを元に戻せませんでした。そのプロキシが不要なら、先にシステム設定でそのパスワードを削除してください。{ $name }
apps-problem-no-network = 設定を変更できるネットワークがありません。
apps-problem-broken = システムプロキシの元の設定のファイルを読み取れないため、TailSocks はファイルも設定も変更しません。システム設定でプロキシを確認し、このファイルを別の場所に移して TailSocks を再起動してください。
apps-problem-not-taken = エラーは報告されなかったものの、システムが変更を受け付けませんでした。組織または別のプログラムがこれらの設定を管理している可能性があります。
apps-problem-failed = 設定を読み取れないか、変更できませんでした。
apps-problem-left-half = エラーの後、TailSocks は元の設定のすべてを戻せませんでした。設定は保存されているので、もう一度戻してみてください。

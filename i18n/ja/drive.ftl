# Messages start with "drive-".
drive-title = 共有フォルダー
drive-line = 他のデバイスが共有しているもの（Taildrive）
drive-tab-folders = フォルダー
drive-tab-downloads = ダウンロード
drive-none-here = このアカウントの共有フォルダーは不明です

# Folders
drive-devices = デバイス
drive-unknown = ここに何があるか不明です
drive-asking = 問い合わせ中…
drive-refresh = 更新
drive-up = 上へ
drive-open = 開く
drive-download = ダウンロード
drive-first = 最初のページ
drive-next = 次のページ
drive-no-more = これ以降はありません
drive-skipped = 名前が使えないため表示されないもの：{ $count }
drive-empty = このフォルダーは空です
drive-no-devices = 現在、フォルダーを共有しているデバイスはありません
drive-no-devices-help = オフラインのデバイスはここに表示されません。
drive-no-shares = このデバイスは、あなたに共有しているフォルダーがありません

# Why a folder or a file could not be had. The end is the layer's code.
drive-no-shares-help = 所有者が何も共有していないか、ネットワークのルールによってあなたには見えない可能性があります。
drive-problem-other = うまくいきませんでした
drive-problem-not_connected = このアカウントは接続されていません
drive-problem-not_allowed = ネットワークがこのデバイスでの Taildrive を許可していません
drive-help-not_allowed = 管理者にアクセスルールで許可するよう依頼してください。
drive-problem-denied = ネットワークのルールにより、ここには入れません
drive-help-denied = 管理者にこのフォルダーへのアクセスを依頼してください。
drive-problem-not_found = もう存在しません
drive-help-not_found = 移動されたか、あなたへの共有が終了した可能性があります。
drive-problem-offline = デバイスがオフラインです
drive-help-offline = デバイスの電源を入れ、接続してから、もう一度お試しください。
drive-problem-unreachable = デバイスがファイルを提供していません
drive-help-unreachable = Windows と macOS では、そのデバイスの Tailscale アプリを開いておく必要があります。スマートフォンはスリープ中の可能性があります。
drive-problem-timeout = 時間内に応答がありませんでした
drive-help-timeout = デバイスがスリープ中か、接続が遅い可能性があります。
drive-problem-too_large = このフォルダーは内容が多すぎて表示できません
drive-problem-broken = 接続が途中で終了しました
drive-help-broken = アカウントとデバイスが接続されていることを確認して、もう一度お試しください。
drive-problem-not_folder = これはフォルダーではなくファイルです
drive-help-not_folder = それが入っているフォルダーを開いて、そこでダウンロードしてください。
drive-problem-exists = この名前のものがすでにあります
drive-help-exists = 別の名前を選んでください。
drive-own-server = Headscale などの独自サーバーでは、Taildrive が使えない場合があります。
drive-rules-info =
    Taildrive には、ネットワークのアクセスルールによる許可が必要です。変更できるのはその管理者のみです。
    このデバイスには drive:access 属性が、共有する側には drive:share 属性が必要です。
    さらに、このデバイスから共有する側への tailscale.com/cap/drive の grant も必要です。これは、どのフォルダーが見えるか、また変更できるかどうかを指定します。

# Downloads
drive-save-to = 保存先
drive-save-info =
    別のフォルダーを選ぶまでは、アカウントの Taildrop フォルダーが使われます。
    すでにあるファイルが置き換えられることはありません。Windows と macOS では、ダウンロードしたファイルにインターネットからのファイルという印が付きます。
    ダウンロードが中断された場合は、最初からやり直しになります。アカウントが停止、切断、またはログアウトされると中止されます。
drive-taildrop-folder = Taildrop フォルダー
drive-use = 使用
drive-no-downloads = まだ何もダウンロードしていません
drive-queued = 待機中
drive-loading = ダウンロード中
drive-done = ダウンロード済み
drive-failed = ダウンロード失敗
drive-canceled = キャンセル済み

# A whole folder
drive-whole = このフォルダー全体
drive-whole-count = ダウンロード…
drive-whole-yes = フォルダーをダウンロード
drive-whole-info =
    TailSocks はまずフォルダー内のものを数えてから、確認します。開始までに増えた場合は、何もダウンロードされません。
    すべて新しいフォルダーに入り、何も置き換えられません。保存されたものは、キャンセルしても残ります。
    リンクは通常のファイルやフォルダーのように見えます。相手のデバイスがそれらをたどるためです。上位のフォルダーに戻るリンクがあると、制限を超えるためフォルダーはダウンロードされません。
drive-whole-counting = フォルダー内のものを数えています…
drive-whole-found = ファイル：{ $files }、フォルダー：{ $folders }、合計 { $size }
drive-whole-skipped = 名前が使えない、またはサイズが不明なためダウンロードされないもの：{ $count }
drive-whole-unlisted = 読み取れず、空になるフォルダー：{ $count }
drive-whole-to = 保存先：{ $folder }
drive-whole-new = すべて新しいフォルダーに入ります。何も置き換えられません。
drive-whole-limits = 一度に最大 { $entries } 件のファイルとフォルダー、深さ { $depth } 階層、合計 { $size }
drive-whole-over = このフォルダーは一度にダウンロードできる量を超えています。開いて、中のフォルダーを 1 つずつダウンロードしてください。
drive-whole-nothing = 何も保存されませんでした
drive-whole-saved = 保存済み：ファイル { $files } / { $all-files }、フォルダー { $folders } / { $all-folders }
drive-whole-left-out = 除外（使用不可、または変更あり）：{ $count }
drive-whole-failed = ダウンロードできなかったファイル：{ $count }
drive-whole-unread = 読み取れなかった空のフォルダー：{ $count }

# For other programs
drive-tab-proxy = 他のプログラム
drive-proxy = 他のプログラム向け WebDAV
drive-proxy-hint = このコンピューター上の他のプログラム（ファイルマネージャーやプレーヤーなど）が共有フォルダーを開けます。以下のアドレス、ユーザー名、パスワードが必要です。
drive-proxy-only = このプロキシは、このアカウントの共有フォルダーにのみ繋がります。127.0.0.1 で待ち受け、専用のポートを持ちます。どの tailnet もそのポートには到達できず、設定で開放することもできません。
drive-proxy-closed = アカウントが接続されていて、TailSocks がバックグラウンドで動作している間は、ウィンドウを閉じても動作します。TUN 用にはありません。
drive-proxy-read-only = 読み取り専用
drive-proxy-read-only-hint = プログラムはファイルを開いてダウンロードすることしかできません。ネットワークのルールでも変更を禁止できます。
drive-proxy-again = 開けませんでした
drive-proxy-unknown = 状態は不明です
drive-proxy-off = 閉じています
drive-proxy-starting = どの tailnet もそのポートに到達できなくなるまで待機中
drive-proxy-waits = 開いていますが、アカウントが接続されていません
drive-proxy-open = 開放中、変更可能
drive-proxy-open-read = 開放中、読み取り専用
drive-proxy-working = 保存中…

drive-proxy-ask-open = 共有フォルダーを他のプログラムに開放しますか？
drive-proxy-yes-open = 開放
drive-proxy-ask-write = 他のプログラムにファイルの変更を許可しますか？
drive-proxy-yes-write = 変更を許可
drive-proxy-can-write = このコンピューター上のプログラムは、あなたがこのデバイスから操作する場合と同じように、他のデバイス上のファイルを読み取り、変更、削除できるようになります。TailSocks は毎回確認しません。
drive-proxy-can-read = このコンピューター上のプログラムは、このデバイスと同じように、他のデバイス上のファイルを読み取ることのみ可能になります。何も変更できません。
drive-proxy-who = パスワードを知っているプログラムはすべて、このコンピューターの別のユーザーのものも含め、これを行えます。プロキシは 127.0.0.1 でのみ待ち受けるため、他のコンピューターは接続できません。
drive-proxy-rules = ネットワークのルールで、どのフォルダーを開いたり変更したりできるかが決まります。パスワードを渡すプログラムを信頼できる場合にのみオンにしてください。
drive-proxy-store = TailSocks はランダムなパスワードを作成し、あなただけが読めるファイルに保管します。プログラムがパスワードを保存することもあります。

drive-proxy-address = アドレス
drive-proxy-programs = このアドレスは、あなたのネットワーク、そしてデバイスとその共有フォルダーに繋がります。これを通じて開いたファイルには、インターネットからのファイルという印が付かない場合があるため、実行する前に確認してください。
drive-proxy-mac = macOS：Finder で「移動」→「サーバへ接続」を選び、このアドレスを入力します。
drive-proxy-linux = Linux：ファイルマネージャーで、http:// の代わりに dav:// を使ったこのアドレスを使用します（KDE では webdav://）。
drive-proxy-windows = Windows：エクスプローラーはこのようなアドレスにパスワードを送信せず、コンピューター全体でそれを変更するのは安全ではありません。WinSCP や rclone など、対応するプログラムを使ってください。 または下の「ディスク」を WinFsp と一緒に使います。
drive-proxy-user = ユーザー名
drive-proxy-password = パスワード
drive-proxy-copy = コピー
drive-proxy-new-password = 新しいパスワード
drive-proxy-new-port = 新しいポート
drive-proxy-replace = 置き換える…
drive-proxy-ask-password = パスワードを置き換えますか？
drive-proxy-ask-port = ポートを置き換えますか？
drive-proxy-yes-new = 置き換える
drive-proxy-new-password-text = 古いパスワードは直ちに使えなくなります。プログラムに新しいパスワードを入力してください。
drive-proxy-new-port-text = アドレスが変わります。プログラムに新しいアドレスを入力してください。古いポートは、TailSocks の何もそれを使っていないことが確実になるまで、tailnet に対して閉じたままです。
drive-proxy-breaks = 他のプログラムの接続が切断され、コピー中のファイルが不完全なままになることがあります。

drive-guard = 他のプログラム向け WebDAV
drive-guard-redirects = デバイスからのリダイレクトをブロック
drive-guard-redirects-hint = デバイスがプログラムを別のアドレスに誘導しようとした場合、プログラムは代わりにエラーを受け取ります。TailSocks 自身はそのようなリダイレクトを決してたどりません。
drive-guard-redirects-off = オフ：デバイスがプログラムを別のアドレスに誘導できます
drive-guard-redirects-ask = デバイスからのリダイレクトを許可しますか？
drive-guard-redirects-risk = 変更されたデバイスが、エグジットノードとキルスイッチを迂回して、プログラムを別のデバイスや外部のサイトに誘導できます。不注意なプログラムは、WebDAV のパスワードもそこに送信する可能性があります。
drive-guard-pages = ブラウザーで開くページを保護
drive-guard-pages-hint = 共有フォルダーのページは、スクリプトを実行したり他のファイルを読み込んだりできません。Tailscale と同じルールを使います。他のプログラムはこれを無視します。
drive-guard-pages-off = オフ：デバイス自身のページ用ルールのみ適用されます
drive-guard-pages-ask = ページの保護をやめますか？
drive-guard-pages-risk = ブラウザーが WebDAV のパスワードを知っている場合、1 つの共有フォルダーから開いたページが、他のフォルダー内のファイルを読み取ったり変更したりできます。
drive-guard-yes = オフにする

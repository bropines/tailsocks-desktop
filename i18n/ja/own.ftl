# Messages start with "own-".
own-title = 自分の共有フォルダー
own-info = ネットワーク内の他のデバイスはこれらのフォルダーを読み取れ、ルールで許可されていれば変更もできます。それらのデバイスでは Taildrive に表示されます。
own-info-when = フォルダーは、TailSocks とこのアカウントが動作している間のみ利用できます。TailSocks はウィンドウを閉じていてもバックグラウンドで動作します。ファイルは、このコンピューター上のあなたの権限で開かれます。
own-none-here = このバージョンのバックグラウンドプログラムはフォルダーを共有できません
own-line-off = 何も共有されていません
own-line-none = オンですが、現在共有しているフォルダーはありません
own-line-on = フォルダーを共有中です
own-line-problem = 現在フォルダーを共有できません
own-line-unknown = 共有してよいものが不明なため、何も共有されていません
own-switch = フォルダーを共有
own-add-first = 先にフォルダーを追加してください
own-impossible = 現在はできません。理由は上にあります
own-asking = 問い合わせ中…
own-not-known = フォルダーは不明です

# Why nothing can be shared. The end is the layer's code.
own-problem = 共有が動作していません
own-problem-other = 現在フォルダーを共有できません
own-problem-not_connected = アカウントが接続されていません
own-help-not_connected = アカウントを起動して接続してください。その後、フォルダーは再び共有されます。
own-problem-share_not_allowed = ネットワークがこのデバイスの共有を許可していません
own-help-share_not_allowed = ネットワークの管理者は、アクセスルール (nodeAttrs) でこのデバイスに drive:share 属性を付与できます。
own-problem-share_root = TailSocks が root で実行されています
own-help-share_root = root だけが読み取れるファイルも共有されてしまいます。TailSocks は通常のユーザーで起動してください。
own-problem-share_core = どの tailscaled が動いているか確実ではありません
own-help-share_core = 別の tailscaled が sudo や su を使おうとする可能性があります。アカウントを停止して、もう一度起動してください。
own-problem-share_failed = エラーです。TailSocks が再試行します
own-problem-share_consent = 同意した内容を読み取れません
own-help-share_consent = 何も共有されていません。これが解消しない場合は、共有をオフにしてやり直してください。
own-problem-share_running = 変更がまだ実行中の可能性があります
own-help-share_running = アクセスは終了しました。しかし、他のデバイスが開始したコピー、移動、削除などがまだ終わっていないか、フォルダーのサーバーがまだ閉じていません。ドライブが応答していない可能性があります。それまでは何も共有されません。終わらない場合は、ドライブを確認してコンピューターを再起動してください。
own-problem-share_unsaved = 保存できませんでした
own-help-share_unsaved = アクセスは終了しましたが、次に TailSocks を起動したときに再び共有される可能性があります。ディスクの空き容量を確認してから、共有をオフにしてください。

# If what was agreed to cannot be read
own-reset = オフにしてやり直す
own-reset-info = 問題が自然に解消しない場合に使います。
own-reset-button = オフにする…
own-reset-ask = 共有をオフにしてやり直しますか？
own-reset-ask-yes = オフにして忘れる
own-reset-ask-lost = TailSocks は、どのフォルダーに同意したか、リストの名前がどのフォルダーなのかを忘れます。
own-reset-ask-again = 再び共有するには、リストから各名前を削除して、そのフォルダーをもう一度追加してください。フォルダー自体とそのファイルはそのままです。
own-reset-ask-file = 読み取れないファイルも、このアカウントのデータフォルダーに drive-shares.damaged.json として残ります。同じ名前の古いものは置き換えられます。

own-shields = 受信接続がブロックされています
own-shields-line = 誰もフォルダーに到達できません
own-shields-info = アカウントが受信接続をブロックしているため、現在は誰もフォルダーに到達できません。そのような接続を許可すると、すぐに到達可能になります。

# The folders
own-folders = フォルダー
own-empty = フォルダー
own-empty-line = まだありません
own-served = 共有中
own-off = 現在共有されていません
own-new = 共有されていません: 他のプログラムが追加または変更しました
own-gone = フォルダーがありません
own-denied = フォルダーを読み取れません
own-ours = 共有されません: TailSocks のものです
own-silent = フォルダーが応答しません
own-unknown = 不明
own-agree = 新しいフォルダーがあります
own-agree-line = 他のプログラムが追加または変更しました
own-agree-info = TailSocks は、あなたが同意したフォルダーのみを共有します。別のプログラムが、これを追加したか、リンク先を変更しました。リスト内のすべてのフォルダーに同意するか、不要なものを削除できます。
own-agree-button = 確認して同意…
own-again = リストとアクセス
own-again-info = 誰かがネットワークまたはフォルダーのルールを変更した場合は、リストを更新して確認してください。
own-removed = このフォルダーはもうリストにありません

# A new folder
own-add = フォルダーを追加
own-add-line = 先に、誰がアクセスできるかが表示されます
own-add-info = 存在するフォルダーを選んでください。同意するまで何も共有されません。共有がオフだった場合、以前のフォルダーも再び共有されます。
own-folder = フォルダー
own-folder-none = フォルダーが選択されていません
own-bad-path = このフォルダーの名前は使用できません
own-name = 他の人に見せる名前
own-name-info = 他の人はこの名前でフォルダーを見ます。半角英字、数字、スペース、_、かっこが使えます。大文字は小文字になります。ネットワークのルールは、この名前そのものに適用されることがあります。
own-name-missing = 名前を入力してください
own-ready = このフォルダーを共有
own-ready-line = 先に確認があります
own-ready-button = 続ける…

# One folder
own-share = 共有フォルダー
own-real = これはリンクです。フォルダーの実体はここです: { $path }
own-rename = 新しい名前
own-rename-info = ネットワークの別のルールが新しい名前に適用される場合があります。そのため TailSocks は、先に誰がアクセスできるかを表示します。古い名前は使えなくなります。
own-rename-button = 名前を変更…
own-remove = リストから削除
own-remove-line = フォルダー自体は残ります
own-remove-info = ファイルをコピー中の相手も含め、アクセスはすぐに終了します。すべての共有フォルダーが一時的に切断されます。
own-remove-button = 削除
own-warning = ご確認ください
own-warn-home = ホームフォルダーが含まれています
own-warn-home-info = これはホームフォルダーか、その内側です。他のプログラムの鍵、パスワード、設定が含まれます。そこでファイルを変更できる人は、あなたのプログラムに何かを実行させることもできます。
own-warn-system = システムのフォルダーが含まれます
own-warn-system-info = このフォルダーはシステムのものか、システムのフォルダーを含んでいます。
own-warn-data = TailSocks のデータフォルダーが含まれています
own-warn-data-info = このフォルダーには、鍵やパスワードを含む TailSocks のデータフォルダーが入っています。TailSocks はリンクがそこに通じている場合も含めてそれを除外し、他のすべてを共有します。他の場所にあるそのフォルダーのコピーは認識しません。
own-warn-read-only = このフォルダーは変更できません
own-warn-read-only-info = あなたの権限ではフォルダー自体は変更できませんが、中のファイルやフォルダーは変更される可能性があります。

# Who has access
own-access = 現在アクセスできる相手
own-access-info = これは、現在わかっているデバイスについてネットワークのルールが示す内容です。ルールはいつでも変わり、新しいデバイスが加わることもあります。ルールを変更できるのはネットワークの管理者だけです。
own-access-unknown = 現在誰がアクセスできるか不明です: { $reason }
own-access-not-asked = 現在誰がアクセスできるか不明です
own-access-none = 現在アクセスできる既知のデバイスはありません
own-access-some = 変更できるデバイス: { $write }、読み取りのみ: { $read }
own-access-part = 変更可能: { $write }、読み取りのみ: { $read }、未確認: { $unchecked }
own-device-write = { $name }: 読み取り、変更、削除が可能
own-device-read = { $name }: 読み取りのみ可能
own-device-more = ほか: { $count }

# The question
own-ask = ネットワークに共有しますか？
own-ask-yes = 共有する
own-ask-again = 前回の確認以降に変更がありました。もう一度ご確認ください。
own-ask-folder = “{ $name }” はフォルダー { $path } です
own-ask-gone = 現在フォルダーがありません。戻ってきたらすぐに共有されます。
own-ask-denied = 現在フォルダーを読み取れません: { $reason }。読み取れるようになったらすぐに共有されます。
own-ask-silent = 現在フォルダーが応答しないため、ホームフォルダーが含まれているかなど、その他のことは不明です。応答したらすぐに共有されます。
own-ask-change = 書き込める人は、あなたのファイルを変更・削除することもできます。元に戻せない場合があります。
own-ask-rules = 誰が読み取れ、誰が書き込めるかは、ネットワークのルール (tailscale.com/cap/drive のグラント) だけが決めます。ルールはいつでも変わり、新しいデバイスが加わることもあります。このコンピューターの Taildrive には “読み取り専用” はありません。
own-ask-links = フォルダー内のリンクは、フォルダーの外を指していても機能します。その場合、リンク先も共有されますが、TailSocks のデータフォルダーは決して共有されません。

# On the page of what is reachable
own-fact = 共有フォルダー (Taildrive)
own-fact-hint = ネットワークのルールが許可するデバイスは、これらのフォルダーを読み取れ、場合によっては変更もできます。“ファイル” ページで確認でき、アクセスを終了できます。
own-fact-on = フォルダー: { $count } 件、誰が使えるかはルールで決まります
own-read-only = 読み取り専用
own-read-only-hint = デバイスはこのフォルダーを読めますが、ファイルの変更や削除はできません。

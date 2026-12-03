# Messages start with "xfer-". They are about transferring files: typed paths, several downloads and their folder, the file manager, and notifications.

# A typed path
xfer-path = この共有フォルダー内のパス
xfer-path-go = 移動
xfer-path-info =
    開いている共有フォルダーから始まり、名前の間は「/」で区切ります（例：2026/photos）。空欄にすると共有フォルダー自体を開きます。
    別のデバイス、別の共有フォルダー、またはこのコンピューターには移動できません。
xfer-path-local = これは共有フォルダーのパスではなく、このコンピューターのパスです。
xfer-path-url = これはアドレスです。フォルダーの名前のみを入力してください。
xfer-path-up = パスは上の階層に移動できません。共有フォルダーから、「.」や「..」を使わずに入力してください。
xfer-path-name = パス内の名前が使用できません。

# Several downloads
xfer-choose = 複数選択
xfer-choose-one = 選択：{ $name }
xfer-choose-page = このページを選択
xfer-choose-info =
    「選択をダウンロード」をクリックするまで、何もダウンロードされません。選択は、このフォルダーのすべてのページで保持されます。
    フォルダーはまず数えられ、その後 TailSocks が確認します。ファイルのみの場合はすぐに開始されます。
xfer-download-chosen = 選択をダウンロード：{ $count }
xfer-chosen = 選択したものをダウンロード
xfer-chosen-files = 選択したファイル：{ $count }
xfer-chosen-without = ダウンロードできないフォルダー：{ $count }
xfer-chosen-new = 各フォルダーは新しいフォルダーに入ります。何も置き換えられません。いずれかが失敗しても、他は続行されます。
xfer-not-begun = ダウンロードに追加されなかったもの：{ $count }
xfer-at-once = 同時ダウンロード数
xfer-at-once-info = 単独でダウンロードする各ファイルは 1 つと数え、フォルダー全体も 1 つと数えます（その中のファイルは順番にダウンロードされます）。数を減らしても、すでに実行中のダウンロードは続行されます。

# Where they are saved
xfer-folder-kept = TailSocks は、このアカウントについてこのフォルダーを記憶します。
xfer-folder-old = バックグラウンドプログラムが古すぎてこのフォルダーを記憶できないため、ウィンドウを閉じると忘れられます。
xfer-folder-refused = 何もダウンロードされませんでした：このフォルダーにはファイルを保存できません
xfer-folder-choose = フォルダーを選択してダウンロード…

# Notifications. The lock screen shows them, so they have only numbers.
xfer-sent-done = 送信したファイル：{ $count }。
xfer-sent-failed = 送信されなかったファイル：{ $count }。
xfer-sent-unsure = 届いた可能性があるが不明なファイル：{ $count }。
xfer-loaded-done = 完了したダウンロード：{ $count }。
xfer-loaded-failed = 失敗したダウンロード：{ $count }。
xfer-loaded-unsure = 一部が除外されたダウンロード：{ $count }。

# The template for Taildrive in the admin console
xfer-policy = ルールのテンプレート…
xfer-policy-info = このボタンは、管理コンソールでテンプレート「個人のデバイス間の Taildrive」を開きます。それ自体では何も変更しません：そこで追加される内容を確認し、他のポリシー変更と同様に保存します。
xfer-policy-server = 管理コンソールには Taildrive のテンプレートがありますが、Tailscale 自身のサーバー上のネットワークのみが対象です。
xfer-policy-hidden = 管理コンソールにこれらのルールのテンプレートがあります。表示するには、設定 → { $category } で「{ $switch }」をオンにしてください。
xfer-policy-none = 「{ $name }」のネットワークのルールを変更できるプロファイルはありません
xfer-policy-how = トークンまたはクライアントシークレットを持つ Tailscale のプロファイルが必要です。そのプロファイルで「変更を許可」をオンにしてください。ここに追加するか、既存のものを変更してから、このメッセージで選択してください。
xfer-policy-which = 「{ $name }」のネットワークに対応するプロファイルはどれですか？
xfer-policy-check = プロファイル「{ $profile }」が「{ $name }」のネットワークのものであることを確認してください。まだ何も変更されていません。
xfer-policy-missing = このバージョンのバックグラウンドプログラムには Taildrive のテンプレートがありません

# The WebDAV proxy in the file manager
xfer-dav = ファイルマネージャーで開く
xfer-dav-open = 接続…
xfer-dav-info = Finder またはデスクトップのファイルマネージャーが、上のアドレスを開きます。システムは、そこで切断するまで、共有フォルダーをサーバーとして表示します。
xfer-dav-password = システムがユーザー名とパスワードを求めます。上の名前を入力し、ここでコピーしたパスワードを貼り付けてください。TailSocks はパスワードをどのプログラムにも渡しません。システムが保存を提案することがあります。
xfer-dav-asked = システムの確認に答えてください
xfer-dav-closed = まず上のプロキシを開放してください
xfer-dav-address = そのアドレスはこのコンピューターのものではありません
xfer-dav-windows = エクスプローラーはこのようなアドレスにパスワードを送信しません
xfer-dav-no-webdav = ファイルマネージャーに WebDAV がありません：gvfs-backends または gvfs がありません
xfer-dav-unknown = このデスクトップのファイルマネージャーが不明です。上のアドレスを使ってください。

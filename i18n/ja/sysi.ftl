# Messages start with "sysi-". They are about the menus of the system.

sysi-title = メニューとホットキー
sysi-line = ファイルマネージャーからのファイル送信、リンク、ホットキー

# The name of the item in the menu of a file on Windows. The Finder and the
# file managers of Linux have the same one, see packaging/.
sysi-send = TailSocks で送信

sysi-links = tailsocks:// リンクを開く
sysi-links-hint = プログラムや Web サイトから TailSocks のページを開けるようになります。リンクはページを開くだけです。何も変更、入力、送信せず、アカウントも開始しません。レジストリのあなたのクラスにキー「tailsocks」が追加され、オフにすると削除されます。他のユーザーには影響しません。
sysi-menu = ファイルのメニューに「TailSocks で送信」
sysi-menu-hint = ファイルを指定して送信用のウィンドウを開きます。デバイスを選んで「送信」をクリックするまで、何も送信されません。Windows 11 では「その他のオプションを確認」の中にあります。ファイルが 15 個を超えると Windows は表示しません：その場合は「送る」を使ってください。レジストリのあなたのクラスにキーが追加され、オフにすると削除されます。他のユーザーには影響しません。
sysi-send-to = 「送る」に TailSocks
sysi-send-to-hint = 選択したすべてのファイルを指定して送信用のウィンドウを開きます。デバイスを選んで「送信」をクリックするまで、何も送信されません。あなたの「送る」フォルダーにショートカットが追加され、オフにすると削除されます。
sysi-finder = Finder から送信
sysi-finder-line = ファイルのメニューと「サービス」に表示
sysi-finder-hint = 「TailSocks で送信」はアプリに付属しており、TailSocks が「アプリケーション」フォルダーにあれば macOS が表示します。送信用のウィンドウを開くだけです。デバイスを選んで「送信」をクリックするまで、何も送信されません。macOS の設定（キーボード、キーボードショートカット、サービス、ファイルとフォルダ）でオフにできます。アプリを削除すると消えます。
sysi-linux = ファイルマネージャーから送信
sysi-linux-line = TailSocks のフォルダーで「./menu.sh add」を実行してください
sysi-linux-hint = Nautilus、Nemo、Caja、Dolphin、Thunar（インストールされている場合）のメニューに「TailSocks で送信」を、デスクトップのメニューに TailSocks を追加します。Nautilus、Nemo、Caja では「スクリプト」に、Thunar では「送る」にあります。送信用のウィンドウを開くだけです。デバイスを選んで「送信」をクリックするまで、何も送信されません。削除するには「./menu.sh remove」を実行してください。

sysi-checking = システムに問い合わせ中…
sysi-failed = 変更に失敗しました
sysi-add = 追加
sysi-remove = 削除
sysi-repair = 修復
sysi-use-this = これを使う
sysi-part = 一部のみ存在します
sysi-part-hint = 変更が完了していません。「修復」で足りないものを追加し、「削除」で残りを削除します。
sysi-copy = 別のコピーが起動されます：{ $program }
sysi-replaces = 現在は TailSocks の別のコピーが起動されます：{ $program }。この後は、下のものが起動されます。
sysi-other = TailSocks が追加したものではありません：{ $what }
sysi-other-hint = TailSocks は、自身が追加していないエントリを変更も削除もしません。これは、そのプログラム自身か、レジストリで変更してください。
sysi-not-chosen = Windows は別のものを使っています：{ $what }
sysi-not-chosen-hint = TailSocks はエントリを追加しましたが、これらのリンクには別のプログラムが選択されています。Windows の設定の「アプリ」→「既定のアプリ」で TailSocks を選択してください。

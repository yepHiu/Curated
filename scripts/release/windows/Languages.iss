[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "chinesesimp"; MessagesFile: "{#CuratedWindowsSupport}\languages\ChineseSimplified.isl"
Name: "japanese"; MessagesFile: "compiler:Languages\Japanese.isl"

[CustomMessages]
english.LaunchApp=Launch %1
chinesesimp.LaunchApp=启动 %1
japanese.LaunchApp=%1 を起動

english.AdditionalOptions=Additional options:
chinesesimp.AdditionalOptions=附加选项：
japanese.AdditionalOptions=追加オプション:

english.AutoStartServer=Start Curated Server automatically at Windows sign-in (quiet tray mode)
chinesesimp.AutoStartServer=登录 Windows 时自动静默启动 Curated Server（托盘模式）
japanese.AutoStartServer=Windows サインイン時に Curated Server を自動起動する（トレイ常駐）

english.AutoStartFailed=Server was installed, but automatic startup could not be enabled. Check General settings in Curated Server.
chinesesimp.AutoStartFailed=Server 已安装，但未能启用开机自启。请在 Curated Server 通用设置中检查。
japanese.AutoStartFailed=Server はインストールされましたが、自動起動を有効にできませんでした。Curated Server の一般設定を確認してください。

english.UninstallRunning=%1 is currently running. Please exit it (including from the system tray) and select Retry to continue uninstalling, or Cancel to abort.
chinesesimp.UninstallRunning=%1 正在运行。请先退出程序（包括系统托盘中的驻留实例），然后点击“重试”继续卸载，或点击“取消”中止。
japanese.UninstallRunning=%1 は現在実行中です。システムトレイを含めてアプリを終了してから「再試行」を押すか、「キャンセル」でアンインストールを中止してください。

english.FullProgressTitle=Installing Curated
chinesesimp.FullProgressTitle=正在安装 Curated
japanese.FullProgressTitle=Curated をインストール中

english.FullProgressSubtitle=Please wait while Curated components are installed.
chinesesimp.FullProgressSubtitle=正在安装 Curated 组件，请稍候。
japanese.FullProgressSubtitle=Curated コンポーネントをインストールしています。しばらくお待ちください。

english.FullCloseQuestion=Allow Setup to close the Curated components it needs to update? Playback and background tasks may stop and clients may disconnect. Save your work before continuing.
chinesesimp.FullCloseQuestion=允许安装程序关闭需要更新的 Curated 组件吗？播放和后台任务可能中断，客户端可能断开连接。请先保存工作。
japanese.FullCloseQuestion=更新に必要な Curated コンポーネントの終了を許可しますか？再生やバックグラウンド処理が中断され、接続が切れる場合があります。先に作業を保存してください。

english.FullCloseDeclined=Setup did not close any applications. Retry to confirm or cancel Setup.
chinesesimp.FullCloseDeclined=安装程序未关闭任何应用。请重试以确认，或取消安装。
japanese.FullCloseDeclined=アプリは終了していません。再試行して確認するか、セットアップをキャンセルしてください。

english.FullPreparing=Preparing installation and checking migration state...
chinesesimp.FullPreparing=正在准备安装并检查迁移状态...
japanese.FullPreparing=インストールの準備と移行状態の確認中...

english.FullInstallingServer=Installing Curated Server (1/2)...
chinesesimp.FullInstallingServer=正在安装 Curated Server (1/2)...
japanese.FullInstallingServer=Curated Server をインストール中 (1/2)...

english.FullInstallingDesktop=Installing Curated Desktop (2/2)...
chinesesimp.FullInstallingDesktop=正在安装 Curated Desktop (2/2)...
japanese.FullInstallingDesktop=Curated Desktop をインストール中 (2/2)...

english.FullFinishing=Finalizing installation...
chinesesimp.FullFinishing=正在完成安装配置...
japanese.FullFinishing=インストール設定を完了中...

english.LegacyDetected=An older all-in-one Curated installation was found. Use the published Curated Full 1.7.3 once to migrate, then update Server and Desktop independently.
chinesesimp.LegacyDetected=检测到旧版 Curated 一体安装。请先使用已发布的 Curated Full 1.7.3 完成一次迁移，再分别更新 Server 和 Desktop。
japanese.LegacyDetected=旧バージョンの一体型 Curated が検出されました。公開された Curated Full 1.7.3 で一度移行を完了してから、Server と Desktop を個別に更新してください。

english.NewerInstalled=A newer Curated %1 is already installed. Downgrade was cancelled.
chinesesimp.NewerInstalled=已安装更新版本的 Curated %1，已取消降级安装。
japanese.NewerInstalled=より新しいバージョンの Curated %1 が既にインストールされています。ダウングレードは中止されました。

english.UpgradeTitle=Upgrade your existing Curated
chinesesimp.UpgradeTitle=升级现有 Curated
japanese.UpgradeTitle=既存の Curated をアップグレード

english.UpgradeSubtitle=Keep your original library and settings
chinesesimp.UpgradeSubtitle=保留原有资料库和设置
japanese.UpgradeSubtitle=既存のライブラリと設定を保持します

english.UpgradeDetails=Confirm the original data directory (containing data and config). Setup will close the old Curated, verify a backup, uninstall the old program and install Server and Desktop. Windows may request permission to remove the old program. Your media files stay in place.
chinesesimp.UpgradeDetails=请确认原数据目录（包含 data 和 config）。安装程序将关闭旧版 Curated、创建并校验备份、卸载旧程序，然后安装 Server 和 Desktop。卸载旧程序时 Windows 可能请求管理员权限。您的媒体文件保持原位。
japanese.UpgradeDetails=元のデータフォルダ（data と config を含む）を確認してください。セットアップは旧 Curated を終了し、バックアップを検証して旧プログラムをアンインストールした後、Server と Desktop をインストールします。旧プログラムの削除時に管理者権限を求められる場合があります。メディアファイルはそのまま保持されます。

english.DataDirectory=Original data directory:
chinesesimp.DataDirectory=原数据目录：
japanese.DataDirectory=元のデータフォルダ:

english.ConfigTitle=Custom Server configuration
chinesesimp.ConfigTitle=自定义 Server 配置
japanese.ConfigTitle=カスタム Server 設定

english.ConfigSubtitle=Only needed if the old Server used -config
chinesesimp.ConfigSubtitle=仅在旧 Server 使用 -config 参数时需要
japanese.ConfigSubtitle=旧 Server で -config を使用していた場合のみ必要です

english.ConfigDetails=Select the same runtime configuration file if you previously started Server with -config. Otherwise leave this blank. Custom filesystem paths must be absolute and outside the old program directory.
chinesesimp.ConfigDetails=如果之前通过 -config 启动 Server，请选择原运行配置文件，否则留空。配置中的文件路径须为绝对路径，且位于旧程序目录之外。
japanese.ConfigDetails=以前 -config 付きで Server を起動していた場合は同じ設定ファイルを選択してください。そうでなければ空欄のままにしてください。カスタムパスは旧プログラムフォルダ外の絶対パスである必要があります。

english.ConfigFile=Original runtime configuration (optional):
chinesesimp.ConfigFile=原运行配置文件（可选）：
japanese.ConfigFile=元の実行設定ファイル（任意）:

english.ConfigFilter=Configuration files|*.json;*.cfg;*.yaml|All files|*.*
chinesesimp.ConfigFilter=配置文件|*.json;*.cfg;*.yaml|所有文件|*.*
japanese.ConfigFilter=設定ファイル|*.json;*.cfg;*.yaml|すべてのファイル|*.*

english.UpgradeFailed=The Curated upgrade could not finish. Resolve the following error and run Full again. Your migration records and backups are retained.
chinesesimp.UpgradeFailed=Curated 升级未完成。请处理以下错误后重新运行 Full。迁移记录和备份已保留。
japanese.UpgradeFailed=Curated のアップグレードを完了できませんでした。次のエラーを解決してから Full を再実行してください。移行記録とバックアップは保持されています。

english.VersionUnreadable=%1: installed version could not be read.
chinesesimp.VersionUnreadable=%1：无法读取已安装版本。
japanese.VersionUnreadable=%1: インストール済みバージョンを読み取れませんでした。

english.InstallerStartFailed=%1: could not start installer.
chinesesimp.InstallerStartFailed=%1：无法启动安装程序。
japanese.InstallerStartFailed=%1: インストーラーを起動できませんでした。

english.InstallerFailed=%1: installer failed with code %2.
chinesesimp.InstallerFailed=%1：安装失败，错误码 %2。
japanese.InstallerFailed=%1: インストールに失敗しました（エラーコード %2）。

english.ServerFailed=Desktop was not changed. Existing components and library data were kept. Resolve the error and run Full again.
chinesesimp.ServerFailed=Desktop 未更改，现有组件及资料库数据已保留。请处理错误后重新运行 Full。
japanese.ServerFailed=Desktop は変更されていません。既存のコンポーネントとライブラリデータは保持されています。エラーを解決してから Full を再実行してください。

english.DesktopFailed=Server is installed. Existing components and library data were kept. Run Full again to retry Desktop.
chinesesimp.DesktopFailed=Server 已安装，现有组件及资料库数据已保留。请重新运行 Full 以重试 Desktop 安装。
japanese.DesktopFailed=Server はインストールされました。既存のコンポーネントとライブラリデータは保持されています。Desktop を再試行するには Full を再実行してください。

english.CloseFailed=Could not close the running Curated. Exit it from the tray and retry. No program files have been replaced.
chinesesimp.CloseFailed=无法关闭正在运行的 Curated。请从托盘退出后重试。程序文件尚未替换。
japanese.CloseFailed=実行中の Curated を終了できませんでした。トレイから終了して再試行してください。プログラムファイルはまだ置き換えられていません。

english.InstallIntroduction=Install %1 %2. Choose the installation folder on the next page.
chinesesimp.InstallIntroduction=即将安装 %1 %2。您可以在下一页选择安装位置。
japanese.InstallIntroduction=%1 %2 をインストールします。次のページでインストール先フォルダを選択してください。

english.ExistingVersion=Installed version: %1%nVersion to install: %2
chinesesimp.ExistingVersion=已安装版本：%1%n本次安装版本：%2
japanese.ExistingVersion=インストール済みバージョン: %1%n今回インストールするバージョン: %2

english.TargetVersion=Version to install: %1
chinesesimp.TargetVersion=本次安装版本：%1
japanese.TargetVersion=インストールするバージョン: %1

english.DesktopPurpose=Desktop connects to an existing Curated Server. It does not install or stop Server.
chinesesimp.DesktopPurpose=Desktop 用于连接已有的 Curated Server，不包含 Server。
japanese.DesktopPurpose=Desktop は既存の Curated Server に接続するためのクライアントです。Server のインストールや停止は行いません。

english.ServerPurpose=Server manages your library and provides its web interface. Desktop is installed separately.
chinesesimp.ServerPurpose=Server 管理资料库并提供网页界面。Desktop 可另外安装。
japanese.ServerPurpose=Server はライブラリを管理し、Web インターフェースを提供します。Desktop は個別にインストールします。

english.ChooseDirectory=Choose a program folder. Library data and media are stored separately.
chinesesimp.ChooseDirectory=请选择程序安装位置。资料库数据和媒体文件与程序分开保存。
japanese.ChooseDirectory=プログラムのインストール先を選択してください。ライブラリデータとメディアファイルは別に保存されます。

english.KeepDirectory=To update or reinstall, keep the existing folder:%n%1%nMoving an existing installation is not supported. Return to the folder page and use this location.
chinesesimp.KeepDirectory=升级或重新安装需沿用原位置：%n%1%n当前不支持直接迁移已安装程序。请返回目录页并使用原位置。
japanese.KeepDirectory=更新または再インストールでは既存のフォルダを維持する必要があります:%n%1%nインストール先の移動はサポートされていません。フォルダ選択画面に戻り、この場所を指定してください。

english.DirectoryNotEmpty=Choose an empty folder dedicated to this component. The selected folder already contains files.
chinesesimp.DirectoryNotEmpty=请选择此模块专用的空文件夹。所选文件夹已包含文件，不能直接覆盖。
japanese.DirectoryNotEmpty=このコンポーネント専用の空のフォルダを選択してください。選択したフォルダには既にファイルが含まれています。

english.FreshInstall=&Install
chinesesimp.FreshInstall=安装(&I)
japanese.FreshInstall=インストール(&I)

english.UpgradeInstall=&Upgrade
chinesesimp.UpgradeInstall=升级(&I)
japanese.UpgradeInstall=アップグレード(&I)

english.Reinstall=&Reinstall
chinesesimp.Reinstall=重新安装(&I)
japanese.Reinstall=再インストール(&I)

english.DesktopKeepData=Saved Server connections and client settings are kept. Server is not updated.
chinesesimp.DesktopKeepData=将保留已保存的服务器连接和客户端设置，不会更新 Server。
japanese.DesktopKeepData=保存済みのサーバー接続とクライアント設定は保持されます。Server は更新されません。

english.ServerKeepData=Your existing library, settings and media files are kept. Desktop is not updated.
chinesesimp.ServerKeepData=将保留现有资料库、设置和媒体文件，不会更新 Desktop。
japanese.ServerKeepData=既存のライブラリ、設定、メディアファイルは保持されます。Desktop は更新されません。

english.OverwriteQuestion=Continue to replace the installed program files with this version?
chinesesimp.OverwriteQuestion=是否继续覆盖原程序文件并升级到本次版本？
japanese.OverwriteQuestion=インストール済みのプログラムファイルをこのバージョンで上書きしますか？

english.ReinstallQuestion=This version is already installed. Reinstall its program files without resetting user data?
chinesesimp.ReinstallQuestion=已安装相同版本。是否重新安装程序文件并保留用户数据？
japanese.ReinstallQuestion=このバージョンは既にインストールされています。ユーザーデータを初期化せずにプログラムファイルを再インストールしますか？

english.RunningTitle=Close the running application
chinesesimp.RunningTitle=关闭正在运行的程序
japanese.RunningTitle=実行中のアプリを終了

english.RunningSubtitle=Program files will not be replaced until the application exits.
chinesesimp.RunningSubtitle=确认程序退出后才会替换文件。
japanese.RunningSubtitle=アプリの終了を確認するまでファイルは置き換えられません。

english.RunningDetails=%1 is running, possibly in the tray. Select Close app to close it and continue installation, or exit it yourself and select Check again.
chinesesimp.RunningDetails=%1 正在运行，可能已隐藏到托盘。点击“关闭程序”退出并继续安装，或自行从托盘退出再点击“重新检查”。
japanese.RunningDetails=%1 が実行中です（トレイに常駐している場合があります）。「アプリを終了」を押して続行するか、手動で終了してから「再確認」を押してください。

english.ServerImpact=Clients will temporarily disconnect. Playback, uploads and background work may be interrupted. Finish current work before continuing.
chinesesimp.ServerImpact=客户端将暂时断开连接，播放、上传和后台任务可能中断。请完成当前操作后继续。
japanese.ServerImpact=クライアントは一時的に切断され、再生・アップロード・バックグラウンド処理が中断される場合があります。作業を完了してから続行してください。

english.DesktopImpact=Save unfinished edits before continuing. Desktop windows and playback will close. Server will keep running.
chinesesimp.DesktopImpact=请先保存未完成的编辑。Desktop 窗口和播放将关闭，Server 会继续运行。
japanese.DesktopImpact=未保存の編集内容を保存してから続行してください。Desktop ウィンドウと再生は閉じられますが、Server は稼働を続けます。

english.CloseContinue=&Close app
chinesesimp.CloseContinue=关闭程序(&I)
japanese.CloseContinue=アプリを終了(&I)

english.ContinueInstall=&Install
chinesesimp.ContinueInstall=继续安装(&I)
japanese.ContinueInstall=インストール続行(&I)

english.Recheck=Check again
chinesesimp.Recheck=重新检查
japanese.Recheck=再確認

english.StoppedDetails=The application has exited. Continue to install.
chinesesimp.StoppedDetails=程序已退出，可以继续安装。
japanese.StoppedDetails=アプリは終了しました。インストールを続行できます。

english.ProbeFailed=Unable to verify or close this installation safely. Check the details, exit it from its tray if necessary, then try again. No program files have been replaced.
chinesesimp.ProbeFailed=无法确认或关闭此安装实例。请查看详情，必要时从托盘退出后重新检查。程序文件尚未替换。
japanese.ProbeFailed=このインストール状態を安全に確認または終了できませんでした。詳細を確認し、必要に応じてトレイから終了して再試行してください。ファイルは変更されていません。

english.ClosingTitle=Closing the application
chinesesimp.ClosingTitle=正在关闭程序
japanese.ClosingTitle=アプリを終了中

english.ClosingDetails=Requesting a normal exit. Please wait. Program files have not been replaced.
chinesesimp.ClosingDetails=正在请求正常退出，请稍候。程序文件尚未替换。
japanese.ClosingDetails=正常終了を要求しています。しばらくお待ちください。プログラムファイルはまだ置き換えられていません。

english.RunningAgain=The application is running. Go back and continue to the close step. Silent installations require /CLOSECURATED=1 to allow shutdown. No files have been replaced.
chinesesimp.RunningAgain=程序正在运行，请返回并进入关闭步骤。静默安装需显式传入 /CLOSECURATED=1 才允许退出程序。文件尚未替换。
japanese.RunningAgain=アプリが実行中です。前の画面に戻って終了手順を実行してください。サイレントインストールで終了を許可するには /CLOSECURATED=1 が必要です。ファイルは変更されていません。

english.InstallationChanged=The installed version or location changed while Setup was open. Cancel and restart Setup to confirm the new installation.
chinesesimp.InstallationChanged=安装器打开期间，已安装版本或位置发生变化。请取消并重新运行安装器，确认新的安装信息。
japanese.InstallationChanged=セットアップ起動中にインストール済みバージョンまたは場所が変更されました。キャンセルしてセットアップを再起動してください。

english.InstallationUnreadable=The existing installation version or location cannot be read. No program was closed or replaced. Resolve the installation registration before retrying.
chinesesimp.InstallationUnreadable=无法读取现有安装的版本或位置，未关闭或替换程序。请检查安装登记信息后重试。
japanese.InstallationUnreadable=既存のバージョンまたはインストール場所を読み取れませんでした。アプリは終了も置換もされていません。登録状態を確認してから再試行してください。

english.DowngradeDetails=Installed version: %1%nThis package: %2%nA newer version is already installed. Downgrade was cancelled.
chinesesimp.DowngradeDetails=已安装版本：%1%n本安装包版本：%2%n已安装较新版本，不能使用本安装包覆盖降级。
japanese.DowngradeDetails=インストール済みバージョン: %1%nこのパッケージ: %2%nより新しいバージョンが既にインストールされているため、ダウングレードは中止されました。

english.CancelledAfterStop=Setup has requested application shutdown. If you cancel, the original program files remain but the application may already be closed. You can reopen the original version from the Start menu.
chinesesimp.CancelledAfterStop=安装器已请求退出程序。取消后原程序文件仍在，但程序可能已经关闭，您可以从开始菜单重新打开原版本。
japanese.CancelledAfterStop=セットアップはアプリの終了を要求しました。キャンセルしても元のプログラムファイルは残りますが、アプリは終了している可能性があります。スタートメニューから再度起動できます。

english.InvalidDirectory=The installation folder cannot be used. Choose a dedicated local folder and review the details below.
chinesesimp.InvalidDirectory=此安装位置不可用。请选择专用的本地文件夹，并查看下方原因。
japanese.InvalidDirectory=このインストール先は使用できません。専用のローカルフォルダを選択し、以下の詳細を確認してください。

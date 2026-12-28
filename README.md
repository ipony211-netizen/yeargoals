# 年度目标（macOS · MyGo + Supabase）

一个用 Go / MyGo 原生 UI 写的年度量化目标管理应用，数据通过 Supabase 在多设备间同步。

## 功能

- 按年份设定可量化的目标（名称、目标数值、单位、备注）
- 每天填写每个目标完成了多少，实时计算累计值与完成率、进度条和柱状图
- 年终总结：已完成 / 未完成数量、平均完成率、逐项最终结果
- 一键把今年目标复制到下一年，再按需增删修改
- 邮箱注册/登录，Supabase 行级安全策略保证每个账号只看得到自己的数据
- 个人资料：昵称、预设头像或上传自定义照片，存于 Supabase `user_metadata` / Storage，跨设备同步
- 6 套命名配色主题（深海蓝 / 森林绿 / 落日橙 / 樱花粉 / 紫罗兰 / 石墨灰），一键切换全界面强调色并随账号同步
- 「关于」页显示版本号，启动时自动检查 GitHub Release 签名更新并弹窗一键安装重启
- 本地缓存 + 令牌自动刷新，断网时仍能打开查看上次同步的数据

## 一次性配置 Supabase

1. 打开 https://supabase.com 免费创建项目（记住数据库密码，区域选离自己近的）。
2. 左侧 **SQL Editor** → New query，把 `supabase/schema.sql` 全文粘贴执行。
3. 左侧 **Settings → API**，记下：
   - **Project URL**（形如 `https://xxxx.supabase.co`）
   - **anon / public key**（形如 `eyJhbGciOi…`）
4. （可选）左侧 **Authentication → Providers → Email**，把 **Confirm email** 关掉，这样注册后可直接登录，不必收确认邮件。
5. （可选，用于上传自定义头像）再在 **SQL Editor** 执行 `supabase/storage.sql`，创建头像存储桶和权限；只使用预设头像可跳过这步。
6. （用于「忘记密码」邮件链接）在 **Authentication → URL Configuration** 把 **Site URL** 设为 `https://ipony211-netizen.github.io/yeargoals/reset.html`，并在 **Redirect URLs** 添加同一地址；这样重置邮件链接会打开配套的密码重置网页。可按需要另加 `yeargoals://reset-password` 让 macOS 直接唤起 App。

## 运行

```bash
go tool mygo dev
```

首次打开登录界面里填上面两项，再用邮箱注册/登录即可。配置与登录态保存在 `~/Library/Application Support/yeargoals/config.json`，之后自动登录。

打包成 macOS App：

```bash
go tool mygo build -platform darwin/universal   # Apple Silicon + Intel，生成 .app 和 .dmg
```

打包 Android APK（需要 Android SDK + JDK 17 + NDK，通过 `ANDROID_HOME` / `ANDROID_NDK_HOME` / `JAVA_HOME` 指定）：

```bash
go tool mygo build -platform android/arm64      # 生成 15 MB 的 .apk 和 .aab
```

签名自动更新：

- `mygo.json` 中 `updates.publicKey` 是公钥；对应私钥 `mygo-update.key` 保存在本机 `~/Library/Application Support/mygo/update-keys/`，**不要提交到仓库**，丢失后已安装应用将无法再验证更新。
- 发布新版时以 `MYGO_UPDATER_PRIVATE_KEY="$(cat .../mygo-update.key)"` 构建 macOS 版，会额外生成 `yeargoals-<版本>-darwin-universal.tar.gz` 和 `update-darwin-universal.json`，把它们连同 `.dmg` 上传到对应 `v<版本>` 的 GitHub Release。

## 数据模型

- `goals`：年份、标题、目标数值、单位、分类、备注
- `entries`：目标 ID、日期（YYYY-MM-DD）、当天完成量；`(goal_id, day)` 唯一，重复填写会覆盖当天数值
- 两张表都开启 RLS，仅允许 `auth.uid() = user_id` 的行

## 后续扩展

当前支持 macOS 和 Android（同一份 Go 代码、同一 Supabase 账号同步）；后续可用 `go tool mygo dev -platform ios` 适配 iOS。

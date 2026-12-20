# 正式 Release 签名与 Keystore 备份

适用：v1.1.0 起控制器 App 的正式 Release APK（v1.1.0 为内部基线，未对外发布；v1.1.1 是首个对外正式签名版本）。v1.0.x 及以前使用 debug 签名。

## 1. 正式证书

| 项目 | 值 |
|---|---|
| Keystore 别名 | `miobpf-release` |
| Keystore 格式 | PKCS12（`.p12`） |
| 密钥算法 | RSA 4096，`SHA256withRSA` |
| 证书主题 / 签发者 | `CN=MioBPF Release, OU=Android Release Signing, O=MioBPF, C=CN`（自签名） |
| 有效期（UTC） | 2026-12-20 11:13:21 至 2056-12-12 11:13:21（30 年） |
| 证书 SHA-256 | `DC:E6:09:9E:35:F0:1D:40:B0:6B:23:D9:00:66:44:7C:56:5D:6F:0A:0A:B5:F7:91:1D:54:8B:61:08:0F:26:E9` |

指纹是公开信息。每个正式 APK 发布前都要校验签名者证书的 SHA-256 与上表一致，不能只看"已签名"：

```sh
apksigner verify --verbose --print-certs dist/MioBPF-Controller-v1.1.2.apk
# 期望：Verifies；APK Signature Scheme v2: true；Number of signers: 1
# V2 Signer: certificate DN: CN=MioBPF Release, OU=Android Release Signing, O=MioBPF, C=CN
# V2 Signer: certificate SHA-256 digest: dce6099e35f01d40b06b23d90066447c565d6f0a0ab5f7911d548b61080f26e9
```

旧 v1.0.27 APK 的签名者是 `C=US, O=Android, CN=Android Debug`（SHA-256 `ba4b51e502f9767cce0ed3579da1300fd0fde72abb7f0176c20781a212235198`），与新证书不同。

## 2. 构建时提供密钥

`controller/app/build.gradle.kts` 为 Release 构建单独创建 `release` signingConfig；每个字段优先读环境变量，否则读未跟踪的 `controller/keystore.properties`：

| 含义 | 环境变量 | properties 键 |
|---|---|---|
| keystore 文件 | `MIOBPF_RELEASE_STORE_FILE` | `storeFile` |
| keystore 密码 | `MIOBPF_RELEASE_STORE_PASSWORD` | `storePassword` |
| 密钥别名 | `MIOBPF_RELEASE_KEY_ALIAS` | `keyAlias` |
| 密钥密码 | `MIOBPF_RELEASE_KEY_PASSWORD` | `keyPassword` |

- `storeFile` 相对路径以 `controller/` 为基准；本机正式 keystore 位于 `<repo>/.release-signing/vault/miobpf-release.p12`，所以 properties 中为 `storeFile=../.release-signing/vault/miobpf-release.p12`。**properties 里不要写反斜杠路径**（Java properties 会把反斜杠当转义符）。
- 任一字段缺失时，`:app:assembleRelease`、`:app:bundleRelease` 等在打包前抛 `GradleException`（错误信息列出缺失字段）；keystore 路径存在但文件不存在时由 `validateSigningRelease` 明确失败。**绝不回退 `signingConfigs.getByName("debug")`，也不存在"缺钥时产出 debug 签名包"的路径。**
- `:app:testDebugUnitTest` 与 `:app:lintRelease` 不需要签名密钥；`:app:assembleDebug` 仍使用 debug 签名。
- 密钥、密码、`keystore.properties`、`.release-signing/` 不得提交或粘贴到文档 / Issue / 聊天 / CI 日志。`.gitignore` 已忽略 `.release-signing/`、`keystore.properties`、`*.jks`、`*.keystore`、`*.p12`、`*.pfx`。

properties 的字段结构（值必须是本地生成的真实值，以下只是占位）：

```properties
storeFile=../.release-signing/vault/miobpf-release.p12
storePassword=<random password>
keyAlias=miobpf-release
keyPassword=<random password>
```

## 3. 备份方案与当前状态

目标是同时防两种不可逆事故：**丢失密钥 → 无法再为同一 `com.miobpf.manager` 发正式升级包**；**泄露密钥/密码 → 他人可伪造正式签名包**。

本机布局（均在仓库之外不跟踪、已被 `.gitignore` 排除）：

- 唯一主副本：`<repo>/.release-signing/vault/miobpf-release.p12`（以及公开的 `miobpf-release-cert.pem`、`certificate-info.txt`、`RECOVERY.txt`）。
- 本机构建凭据：`controller/keystore.properties`。它和 `vault/` 仅授予当前 Windows 用户访问；不要通过聊天、截图、提交或普通云同步传递。
- 本地离线打包件（`offline-backup/`）：
  - `keystore-media/MioBPF-release-keystore-v1.1.0-20261220.zip`：只含 keystore、公开证书、公钥元数据与恢复说明，**不含密码**；SHA-256 `274107b37de2c6d629d0c2780774a98c587a7ee81193ecd71dca8a88af974f3a`。
  - `credentials-media/MioBPF-release-credentials-20261220.txt`：含口令的凭据信封，**必须与 keystore 分开保管**。
  - `MANIFEST.txt`：记录 keystore 文件与备份 ZIP 的 SHA-256，以及离线复制状态。

**当前状态（2026-12-20 20:45 更新）：** 本机恢复演练已通过：2026-12-20 在受 ACL 限制的临时目录展开备份 ZIP，使用凭据信封中的口令打开恢复的 keystore，成功读取 `miobpf-release` 且证书 SHA-256 与正式证书一致；演练副本已删除。负责人已手动把离线备份复制到 `F:\B\offline-backup`；本次复核该处 keystore ZIP 的 SHA-256 为 `274107b37de2c6d629d0c2780774a98c587a7ee81193ecd71dca8a88af974f3a`，与预期一致（凭据信封同目录单独存放）。负责人已于 2026-12-20 20:41 将 `F:\B\offline-backup\MANIFEST.txt` 的 `offline_media_copy_status` 更新为 `VERIFIED_2026-12-20`（同目录保留 `MANIFEST.txt.bak`），本机 `.release-signing/offline-backup/MANIFEST.txt` 已同步为同一内容；两处 MANIFEST 文件 SHA-256 均为 `158709c845c3cdcaa0216db0e7ce427dd313153960e33d9d8c2e0fd905c3573c`。

### 3.1 正式离线备份步骤（发布前必须完成）

1. 将 keystore 备份 ZIP 复制到**两块独立的离线介质**（或同等隔离的离线保管位置），放在不同安全地点；至少一块与主工作机异地。复制后核对 SHA-256，确认 ZIP 内**没有密码文件**。
2. 将凭据信封单独存入密码管理器，或打印后放入与任一 keystore 介质不同地点的保险柜/上锁抽屉。**不要把密码与 keystore 放在同一介质或同一地点。**
3. 在实际使用的离线介质上做一次恢复抽检（见 3.2），确认备份可用；在私有运维记录中登记备份日期、介质编号、保管人、存放地点，并把本机 `MANIFEST.txt` 的状态改为已人工确认（不要把真实地点/保管人写进公开仓库）。
4. 本机 `vault/` 不是备份；不要只依赖 `.release-signing/`。不要对工作区运行 `git clean -fdx`（会删掉被忽略的密钥）。

### 3.2 恢复步骤与验收

1. 在干净环境恢复：把备份 ZIP 解到 `<repo>/.release-signing/vault/`（保留 `miobpf-release.p12` 文件名），把凭据信封恢复为 `<repo>/controller/keystore.properties`（检查 `storeFile` 相对路径）。先核对 `MANIFEST.txt` / `certificate-info.txt` 的 SHA-256。
2. 不要把密码写进命令行参数；用环境变量交给 keytool。先确认证书：

   ```sh
   # $MIOBPF_KEYTOOL_PASS 由安全环境注入，不要 echo / 写进日志
   keytool -list -v -alias miobpf-release -keystore .release-signing/vault/miobpf-release.p12 -storepass:env MIOBPF_KEYTOOL_PASS
   ```

   核对输出的 `SHA256:` 等于 §1 指纹。
3. 执行 `bash build-controller.sh`（需要 Android SDK/JDK/Gradle 与 offline 依赖缓存），再对生成的 APK 执行 `apksigner verify --print-certs`：签名者必须为 `CN=MioBPF Release, …` 且证书 SHA-256 等于 §1。
4. 使用完临时恢复副本后删除它并清掉相关环境变量（`Remove-Item Env:MIOBPF_KEYTOOL_PASS`）。

### 3.3 丢失、泄露与轮换

- 两份离线备份和密码分开保管，是防止单点丢失/被盗的最低要求；每次更换负责人或迁移工作机时重新做恢复演练。
- 如果 keystore 或密码疑似泄露：立即停止发布、更换正式签名密钥（`keytool` 重新生成、更新本文件指纹和备份）、评估已发布包是否受影响并公告。签名证书更换后旧安装不能覆盖升级，必须卸载重装。
- 同一 `applicationId` 不能"轮换后平滑升级"；**永远不要为了方便重新生成一把密钥**。密钥丢失即无法继续为现有安装发布可覆盖升级的正式包。

## 4. v1.1.1 起正式签名发布注意事项（破坏性变更仅针对 v1.0.x；v1.1.0 为内部基线）

- **v1.1.2 与 v1.1.1 使用同一正式证书连续发布**：v1.1.1 用户可直接刷入 v1.1.2 覆盖升级，无需卸载 App。以下卸载提示只针对从 v1.0.x debug 签名升级的用户。
- **v1.1.1 是首个对外正式签名版本**（v1.1.0 是内部基线，未对外发布；两者使用同一正式证书，v1.1.0 内部构建可直接同签名覆盖到 v1.1.1）。v1.0.x 的 debug 签名 APK 无法覆盖安装 v1.1.1 正式签名 APK（Android 报签名不一致）；这是签名证书记载所决定的，不是构建错误。
- 用户需先卸载旧控制器 App，再刷入 v1.1.1 模块（或手动安装内置 APK）。卸载会清除控制器 App 的本地数据；模块配置在 `/data/adb/mihomo-ebpf`，不在 App 数据目录，不受卸载 App 影响。
- `module/customize.sh` 只尝试 `pm install -r`；遇签名冲突会输出「控制器 App 安装失败：请检查签名冲突…」，不中断模块安装。提示里的 `/data/adb/modules_update/...` 路径在重启后失效；重启后手动安装用 `/data/adb/modules/mihomo-ebpf/controller/MioBPF-Controller.apk`。因此 **Release Notes 必须置顶**提醒用户卸载/重装，不能把它当普通覆盖升级：

  > **升级前必读（v1.1.1）**：控制器 App 从本版起使用正式发布签名。Android 不允许 v1.0.x 直接覆盖安装，请先卸载旧版控制器 App，再刷入 v1.1.1 模块（会清除 App 本地数据；模块配置不受影响）。

## 5. 发版前检查清单

- [ ] `git status` 不含 keystore、`keystore.properties`、密码或备份包；只提交了源码/文档。
- [ ] `bash build-controller.sh` 成功，实际 `versionName=1.1.2`、`versionCode=20261242`。
- [ ] `apksigner verify --print-certs` 的签名者证书 SHA-256 等于 §1，且不是 debug 证书。
- [ ] `:app:testDebugUnitTest`、`:app:lintRelease`、`:app:assembleRelease` 成功；`lintRelease` 0 errors（当前基线 52 warnings / 1 hint，仅记录不阻塞）。
- [ ] `bash build.sh` 成功；ZIP 内的 `controller/MioBPF-Controller.apk` 与 `dist/MioBPF-Controller-v1.1.2.apk` SHA-256 一致，`module/module.prop` / `controller/version.txt` 为 1.1.2 / 20261242。
- [ ] Go：`go vet ./... && go test -count=1 ./...`，完整日志保存；出现任何未知 FAIL 不得用重跑全绿销账。
- [ ] 离线介质副本已实际完成并抽检恢复（不是只在本机）。未完成前不得对外发布。
- [ ] Release Notes 已置顶卸载重装提示；v1.1.2 tag/Release 上传前再核对附件哈希。发布说明见 `docs/release-notes-v1.1.2.md`；v1.1.1 的说明保留在 `docs/release-notes-v1.1.1.md`，v1.1.0 仅作内部基线，不发 tag/Release。

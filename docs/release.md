# 用 GitHub Actions 发布 PortPeek

[0.7.0 构建记录](https://github.com/gosple/portpeek/actions/runs/49235653134) · [工作流模板](package.yml.in)

GitHub Actions 负责测试、打包和上传临时产物。维护者核验后用 GitHub CLI 发布。以下命令在仓库根目录的 Bash 中执行，需要已登录的 gh、可推送工作流的权限、sha256sum 和 jq。请保持同一 shell 会话。

## 1. 锁定源码

先确认 VERSION、双语 README、指南与待发版本一致，完成 Windows 真机回归并将源码推送至 main。Windows 下运行 go test -count=1 ./...，再在有通知区域的普通用户桌面设置 PORTPEEK_GUI_INTERACTIVE_TEST=1，运行 go test -tags portpeek_gui -count=1 ./...。如果注册表测试被拒绝，检查测试进程完整性级别。低完整性目录中的程序可能无法写入用户设置。临时目录放在仓库外，避免项目识别测试误匹配仓库根目录。

~~~bash
set -euo pipefail
test -z "$(git status --porcelain)"
git fetch origin main --tags
sha=$(git rev-parse origin/main)
test "$(git rev-parse HEAD)" = "$sha"
v=$(tr -d '\r\n' < VERSION)
[[ "$v" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
branch="codex/package-v$v-${sha:0:7}"
gh release list --limit 5
git ls-remote origin "refs/tags/v$v"
~~~

若版本已有标签或草稿，先核对目标和上传状态，避免重复发布或移动标签。

## 2. 推送独立打包分支

模板只监听指定分支的 push，仅读取仓库。工作流检出完整源码 SHA，并检查 VERSION。打包分支多出一个工作流提交，发布标签必须指向源码 SHA。无需把临时工作流合入 main。

~~~bash
git switch -c "$branch" "$sha"
mkdir -p .github/workflows
wf=".github/workflows/package-v$v.yml"
sed -e "s/__VERSION__/$v/g" -e "s/__SHORT__/${sha:0:7}/g" -e "s/__SHA__/$sha/g" docs/package.yml.in > "$wf"
git add "$wf"
git commit -m "构建并校验 PortPeek $v 跨平台发行包"
git push origin "$branch"
git switch main
gh run list --branch "$branch" --limit 3
~~~

等待对应任务出现，核对运行编号。Linux 和 macOS 都执行 Go 测试、go vet 和模块校验。Linux 构建六个 CLI 包和两个 Windows 桌面包。macOS 另测目录分组、相对 JAR，并校验通用应用签名、双架构和版本。签名校验不能证明 Apple 公证通过。

## 3. 下载并核验

临时产物保留两天。失败时先检查 gh run view "$run" --log-failed。修改源码后重新锁定 SHA 并全量构建。

~~~bash
read -rp 'Actions run ID: ' run
test "$(gh run view "$run" --json headSha --jq .headSha)" = "$(git rev-parse "$branch")"
gh run watch "$run" --exit-status
out=$(mktemp -d)
gh run download "$run" -D "$out" -n "portpeek-$v-Linux" -n "portpeek-$v-macOS"
cd "$out"
cat linux.sha256 macos.sha256 | LC_ALL=C sort -k2 > SHA256SUMS
test "$(wc -l < SHA256SUMS)" -eq 9
sha256sum -c SHA256SUMS
ls *.zip *.tar.gz
cd -
~~~

## 4. 先建草稿，再公开

在仓库外的临时目录中准备双语说明，写明主要变化、平台选择和变更链接。只上传九个包与 SHA256SUMS。检查草稿目标、文件数和 GitHub 返回的每个文件摘要。

~~~bash
"${EDITOR:-vi}" "$out/notes.md"
gh release create "v$v" --target "$sha" --draft --title "PortPeek $v" \
  --notes-file "$out/notes.md" "$out"/*.zip "$out"/*.tar.gz "$out/SHA256SUMS"
gh release view "v$v" --json isDraft,targetCommitish,assets > "$out/release.json"
jq -e --arg sha "$sha" '.isDraft and .targetCommitish==$sha and (.assets|length)==10' "$out/release.json"
(cd "$out" && jq -r '.assets[] | (.digest|ltrimstr("sha256:"))+"  "+.name' release.json | sha256sum -c -)
~~~

确认无误后发布稳定版，并检查最新版本和标签。若上传中断，核对草稿，仅补传缺失附件，重新校验。

~~~bash
gh release edit "v$v" --draft=false --latest
gh release view --json tagName,url,assets --jq '[.tagName,.url,(.assets|length)]'
git fetch origin "refs/tags/v$v:refs/tags/v$v"
test "$(git rev-parse "v$v^{commit}")" = "$sha"
~~~

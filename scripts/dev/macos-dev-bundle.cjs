const fs = require("node:fs")
const path = require("node:path")
const { execFileSync } = require("node:child_process")

// 开发版自带登录入口，测试版通过命令行加载项目，两个副本不能共用 Resources/app。
module.exports = function prepareMacDevBundle(mode) {
  const root = path.resolve(__dirname, "..", "..")
  const version = require("electron/package.json").version
  const directory = path.join(root, ".workspace", `electron-${mode}`, version)
  const bundle = path.join(directory, "Curated.app")
  if (!fs.existsSync(bundle)) {
    fs.mkdirSync(directory, { recursive: true })
    const source = path.resolve(path.dirname(require("electron")), "..", "..")
    execFileSync("/bin/cp", ["-cR", source, bundle])
  }

  // 原生“关于”面板读取 bundle 图标，app.dock.setIcon 只影响 Dock。
  const iconset = path.join(directory, "curated.iconset")
  fs.mkdirSync(iconset, { recursive: true })
  fs.copyFileSync(path.join(root, "public", "Curated-desktop-icon-macos.png"), path.join(iconset, "icon_512x512@2x.png"))
  execFileSync("/usr/bin/iconutil", ["-c", "icns", iconset, "-o", path.join(bundle, "Contents", "Resources", "curated.icns")])
  const plist = path.join(bundle, "Contents", "Info.plist")
  for (const [key, value] of Object.entries({
    CFBundleName: "Curated Desktop",
    CFBundleDisplayName: "Curated Desktop",
    CFBundleIdentifier: `app.curated.desktop.${mode}`,
    CFBundleIconFile: "curated.icns",
  })) {
    execFileSync("/usr/libexec/PlistBuddy", ["-c", `Set :${key} ${value}`, plist])
  }
  return bundle
}

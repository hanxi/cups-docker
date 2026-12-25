package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// driverCapabilitiesView 描述驱动页在**当前进程**里真正可用的能力。
//
// 为什么需要它：注册表（driversRegistry）只说明"有哪些驱动"，而"能不能装"取决于
// 部署形态——驱动安装脚本和 driver-install 命令只随容器镜像分发，单文件二进制
// 里没有。旧实现把这个差异塞进每行的 hasScript，前端只能逐行禁用「安装」按钮，
// 用户看到一整页灰按钮却不知道原因；更糟的是 .deb 上传并没有跟着门禁，仍会以
// root 改宿主机。这里把能力显式化，前端按能力渲染，后端按能力门禁。
type driverCapabilitiesView struct {
	// Detect：能否检测打印机（需要本机 lpinfo；建队列另需 lpadmin）。
	Detect bool `json:"detect"`
	// Install：能否一键安装/卸载厂商驱动（需要安装脚本 + driver-install 命令）。
	Install bool `json:"install"`
	// UploadPPD：能否上传 .ppd（只写一个文件，不跑包脚本）。
	UploadPPD bool `json:"uploadPpd"`
	// UploadDeb：能否上传 .deb（等价于以 root 执行包内脚本）。
	UploadDeb bool `json:"uploadDeb"`
	// CupsClient：本机是否具备 lpinfo / lpadmin，供前端提前给出提示。
	CupsClient bool `json:"cupsClient"`
	// Reason 是给前端/排障用的机器码，不是展示文案：
	// scripts-missing（缺脚本）/ host-install-optin（宿主机显式放行）/ bundled-only（fnOS）。
	Reason string `json:"reason,omitempty"`
}

const (
	reasonScriptsMissing = "scripts-missing"
	reasonHostOptIn      = "host-install-optin"
	reasonBundledOnly    = "bundled-only"
)

// 镜像布局下的固定路径。生产值不变；测试会把它们指向临时目录。
var (
	driverScriptsDir    = driversScriptDir
	driverInstallBinary = "/usr/local/bin/driver-install"
	driverRemoveBinary  = "/usr/local/bin/driver-remove"
)

// 面向用户的后端文案。必须与 frontend/src/locales/api-errors.json 的规则一一对应，
// 否则前端 translateError 无法把它们翻成当前语言。
const (
	msgDriverScriptsMissing = "当前部署缺少驱动安装脚本，无法安装或卸载驱动"
	msgDebUploadUnavailable = "当前部署不支持上传 .deb 驱动包，请改用容器镜像或上传 .ppd"
	msgLPInfoMissing        = "未找到 lpinfo 命令（需要 cups-client），无法检测打印机"
	msgLPAdminMissing       = "未找到 lpadmin 命令（需要 cups-client），无法添加打印机队列"
	msgHostInstallWarning   = "该 .deb 已在宿主机以 root 身份安装，不受容器驱动快照管理。"
)

// isExecutable 判断路径是否是一个可执行的普通文件。
func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// driverScriptsAvailable 判断当前环境是否真的带着驱动安装脚本与 driver-install 命令。
// 两个条件都要查：脚本目录存在但命令缺失（或反过来）时，一键安装必然失败，
// 与其让任务跑到一半报错，不如直接判定为不可用。
func driverScriptsAvailable() bool {
	if !isExecutable(driverInstallBinary) || !isExecutable(driverRemoveBinary) {
		return false
	}
	entries, err := os.ReadDir(driverScriptsDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasPrefix(name, "install-") && strings.HasSuffix(name, ".sh") {
			return true
		}
	}
	return false
}

// cupsClientAvailable 判断本机是否具备检测与建队列所需的 CUPS 客户端命令。
func cupsClientAvailable() bool {
	return lpinfoAvailable() && lpadminAvailable()
}

// lpinfoAvailable / lpadminAvailable 单独判断：detect 只跑 lpinfo，setup 只跑
// lpadmin，两者不能合并成一个布尔值，否则上报的能力会与接口的实际门禁不一致。
func lpinfoAvailable() bool {
	_, err := exec.LookPath("lpinfo")
	return err == nil
}

func lpadminAvailable() bool {
	_, err := exec.LookPath("lpadmin")
	return err == nil
}

// hostDriverInstallOptIn 是宿主机部署的显式逃生阀：单文件用户确实需要自己装
// 厂商 .deb 时，设 CUPS_DRIVER_HOST_INSTALL=1 放行上传。默认关闭，因为 .deb 的
// maintainer script 会以 root 在宿主机上执行任意操作。
func hostDriverInstallOptIn() bool {
	return os.Getenv("CUPS_DRIVER_HOST_INSTALL") == "1"
}

// localDriverCapabilities 按**事实**推导能力，而不是按部署模式猜。
func localDriverCapabilities() driverCapabilitiesView {
	caps := driverCapabilitiesView{
		Detect:     lpinfoAvailable(),
		Install:    driverScriptsAvailable(),
		UploadPPD:  true,
		CupsClient: cupsClientAvailable(),
	}
	caps.UploadDeb = caps.Install || hostDriverInstallOptIn()
	switch {
	case caps.Install:
	case caps.UploadDeb:
		caps.Reason = reasonHostOptIn
	default:
		caps.Reason = reasonScriptsMissing
	}
	if deploymentMode() == "fnos-aio" {
		// fnOS 只允许上传受检 PPD，既不装脚本驱动也不接受 .deb。
		caps.Install = false
		caps.UploadDeb = false
		caps.Reason = reasonBundledOnly
	}
	return caps
}

// driverScriptPath 返回某个驱动的安装脚本路径（存在性由调用方判断）。
func driverScriptPath(name string) string {
	return filepath.Join(driverScriptsDir, "install-"+name+".sh")
}

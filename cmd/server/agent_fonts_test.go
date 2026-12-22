//go:build cups_agent && !web_lite

package main

import (
	_ "embed"
	"testing/fstest"
)

// Agent 不打包网页资源。共享的文档测试使用同一份源字体。
//
//go:embed assets/fonts/NotoSansSC.ttf
var agentTestFont []byte

func init() {
	printFontAssets = fstest.MapFS{"dist/docconvert/NotoSansSC.ttf": {Data: agentTestFont}}
}

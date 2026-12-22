//go:build !web_lite

package main

import _ "embed"

//go:embed assets/fonts/NotoSansSC.ttf
var notoSansSCFont []byte

func printFontBytes() []byte { return notoSansSCFont }

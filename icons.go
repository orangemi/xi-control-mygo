package main

import "github.com/egoist/mygo/ui"

// Small original illustrations with the same visual vocabulary as the
// reference panel. Keeping them vector-based also covers scaled displays.
func glyph(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40">` + shapes + `</svg>`))
}

func line(path string) *ui.SVG {
	return glyph(`<path fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" d="` + path + `"/>`)
}

var icons = map[string]*ui.SVG{
	"亮度":          line("M20 11A9 9 0 1 1 20 29A9 9 0 1 1 20 11M20 2V6M20 34V38M2 20H6M34 20H38M7 7L10 10M30 30L33 33M7 33L10 30M30 10L33 7"),
	"麦克风":         line("M14 10A6 6 0 0 1 26 10V20A6 6 0 0 1 14 20ZM8 18V20A12 12 0 0 0 32 20V18M20 32V37M13 37H27"),
	"键盘":          line("M3 9H37V31H3ZM9 15H10M16 15H17M23 15H24M30 15H31M9 20H10M16 20H17M23 20H24M30 20H31M13 26H27"),
	"音量":          line("M4 15H11L20 7V33L11 25H4ZM26 14Q32 20 26 26M31 9Q42 20 31 31"),
	"电池":          glyph(`<rect x="2" y="9" width="33" height="22" rx="5" stroke="#34c759" stroke-width="3" fill="none"/><rect x="6" y="13" width="20" height="14" rx="2" fill="#34c759"/><rect x="37" y="16" width="3" height="8" rx="1" fill="#34c759"/>`),
	"错误":          glyph(`<circle cx="20" cy="20" r="18" fill="#ff685f"/><path stroke="white" stroke-width="4" stroke-linecap="round" d="M20 10V22M20 29V30"/>`),
	"节能":          glyph(`<path fill="#96ce50" d="M6 29Q0 10 19 8Q31 6 35 2Q39 38 9 32Z"/><path d="M6 37C11 22 25 22 32 9" stroke="#508738" stroke-width="3" fill="none" stroke-linecap="round"/>`),
	"静音":          glyph(`<path fill="#9cb6c8" d="M20 3A17 17 0 1 0 37 23A15 15 0 0 1 20 3Z"/><path fill="#ffcb55" d="M28 2L30 7L35 9L30 11L28 16L26 11L21 9L26 7ZM36 14L37 16L39 17L37 18L36 20L35 18L33 17L35 16Z"/><circle cx="11" cy="22" r="3" fill="#7896aa"/>`),
	"均衡":          glyph(`<path stroke="#5ad5de" stroke-width="3" d="M20 3V33M5 9H35M11 34H29"/><path fill="#5ad5de" d="M2 23L9 10L16 23Q9 34 2 23M24 23L31 10L38 23Q31 34 24 23"/>`),
	"智能":          glyph(`<circle cx="20" cy="20" r="19" fill="#a6b6c4"/><circle cx="20" cy="20" r="15.5" fill="#e1e8ea"/><g fill="none" stroke-width="3.5"><path stroke="#eb6259" d="M7 21Q7 14 14 10"/><path stroke="#f5b438" d="M14 10Q20 6 26 10"/><path stroke="#44b774" d="M26 10Q33 14 33 21"/></g><path d="M17 21L30 9L22 24Z" fill="#28445a"/><circle cx="20" cy="22" r="4.5" fill="#28445a"/>`),
	"高性能":         glyph(`<path fill="#ffc12c" d="M24 2L6 23H18L15 38L35 15H23L26 2Z"/>`),
	"全速":          glyph(`<path fill="#f15245" d="M14 14Q7 13 2 24L13 23ZM25 25Q25 34 15 38L16 26Z"/><path fill="#ffac30" d="M12 28Q4 27 3 37Q14 36 12 28Z"/><path fill="#dadfe8" d="M9 23Q15 6 37 3Q35 23 17 30Z"/><path fill="#ef5349" d="M25 6Q31 3 37 3L34 15Z"/><circle cx="23" cy="17" r="4.5" fill="#418dd6"/>`),
	"touchscreen": glyph(`<rect x="2" y="4" width="36" height="25" rx="4" fill="#419ded"/><path d="M9 33H30M16 29H24" stroke="#8aadc7" stroke-width="3"/><path fill="#f3bf76" d="M24 31L18 17Q19 13 22 16L26 23L33 22L38 32L30 38Z"/>`),
	"touchpad":    glyph(`<rect x="2" y="5" width="36" height="27" rx="5" fill="#459dec"/><path fill="none" stroke="#abdfff" stroke-width="2" d="M10 20A10 10 0 1 1 30 20M15 20A5 5 0 1 1 25 20"/><path fill="#f7c17b" d="M19 32L18 18Q20 15 22 18L24 24L32 24L35 34L26 39Z"/>`),
	"监视器":         line("M4 6H36V30H4ZM11 35H29M20 30V35M8 20H13L17 12L22 25L26 18H32"),
	"设置":          line("M5 10H12M20 10H35M5 20H22M30 20H35M5 30H12M20 30H35M12 10A4 4 0 1 0 20 10A4 4 0 1 0 12 10M22 20A4 4 0 1 0 30 20A4 4 0 1 0 22 20M12 30A4 4 0 1 0 20 30A4 4 0 1 0 12 30"),
	"报告":          line("M10 5H30V35H10ZM15 13H25M15 20H25M15 27H21"),
	"返回":          line("M33 20H6L18 8M6 20L18 32"),
	"关闭":          line("M9 9L31 31M31 9L9 31"),
	"主题":          line("M20 5A15 15 0 1 1 5 20A15 15 0 0 1 20 5M20 5V35M25 7V33M30 10V30"),
	"刷新":          line("M33 18A14 14 0 1 0 31 28M33 7V18H22"),
	"复制":          line("M8 26H5V5H26V8M14 14H35V35H14Z"),
}

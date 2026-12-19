package main

import (
	_ "embed"
	"fmt"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed linux/desktop/phone-mic.png
var receiverPNG []byte

// The window class owns this icon for the lifetime of the receiver.
var receiverIcon = func() uintptr {
	h, _, _ := user.NewProc("CreateIconFromResourceEx").Call(
		uintptr(unsafe.Pointer(&receiverPNG[0])), uintptr(len(receiverPNG)), 1, 0x30000, 32, 32, 0)
	return h
}()

const (
	panelWidth  = 696
	panelHeight = 526
	meterBars   = 52

	// RGB, shared with the desktop and phone panels.
	canvas = 0x0b2025
	card   = 0x143136
	ink    = 0xf2f9f7
	dim    = 0xafc8c5
	mint   = 0x92f6cc
	amber  = 0xffd19a
)

type itemStyle int

const (
	text itemStyle = iota
	caption
	icon
	badge
	matrix
	pinCaption
	number
	description
	button
	netButton
	meterTitle
	route
	sound
	levels
)

// Keep real STATIC and BUTTON controls, including tab order, action names,
// keyboard handling, and enable/disable behavior. Only the paint is custom.
type winItem struct {
	h, font uintptr
	style   itemStyle
	value   string
	warning bool
}

func (v *winItem) invalidate() {
	invalidate.Call(v.h, 0, 0)
}
func (v *winItem) set(s string) {
	if v.value != s {
		v.value = s
		label(v.h, s)
		v.invalidate()
	}
}
func (v *winItem) warn(b bool) {
	if v.warning != b {
		v.warning = b
		v.invalidate()
	}
}
func (u *winPanel) font(face string, height, weight int) uintptr {
	h, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-u.px(height)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(wide(face))))
	return h
}

func (u *winPanel) item(kind itemStyle, id int, value string, x, y, w, h int, font uintptr) *winItem {
	class, flags := "STATIC", 0x0d // SS_OWNERDRAW
	if id == 0 {
		id = 100 + len(u.views)
	} else {
		class, flags = "BUTTON", 0x1000b // WS_TABSTOP | BS_OWNERDRAW
	}
	v := &winItem{style: kind, font: font, value: value}
	u.views[uintptr(id)] = v
	var err error
	v.h, _, err = create.Call(0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(value))), uintptr(0x50000000|flags), uintptr(u.px(x)), uintptr(u.px(y)), uintptr(u.px(w)), uintptr(u.px(h)), u.hwnd, uintptr(id), u.instance, 0)
	if v.h == 0 {
		u.failed = fmt.Errorf(ui("创建控件失败 %w", "Could not create control %w"), err)
	} else if font != 0 {
		sendMessage.Call(v.h, 0x30, font, 0)
	}
	return v
}

// Windows COLORREF stores red in the least significant byte.
func colorRef(rgb int) uintptr {
	return uintptr((rgb&255)<<16 | rgb&0xff00 | rgb>>16)
}

func (u *winPanel) darkCaption() {
	// Older Windows builds simply ignore unsupported DWM attributes.
	set := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if set.Find() == nil {
		dark, bg := uint32(1), uint32(colorRef(canvas))
		set.Call(u.hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
		set.Call(u.hwnd, 35, uintptr(unsafe.Pointer(&bg)), 4)
	}
}

var (
	invalidate   = user.NewProc("InvalidateRect")
	drawText     = user.NewProc("DrawTextW")
	selectObject = gdi.NewProc("SelectObject")
	drawBitmap   = gdi.NewProc("SetDIBitsToDevice")
	setBrush     = gdi.NewProc("SetDCBrushColor")
	setInk       = gdi.NewProc("SetTextColor")
	saveDC       = gdi.NewProc("SaveDC")
	restoreDC    = gdi.NewProc("RestoreDC")
	stock        = gdi.NewProc("GetStockObject")
	copyStruct   = windows.NewLazySystemDLL("kernel32.dll").NewProc("RtlMoveMemory")
)

type drawItem struct {
	Kind, ID, Index, Action, State uint32
	Window, DC                     uintptr
	Area                           rect
	Data                           uintptr
}

type painter struct {
	dc, brush uintptr
	base      int
}

func begin(dc uintptr) painter {
	saveDC.Call(dc)
	brush, _, _ := stock.Call(18) // DC_BRUSH
	gdi.NewProc("SetBkMode").Call(dc, 1)
	return painter{dc, brush, canvas}
}

// GDI RoundRect aliases the edges of small level segments. Cache the few
// fixed-size shapes as antialiased, 32-bit DIBs on the window thread.
type tile struct{ w, h, r, fg, bg int }

var tiles = make(map[tile][]uint32)

func (s tile) pixels() []uint32 {
	if data := tiles[s]; data != nil {
		return data
	}
	data := make([]uint32, s.w*s.h)
	for i := range data {
		data[i] = uint32(s.fg)
	}
	for y := 0; y < s.r; y++ {
		for x := 0; x < s.r; x++ {
			a := min(1.0, max(0.0, float64(s.r)+0.5-math.Hypot(float64(s.r-x)-0.5, float64(s.r-y)-0.5)))
			var rgb uint32
			for shift := 0; shift < 24; shift += 8 {
				rgb |= uint32(a*float64((s.fg>>shift)&255)+(1-a)*float64((s.bg>>shift)&255)+0.5) << shift
			}
			i := y*s.w + x
			j := (y+1)*s.w - x - 1
			data[i], data[j], data[len(data)-i-1], data[len(data)-j-1] = rgb, rgb, rgb, rgb
		}
	}
	tiles[s] = data
	return data
}

func (p painter) box(x, y, w, h, radius, rgb int) {
	if w <= 0 || h <= 0 {
		return
	}
	if radius == 0 {
		setBrush.Call(p.dc, colorRef(rgb))
		r := rect{int32(x), int32(y), int32(x + w), int32(y + h)}
		fill.Call(p.dc, uintptr(unsafe.Pointer(&r)), p.brush)
		return
	}
	data := tile{w, h, min(radius, w/2, h/2), rgb, p.base}.pixels()
	header := [10]uint32{40, uint32(w), uint32(h), 32<<16 | 1} // BITMAPINFOHEADER, BI_RGB
	drawBitmap.Call(p.dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, 0, uintptr(h),
		uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&header)), 0)
}

func (u *winPanel) background(dc uintptr) {
	p := begin(dc)
	defer restoreDC.Call(dc, ^uintptr(0))
	p.box(0, 0, u.px(panelWidth), u.px(panelHeight), 0, canvas)
	p.box(u.px(28), u.px(365), u.px(640), u.px(82), u.px(16), card)
}

func (u *winPanel) drawControl(v *winItem, param uintptr) {
	// WM_DRAWITEM lends the DRAWITEMSTRUCT to this handler for this call.
	var item drawItem
	copyStruct.Call(uintptr(unsafe.Pointer(&item)), param, unsafe.Sizeof(item))
	p := begin(item.DC)
	defer restoreDC.Call(p.dc, ^uintptr(0))
	u.paintItem(p, v, int(item.Area.Right), int(item.Area.Bottom), item.State)
}

func (u *winPanel) paintItem(p painter, v *winItem, w, h int, state uint32) {
	const (
		center = 1
		right  = 2
		single = 0x24 // DT_SINGLELINE | DT_VCENTER
		wrap   = 0x10
	)
	px := u.px

	disabled, pressed, focus := state&4 != 0, state&1 != 0, state&0x10 != 0
	bg, fg, flags := canvas, ink, single
	if v.style == meterTitle || v.style == route || v.style == sound || v.style == levels {
		bg = card
	}
	p.base = bg
	p.box(0, 0, w, h, 0, bg)
	r := rect{Right: int32(w), Bottom: int32(h)}
	switch v.style {
	case icon:
		for i, height := range []int{9, 20, 32, 20, 9} {
			p.box(px(1+7*i), (h-px(height))/2, px(4), px(height), px(2), mint)
		}
		return
	case badge:
		bg, fg, flags = 0x163839, mint, single|center
		if v.warning {
			bg, fg = 0x3c332c, amber
		}
		p.box(0, 0, w, h, h/2, bg)
		p.base = bg
		p.box(px(15), (h-px(8))/2, px(8), px(8), px(4), fg)
		r.Left = int32(px(17))
	case matrix:
		if len(u.code) == 0 {
			p.box(0, 0, w, h, px(18), card)
			for i, height := range []int{16, 36, 54, 36, 16} {
				p.box(w/2+px(12*i)-px(27), (h-px(height))/2, px(6), px(height), px(3), dim)
			}
			return
		}
		p.box(0, 0, w, h, px(18), 0xffffff)
		p.qr(u.code, w)
		return
	case pinCaption:
		fg, flags = dim, single|right
	case caption:
		fg = dim
	case description:
		fg, flags = dim, wrap
	case number:
		p.box(0, 0, w, h, h/2, 0x1d403f)
		fg, flags = mint, single|center
	case route:
		fg, flags = dim, single|right
		if v.warning {
			fg = amber
		}
	case levels:
		for i := 0; i < meterBars; i++ {
			color := 0x345055
			if i < u.bars {
				color = mint
				if i >= 47 {
					color = amber
				}
			}
			start := i * (w + px(3)) / meterBars
			end := (i+1)*(w+px(3))/meterBars - px(3)
			p.box(start, 0, end-start, h, h/2, color)
		}
		return
	case netButton, button, sound:
		flags = single | center
		bg = 0x214347
		if v.style == sound {
			bg, fg = card, mint
		}
		if v == u.toggle && u.srv == nil || v == u.cable && v.warning || v == u.upgrade && v.warning {
			bg, fg = mint, 0x093830
		}
		if v == u.rotate && v.warning {
			bg, fg = 0x393630, amber
		}
		switch {
		case disabled:
			bg, fg = 0x142f34, dim
		case pressed:
			bg, fg = 0x356561, ink
		case state&0x40 != 0: // ODS_HOTLIGHT
			bg, fg = 0x2b5957, ink
		}
		p.box(0, 0, w, h, px(9), bg)
		r.Left, r.Right = int32(px(6)), int32(w-px(6))
		if focus && state&0x200 == 0 {
			p.box(0, 0, w, h, px(9), ink)
			p.base = ink
			p.box(px(2), px(2), w-2*px(2), h-2*px(2), px(7), bg)
		}
	}
	selectObject.Call(p.dc, v.font)
	setInk.Call(p.dc, colorRef(fg))
	drawText.Call(p.dc, uintptr(unsafe.Pointer(wide(v.value))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), uintptr(flags|0x800|0x8000)) // NOPREFIX, END_ELLIPSIS
}

// Never interpolate QR modules. Bitmap already includes a four-module quiet zone.
func (p painter) qr(code [][]bool, size int) {
	n := len(code)
	cell := size / n
	pad := (size - cell*n) / 2
	for j, row := range code {
		for i := 0; i < n; {
			if !row[i] {
				i++
				continue
			}
			start := i
			for i < n && row[i] {
				i++
			}
			p.box(pad+start*cell, pad+j*cell, cell*(i-start), cell, 0, 0)
		}
	}
}

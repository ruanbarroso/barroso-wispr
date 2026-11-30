//go:build linux

// Package plataforma liga o Barroso Wispr ao Linux sem CGO. O X11/XInput2 é
// carregado com purego; áudio e colagem usam as ferramentas usuais do desktop.
package plataforma

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type x11API struct {
	openDisplay         func(*byte) uintptr
	closeDisplay        func(uintptr) int
	defaultRootWindow   func(uintptr) uintptr
	connectionNumber    func(uintptr) int
	pending             func(uintptr) int
	nextEvent           func(uintptr, unsafe.Pointer) int
	getEventData        func(uintptr, unsafe.Pointer) int
	freeEventData       func(uintptr, unsafe.Pointer)
	queryExtension      func(uintptr, *byte, unsafe.Pointer, unsafe.Pointer, unsafe.Pointer) int
	flush               func(uintptr) int
	createSimpleWindow  func(uintptr, uintptr, int, int, uint, uint, uint, uintptr, uintptr) uintptr
	changeWindowAttrs   func(uintptr, uintptr, uint, uintptr) int
	mapRaised           func(uintptr, uintptr) int
	unmapWindow         func(uintptr, uintptr) int
	destroyWindow       func(uintptr, uintptr) int
	clearWindow         func(uintptr, uintptr) int
	setWindowBackground func(uintptr, uintptr, uintptr) int
	displayWidth        func(uintptr, int) int
	displayHeight       func(uintptr, int) int
	defaultScreen       func(uintptr) int
	selectXI            func(uintptr, uintptr, unsafe.Pointer, int) int
	queryXI             func(uintptr, unsafe.Pointer, unsafe.Pointer) int
	shapeCombine        func(uintptr, uintptr, int, int, int, unsafe.Pointer, int, int, int)
}

var (
	x11InitOnce sync.Once
	x11InitErr  error
	x11         x11API
)

func initX11() error {
	x11InitOnce.Do(func() {
		if os.Getenv("DISPLAY") == "" {
			x11InitErr = errors.New("DISPLAY não está definido; o atalho global precisa de uma sessão X11 (no Linux Mint, escolha Cinnamon/X11 no login; Wayland não permite atalhos globais)")
			return
		}
		for _, item := range []struct {
			lib string
			fn  []struct {
				name string
				dst  any
			}
		}{
			{"libX11.so.6", []struct {
				name string
				dst  any
			}{
				{"XOpenDisplay", &x11.openDisplay},
				{"XCloseDisplay", &x11.closeDisplay},
				{"XDefaultRootWindow", &x11.defaultRootWindow},
				{"XConnectionNumber", &x11.connectionNumber},
				{"XPending", &x11.pending},
				{"XNextEvent", &x11.nextEvent},
				{"XGetEventData", &x11.getEventData},
				{"XFreeEventData", &x11.freeEventData},
				{"XQueryExtension", &x11.queryExtension},
				{"XFlush", &x11.flush},
				{"XCreateSimpleWindow", &x11.createSimpleWindow},
				{"XChangeWindowAttributes", &x11.changeWindowAttrs},
				{"XMapRaised", &x11.mapRaised},
				{"XUnmapWindow", &x11.unmapWindow},
				{"XDestroyWindow", &x11.destroyWindow},
				{"XSetWindowBackground", &x11.setWindowBackground},
				{"XClearWindow", &x11.clearWindow},
				{"XDisplayWidth", &x11.displayWidth},
				{"XDisplayHeight", &x11.displayHeight},
				{"XDefaultScreen", &x11.defaultScreen},
			}},
			{"libXi.so.6", []struct {
				name string
				dst  any
			}{
				{"XISelectEvents", &x11.selectXI},
				{"XIQueryVersion", &x11.queryXI},
			}},
			{"libXext.so.6", []struct {
				name string
				dst  any
			}{{"XShapeCombineRectangles", &x11.shapeCombine}}},
		} {
			h, err := purego.Dlopen(item.lib, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				x11InitErr = fmt.Errorf("abrir %s: %w (instale os pacotes X11 do sistema)", item.lib, err)
				return
			}
			for _, fn := range item.fn {
				purego.RegisterLibFunc(fn.dst, h, fn.name)
			}
		}
	})
	return x11InitErr
}

func x11CString(s string) *byte {
	b := append([]byte(s), 0)
	return &b[0]
}

// openX11 abre uma conexão própria. Cada goroutine X11 tem sua conexão: a
// libX11 não deve ser usada simultaneamente por threads sem XInitThreads.
func openX11() (uintptr, error) {
	if err := initX11(); err != nil {
		return 0, err
	}
	dpy := x11.openDisplay(nil)
	if dpy == 0 {
		return 0, errors.New("não foi possível conectar ao servidor X11 (DISPLAY=" + os.Getenv("DISPLAY") + "); no Linux Mint use a sessão Cinnamon/X11")
	}
	return dpy, nil
}

// cPtr converte um endereço de memória do C em ponteiro, sem acionar o vet.
func cPtr(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }

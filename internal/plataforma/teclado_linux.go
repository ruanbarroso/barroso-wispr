//go:build linux

package plataforma

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	x11GenericEvent = 35
	xiRawKeyPress   = 13
	xiRawKeyRelease = 14
	xiAllMasterDevs = 1
	xiKeyRepeatFlag = 1 << 16
	keycodeLCtrl    = 37
	keycodeLAlt     = 64
	keycodeRCtrl    = 105
	keycodeRAlt     = 108 // AltGr (ISO_Level3_Shift) em layouts ABNT2/intl
	offCookieExt    = 32
	offCookieEvtype = 36
	offCookieData   = 48
	offRawDetail    = 56
	offRawFlags     = 60
	tamanhoXEvent   = 192
	esperaEventoX11 = 200 * time.Millisecond
)

// ignorarTeclasAte (UnixNano) cobre o intervalo em que o próprio app injeta
// Ctrl+V pelo xdotool: esses eventos chegam como teclas "do usuário".
var ignorarTeclasAte atomic.Int64

func ignorarTeclasPor(d time.Duration) { ignorarTeclasAte.Store(time.Now().Add(d).UnixNano()) }

// Teclado entrega as transições do atalho Ctrl(esquerdo)+Alt(esquerdo) lendo
// eventos brutos do XInput2 (funciona com qualquer janela em foco, sem grab).
// O AltGr (Alt direito) nunca conta.
type Teclado struct {
	Pressionou func()
	Soltou     func()
	OutraTecla func()
	OnReady    func()

	ctrl  atomic.Bool
	alt   atomic.Bool
	ativo atomic.Bool
	parar atomic.Bool

	fila chan func()
	fim  chan struct{}
	mu   sync.Mutex
}

func (t *Teclado) iniciarFila() {
	t.fila, t.fim = make(chan func(), 64), make(chan struct{})
	go func() {
		defer close(t.fim)
		for f := range t.fila {
			f()
		}
	}()
}

func (t *Teclado) pararFila() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.fila != nil {
		close(t.fila)
		<-t.fim
		t.fila = nil
	}
}

// emitir entrega o callback em ordem sem bloquear o laço de eventos. Sem fila
// (testes), chama direto.
func (t *Teclado) emitir(f func()) {
	if f == nil {
		return
	}
	t.mu.Lock()
	fila := t.fila
	t.mu.Unlock()
	if fila == nil {
		f()
		return
	}
	select {
	case fila <- f:
	default:
	}
}

type xiEventMask struct {
	deviceid int32
	maskLen  int32
	mask     *byte
}

// Rodar escuta o teclado e bloqueia até Parar.
func (t *Teclado) Rodar() error {
	dpy, err := openX11()
	if err != nil {
		return err
	}
	defer x11.closeDisplay(dpy)

	var opcode, evBase, errBase int32
	nome := x11CString("XInputExtension")
	if x11.queryExtension(dpy, nome, unsafe.Pointer(&opcode), unsafe.Pointer(&evBase), unsafe.Pointer(&errBase)) == 0 {
		return errors.New("o servidor X11 não tem a extensão XInput2 (necessária para o atalho global)")
	}
	major, minor := int32(2), int32(0)
	if x11.queryXI(dpy, unsafe.Pointer(&major), unsafe.Pointer(&minor)) != 0 {
		return errors.New("o servidor X11 não suporta XInput 2.0")
	}
	mascara := []byte{0, 0}
	mascara[xiRawKeyPress/8] |= 1 << (xiRawKeyPress % 8)
	mascara[xiRawKeyRelease/8] |= 1 << (xiRawKeyRelease % 8)
	em := xiEventMask{deviceid: xiAllMasterDevs, maskLen: int32(len(mascara)), mask: &mascara[0]}
	root := x11.defaultRootWindow(dpy)
	if x11.selectXI(dpy, root, unsafe.Pointer(&em), 1) != 0 {
		return errors.New("XISelectEvents falhou ao registrar o teclado")
	}
	x11.flush(dpy)

	t.iniciarFila()
	defer t.pararFila()
	if t.OnReady != nil {
		t.OnReady()
	}

	fd := x11.connectionNumber(dpy)
	evento := make([]uint64, tamanhoXEvent/8)
	ev := unsafe.Pointer(&evento[0])
	for !t.parar.Load() {
		for x11.pending(dpy) > 0 && !t.parar.Load() {
			x11.nextEvent(dpy, ev)
			t.tratar(dpy, ev, evento, opcode)
		}
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		_, _ = unix.Poll(fds, int(esperaEventoX11/time.Millisecond))
	}
	return nil
}

func (t *Teclado) tratar(dpy uintptr, ev unsafe.Pointer, buf []uint64, opcode int32) {
	if *(*int32)(ev) != x11GenericEvent {
		return
	}
	if *(*int32)(unsafe.Add(ev, offCookieExt)) != opcode {
		return
	}
	if x11.getEventData(dpy, ev) == 0 {
		return
	}
	defer x11.freeEventData(dpy, ev)
	evtype := *(*int32)(unsafe.Add(ev, offCookieEvtype))
	if evtype != xiRawKeyPress && evtype != xiRawKeyRelease {
		return
	}
	dados := cPtr(*(*uintptr)(unsafe.Add(ev, offCookieData)))
	if dados == nil {
		return
	}
	codigo := *(*int32)(unsafe.Add(dados, offRawDetail))
	flags := *(*int32)(unsafe.Add(dados, offRawFlags))
	if flags&xiKeyRepeatFlag != 0 {
		return
	}
	if time.Now().UnixNano() < ignorarTeclasAte.Load() {
		return // tecla injetada pelo próprio app
	}
	t.tecla(uint32(codigo), evtype == xiRawKeyPress, evtype == xiRawKeyRelease)
}

// Parar encerra Rodar (em até ~200 ms).
func (t *Teclado) Parar() { t.parar.Store(true) }

func (t *Teclado) tecla(codigo uint32, desce, sobe bool) {
	switch codigo {
	case keycodeLCtrl:
		t.mudou(&t.ctrl, desce, sobe)
	case keycodeLAlt:
		t.mudou(&t.alt, desce, sobe)
	case keycodeRCtrl, keycodeRAlt:
		// AltGr e Ctrl direito: "outra tecla", para não disparar.
		if desce {
			t.emitir(t.OutraTecla)
		}
	default:
		if desce && (t.ctrl.Load() || t.alt.Load()) {
			t.emitir(t.OutraTecla)
		}
	}
}

func (t *Teclado) mudou(b *atomic.Bool, desce, sobe bool) {
	if desce {
		b.Store(true)
	} else if sobe {
		b.Store(false)
	}
	completo := t.ctrl.Load() && t.alt.Load()
	if completo && !t.ativo.Load() {
		t.ativo.Store(true)
		t.emitir(t.Pressionou)
	} else if !completo && t.ativo.Load() {
		t.ativo.Store(false)
		t.emitir(t.Soltou)
	}
}

//go:build linux

package plataforma

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

const (
	corGravando    = 0x2F80ED // azul
	corProcessando = 0x27AE60 // verde
	espessuraBorda = 4

	cwOverrideRedirect = 1 << 9
	shapeInput         = 2
	shapeSet           = 0
	offOverrideRedir   = 88 // XSetWindowAttributes.override_redirect (64 bits)
	tamSetWinAttrs     = 112
)

// Indicador é uma moldura de quatro janelas finas nas bordas da tela
// (override-redirect, sem entrada de mouse): azul gravando, verde
// transcrevendo. Usa conexão X11 própria numa goroutine dedicada.
type Indicador struct {
	mu          sync.Mutex
	iniciado    bool
	fechado     bool
	active      atomic.Bool
	processando atomic.Bool
	parar       chan struct{}
	fim         chan struct{}
}

func NewIndicador() *Indicador { return &Indicador{} }

func (i *Indicador) Start() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.fechado {
		return errors.New("indicador já foi fechado")
	}
	if i.iniciado {
		return nil
	}
	dpy, err := openX11()
	if err != nil {
		return err
	}
	i.parar, i.fim = make(chan struct{}), make(chan struct{})
	i.iniciado = true
	go i.laco(dpy)
	return nil
}

func (i *Indicador) SetActive(ativo bool)      { i.active.Store(ativo) }
func (i *Indicador) SetProcessando(ativo bool) { i.processando.Store(ativo) }

func (i *Indicador) Close() {
	i.mu.Lock()
	if i.fechado {
		i.mu.Unlock()
		return
	}
	i.fechado = true
	iniciado, parar, fim := i.iniciado, i.parar, i.fim
	i.mu.Unlock()
	if iniciado {
		close(parar)
		<-fim
	}
}

type janelaBorda struct {
	id         uintptr
	x, y, w, h int
}

func (i *Indicador) laco(dpy uintptr) {
	defer close(i.fim)
	defer x11.closeDisplay(dpy)

	tela := x11.defaultScreen(dpy)
	largura, altura := x11.displayWidth(dpy, tela), x11.displayHeight(dpy, tela)
	root := x11.defaultRootWindow(dpy)
	e := espessuraBorda
	jan := []janelaBorda{
		{x: 0, y: 0, w: largura, h: e},
		{x: 0, y: altura - e, w: largura, h: e},
		{x: 0, y: e, w: e, h: altura - 2*e},
		{x: largura - e, y: e, w: e, h: altura - 2*e},
	}
	var attrs [tamSetWinAttrs / 8]uint64
	attrs[offOverrideRedir/8] = 1
	for k := range jan {
		j := &jan[k]
		j.id = x11.createSimpleWindow(dpy, root, j.x, j.y, uint(j.w), uint(j.h), 0, 0, corGravando)
		if j.id == 0 {
			continue
		}
		x11.changeWindowAttrs(dpy, j.id, cwOverrideRedirect, uintptr(unsafe.Pointer(&attrs[0])))
		// Região de entrada vazia: o clique atravessa a borda.
		x11.shapeCombine(dpy, j.id, shapeInput, 0, 0, nil, 0, shapeSet, 0)
	}
	x11.flush(dpy)
	defer func() {
		for _, j := range jan {
			if j.id != 0 {
				x11.destroyWindow(dpy, j.id)
			}
		}
		x11.flush(dpy)
	}()

	var visivel bool
	var corAtual uintptr
	tick := time.NewTicker(45 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-i.parar:
			return
		case <-tick.C:
		}
		var cor uintptr
		switch {
		case i.active.Load():
			cor = corGravando
		case i.processando.Load():
			cor = corProcessando
		}
		if cor == 0 {
			if visivel {
				for _, j := range jan {
					x11.unmapWindow(dpy, j.id)
				}
				x11.flush(dpy)
				visivel = false
			}
			continue
		}
		if cor != corAtual || !visivel {
			for _, j := range jan {
				x11.setWindowBackground(dpy, j.id, cor)
				x11.clearWindow(dpy, j.id)
			}
			corAtual = cor
		}
		// Os mapeamentos repetidos reempilham a borda sobre janelas novas.
		for _, j := range jan {
			x11.mapRaised(dpy, j.id)
		}
		visivel = true
		x11.flush(dpy)
	}
}

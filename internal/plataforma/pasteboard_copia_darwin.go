//go:build darwin

package plataforma

import (
	"errors"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// Cópia completa do pasteboard, para o ditado não apagar o que o usuário tinha
// copiado (texto, imagem, arquivos, RTF, HTML, tipos privados de apps). Os
// bytes de cada tipo de cada item ficam em memória do Go; o item volta com os
// mesmos tipos. Tipos dinâmicos (dyn.*) são derivados pelo sistema e ficam de
// fora, assim como dados que o app de origem só entrega sob demanda e não
// devolveu (promessas de arquivo).

// maxCopiaPasteboard: acima disso não se guarda nada e o pasteboard fica com
// o ditado.
const maxCopiaPasteboard = 128 << 20

type itemPasteboard struct {
	tipos []string
	dados [][]byte
}

type copiaPasteboard struct {
	itens []itemPasteboard
}

var errCopiaPasteboardGrande = errors.New("pasteboard grande demais para copiar")

func (c copiaPasteboard) vazia() bool { return len(c.itens) == 0 }

// copiarPasteboard lê todos os itens e tipos do pasteboard. Deve rodar dentro
// de comPool.
func copiarPasteboard(pb objc.ID) (copiaPasteboard, error) {
	var c copiaPasteboard
	itens := pb.Send(objc.RegisterName("pasteboardItems"))
	if itens == 0 {
		return c, nil
	}
	total := 0
	n := objc.Send[uint64](itens, objc.RegisterName("count"))
	for i := uint64(0); i < n; i++ {
		item := itens.Send(objc.RegisterName("objectAtIndex:"), i)
		tipos := item.Send(objc.RegisterName("types"))
		if item == 0 || tipos == 0 {
			continue
		}
		var it itemPasteboard
		nt := objc.Send[uint64](tipos, objc.RegisterName("count"))
		for j := uint64(0); j < nt; j++ {
			tipo := tipos.Send(objc.RegisterName("objectAtIndex:"), j)
			nome := nsParaGo(tipo)
			if nome == "" || strings.HasPrefix(nome, "dyn.") {
				continue
			}
			data := item.Send(objc.RegisterName("dataForType:"), tipo)
			if data == 0 {
				continue
			}
			tam := int(objc.Send[uint64](data, objc.RegisterName("length")))
			total += tam
			if total > maxCopiaPasteboard {
				return copiaPasteboard{}, errCopiaPasteboardGrande
			}
			buf := make([]byte, tam)
			if tam > 0 {
				p := objc.Send[uintptr](data, objc.RegisterName("bytes"))
				if p == 0 {
					continue
				}
				copy(buf, unsafe.Slice((*byte)(cPointer(p)), tam))
			}
			it.tipos = append(it.tipos, nome)
			it.dados = append(it.dados, buf)
		}
		if len(it.tipos) > 0 {
			c.itens = append(c.itens, it)
		}
	}
	return c, nil
}

// restaurar devolve o conteúdo copiado, trocando o que estiver no pasteboard.
func (c copiaPasteboard) restaurar(pb objc.ID) error {
	pb.Send(objc.RegisterName("clearContents"))
	if c.vazia() {
		return nil // o pasteboard original estava vazio
	}
	array := objc.ID(objc.GetClass("NSMutableArray")).Send(objc.RegisterName("array"))
	for _, it := range c.itens {
		item := objc.ID(objc.GetClass("NSPasteboardItem")).Send(objc.RegisterName("new"))
		if item == 0 {
			return errors.New("NSPasteboardItem indisponível")
		}
		ok := false
		for i, tipo := range it.tipos {
			var data objc.ID
			if len(it.dados[i]) == 0 {
				data = objc.ID(objc.GetClass("NSData")).Send(objc.RegisterName("data"))
			} else {
				data = objc.ID(objc.GetClass("NSData")).Send(objc.RegisterName("dataWithBytes:length:"),
					uintptr(unsafe.Pointer(&it.dados[i][0])), uint64(len(it.dados[i])))
			}
			if objc.Send[bool](item, objc.RegisterName("setData:forType:"), data, nsString(tipo)) {
				ok = true
			}
		}
		if ok {
			array.Send(objc.RegisterName("addObject:"), item)
		}
		item.Send(objc.RegisterName("release"))
	}
	if objc.Send[uint64](array, objc.RegisterName("count")) == 0 {
		return errors.New("nenhum tipo do pasteboard original pôde ser restaurado")
	}
	if !objc.Send[bool](pb, objc.RegisterName("writeObjects:"), array) {
		return errors.New("NSPasteboard recusou a restauração")
	}
	return nil
}

func nsParaGo(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[uintptr](s, objc.RegisterName("UTF8String"))
	if p == 0 {
		return ""
	}
	return cString(p)
}

func cString(p uintptr) string {
	n := 0
	for *(*byte)(cPointer(p + uintptr(n))) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(cPointer(p)), n))
}

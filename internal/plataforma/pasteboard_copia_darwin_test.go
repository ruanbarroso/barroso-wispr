//go:build darwin

package plataforma

import (
	"bytes"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

func TestCopiarRestaurarPasteboard(t *testing.T) {
	var falha string
	comPool(func() {
		pb := objc.ID(objc.GetClass("NSPasteboard")).Send(objc.RegisterName("pasteboardWithUniqueName"))
		if pb == 0 {
			falha = "pasteboard de teste indisponível"
			return
		}
		defer pb.Send(objc.RegisterName("releaseGlobally"))

		png := bytes.Repeat([]byte{0x89, 'P', 'N', 'G', 0, 1, 2}, 1000)
		item := objc.ID(objc.GetClass("NSPasteboardItem")).Send(objc.RegisterName("new"))
		for tipo, dados := range map[string][]byte{
			"public.png":             png,
			"public.utf8-plain-text": []byte("legenda"),
			"com.exemplo.privado":    {1, 2, 3, 4},
		} {
			data := objc.ID(objc.GetClass("NSData")).Send(objc.RegisterName("dataWithBytes:length:"),
				uintptr(unsafe.Pointer(&dados[0])), uint64(len(dados)))
			item.Send(objc.RegisterName("setData:forType:"), data, nsString(tipo))
		}
		arr := objc.ID(objc.GetClass("NSMutableArray")).Send(objc.RegisterName("array"))
		arr.Send(objc.RegisterName("addObject:"), item)
		pb.Send(objc.RegisterName("clearContents"))
		if !objc.Send[bool](pb, objc.RegisterName("writeObjects:"), arr) {
			falha = "não gravou o pasteboard de teste"
			return
		}

		copia, err := copiarPasteboard(pb)
		if err != nil {
			falha = err.Error()
			return
		}
		if err := gravarPasteboard(pb, "ditado", true); err != nil {
			falha = err.Error()
			return
		}
		if err := copia.restaurar(pb); err != nil {
			falha = err.Error()
			return
		}
		depois, err := copiarPasteboard(pb)
		if err != nil {
			falha = err.Error()
			return
		}
		quer := map[string][]byte{"public.png": png, "public.utf8-plain-text": []byte("legenda"), "com.exemplo.privado": {1, 2, 3, 4}}
		achou := map[string][]byte{}
		for _, it := range depois.itens {
			for i, tipo := range it.tipos {
				achou[tipo] = it.dados[i]
			}
		}
		for tipo, dados := range quer {
			if !bytes.Equal(achou[tipo], dados) {
				falha = "tipo não voltou igual: " + tipo
				return
			}
		}
		if _, ok := achou["org.nspasteboard.TransientType"]; ok {
			falha = "marca transitória do ditado sobrou após restaurar"
		}
	})
	if falha != "" {
		t.Fatal(falha)
	}
}

package main

import "testing"

func TestGravarNVTamanhoCerto(t *testing.T) {
	for _, pontos := range []int{384, 576} {
		b := gravarNV(pontos)
		larg := pontos / 8
		quer := 5 + 4 + larg*altoTopo + 4 + larg*altoFecho
		if len(b) != quer || b[2] != fs || b[3] != 'q' || b[4] != 2 {
			t.Fatalf("%d pontos: %d bytes, quer %d", pontos, len(b), quer)
		}
	}
}

func TestTesteNVAlturaEmBytes(t *testing.T) {
	b := testeNV()
	// ESC @ FS q 1 xL xH yL yH: 8 bytes de largura, 8 de altura (64 pontos / 8).
	if b[5] != 8 || b[7] != 8 {
		t.Fatalf("x=%d y=%d", b[5], b[7])
	}
}

func TestVariantesPorLargura(t *testing.T) {
	for _, pontos := range []int{384, 576} {
		vs := variantes(pontos)
		if len(vs) != 4 || len(vs["C imagem inteira"]) < pontos/8*1100 {
			t.Fatalf("%d: %d variantes", pontos, len(vs))
		}
	}
}

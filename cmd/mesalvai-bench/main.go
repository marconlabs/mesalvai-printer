// mesalvai-bench mede quanto a impressora da loja demora com três jeitos de montar o mesmo papel:
//
//	A  texto nativo      (ESC/POS: texto dobrado, inverso, negrito; quase nenhum byte)
//	B  híbrido           (topo e fecho em imagem; corpo em texto nativo)
//	C  imagem inteira    (largura inteira x ~1100 linhas, com faixa preta grande)
//	D  híbrido na memória (como B, mas topo e fecho saem da memória da impressora com FS p;
//	                       só roda se a impressora confirmar o teste de FS q, ver --nv)
//
// Largura do papel: --largura 48|58 (384 pontos) ou 80 (576 pontos). Guia: docs/processos/bench-impressao.md.
//
// Serve para decidir, com número, quanto do papel pode ser desenho sem atrasar o pico (docs/negocio.md,
// "Identidade nos papéis"). Imprime papéis de teste na impressora escolhida: use com a loja avisada.
//
//	go run ./cmd/mesalvai-bench --impressora "tcp://192.168.0.50" --rodadas 3
//	go run ./cmd/mesalvai-bench --impressora "Elgin i9" --largura 80 --nv   # testa FS q e, se saiu certo, mede a variante D
//	go run ./cmd/mesalvai-bench --impressora "Elgin i9" --auto        # sem perguntar: mede só o tempo de envio
//
// Sem --auto, o programa pede um Enter quando o papel terminar de sair: o tempo total é o do relógio do operador.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/marconlabs/mesalvai-printer/internal/impressora"
)

const (
	esc = 0x1b
	gs  = 0x1d
	fs  = 0x1c
	lf  = 0x0a
)

// ── pedaços de papel ────────────────────────────────────────────────────────

func texto(b []byte, s string) []byte { return append(b, []byte(s+"\n")...) }

func estilo(b []byte, dobrado, negrito, inverso bool) []byte {
	n := byte(0)
	if dobrado {
		n = 0x11
	}
	inv := byte(0)
	if inverso {
		inv = 1
	}
	neg := byte(0)
	if negrito {
		neg = 1
	}
	return append(b, gs, '!', n, esc, 'E', neg, gs, 'B', inv)
}

// corpoNativo: o miolo do papel de cozinha, só texto da impressora.
func corpoNativo(b []byte) []byte {
	b = append(b, esc, 'a', 1)
	b = estilo(b, true, true, true)
	b = texto(b, "  ENTREGA #5670  ")
	b = estilo(b, false, false, false)
	b = texto(b, "COZINHA - pedido 20:14 - sai ate 20:55")
	b = append(b, esc, 'a', 0)
	b = texto(b, "================================")
	b = estilo(b, false, true, true)
	b = texto(b, "! OBSERVACAO: mandar sache de ketchup")
	b = estilo(b, true, true, false)
	b = texto(b, "1x Marmitex Executivo de frango")
	b = estilo(b, false, true, false)
	b = texto(b, "  COM FAROFA")
	b = estilo(b, false, false, false)
	b = texto(b, "================================")
	for i := 1; i <= 6; i++ {
		b = estilo(b, false, true, false)
		b = texto(b, fmt.Sprintf("[ ] %dx Item de exemplo %d", i, i))
	}
	b = estilo(b, false, false, false)
	return b
}

// imagem gera pontos x linhas em GS v 0. `faixa` = quantas linhas viram preto sólido (a faixa do código).
// O resto é um padrão de traços que lembra texto e logo (densidade média), sempre o mesmo.
func imagem(pontos, linhas, faixa int) []byte {
	larg := pontos / 8
	dados := make([]byte, 0, larg*linhas)
	for y := 0; y < linhas; y++ {
		for x := 0; x < larg; x++ {
			switch {
			case y < faixa:
				dados = append(dados, 0xFF)
			case (y/6)%3 == 0:
				dados = append(dados, 0x00)
			default:
				dados = append(dados, byte(0x5A+(x*7+y*3)%0x50))
			}
		}
	}
	h := []byte{gs, 'v', '0', 0, byte(larg & 0xff), byte(larg >> 8), byte(linhas & 0xff), byte(linhas >> 8)}
	return append(h, dados...)
}

func fim(b []byte) []byte {
	b = append(b, esc, 'a', 1)
	b = estilo(b, false, true, false)
	b = texto(b, "PRONTO")
	b = append(b, esc, 'd', 4, gs, 'V', 'B', 0)
	return b
}

// Alturas (em pontos, múltiplos de 8) do topo e do fecho em imagem.
const (
	altoTopo  = 96
	altoFecho = 64
)

func variantes(pontos int) map[string][]byte {
	a := corpoNativo([]byte{esc, '@'})
	a = fim(a)

	bh := []byte{esc, '@', esc, 'a', 1}
	bh = append(bh, imagem(pontos, altoTopo, 0)...) // M + raio + número em Heavy Italic
	bh = corpoNativo(bh)
	bh = append(bh, esc, 'a', 1)
	bh = append(bh, imagem(pontos, altoFecho, 0)...) // raio + M + site no fecho
	bh = fim(bh)

	c := []byte{esc, '@', esc, 'a', 1}
	c = append(c, imagem(pontos, 1100, 260)...)
	c = fim(c)
	return map[string][]byte{"A texto nativo": a, "B híbrido": bh, "C imagem inteira": c, "D híbrido FS p": hibridoNV()}
}

// hibridoNV é a variante D: igual à B, mas o topo e o fecho saem da memória (FS p 1 e FS p 2).
// A gravação (gravarNV) é mandada UMA vez antes e não entra na medição.
func hibridoNV() []byte {
	d := []byte{esc, '@', esc, 'a', 1, fs, 'p', 1, 0}
	d = corpoNativo(d)
	d = append(d, esc, 'a', 1, fs, 'p', 2, 0)
	return fim(d)
}

// gravarNV grava as 2 imagens (topo e fecho) na memória da impressora (FS q): gasta flash, rode uma vez só.
func gravarNV(pontos int) []byte {
	larg := pontos / 8
	topo := imagem(pontos, altoTopo, 0)[8:] // tira o cabeçalho GS v 0: sobram só os pontos
	fecho := imagem(pontos, altoFecho, 0)[8:]
	b := []byte{esc, '@', fs, 'q', 2}
	b = append(b, byte(larg&0xff), byte(larg>>8), byte((altoTopo/8)&0xff), byte((altoTopo/8)>>8))
	b = append(b, topo...)
	b = append(b, byte(larg&0xff), byte(larg>>8), byte((altoFecho/8)&0xff), byte((altoFecho/8)>>8))
	b = append(b, fecho...)
	return b
}

// testeNV grava um quadrado 64x64 na memória (FS q; x e y em bytes = pontos/8) e imprime 2 vezes (FS p).
func testeNV() []byte {
	const lado = 64
	larg := lado / 8
	dados := make([]byte, 0, larg*lado)
	for y := 0; y < lado; y++ {
		for x := 0; x < larg; x++ {
			if y < 4 || y >= lado-4 || x == 0 || x == larg-1 {
				dados = append(dados, 0xFF)
			} else {
				dados = append(dados, 0x18)
			}
		}
	}
	b := []byte{esc, '@', fs, 'q', 1, byte(larg & 0xff), byte(larg >> 8), byte((lado / 8) & 0xff), byte((lado / 8) >> 8)}
	b = append(b, dados...)
	b = append(b, esc, 'a', 1, fs, 'p', 1, 0, lf, fs, 'p', 1, 0, lf)
	b = texto(b, "FS q / FS p: saiu 2 quadrados acima?")
	b = append(b, esc, 'd', 4, gs, 'V', 'B', 0)
	return b
}

type resultado struct {
	Variante string    `json:"variante"`
	Bytes    int       `json:"bytes"`
	EnvioMS  []int64   `json:"envio_ms"`
	TotalS   []float64 `json:"total_s,omitempty"`
}

func mediana(v []int64) int64 {
	if len(v) == 0 {
		return 0
	}
	c := append([]int64(nil), v...)
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	return c[len(c)/2]
}

func main() {
	nome := flag.String("impressora", "", `nome da impressora ou "tcp://host[:9100]"`)
	rodadas := flag.Int("rodadas", 3, "quantas vezes cada papel")
	auto := flag.Bool("auto", false, "não pergunta o fim do papel; mede só o envio")
	nv := flag.Bool("nv", false, "testa a imagem na memória da impressora (FS q, grava na flash) e, se saiu certo, mede a variante D")
	nvOk := flag.Bool("nv-ok", false, "com --nv e --auto: já sei que esta impressora aceita FS q (não pergunta)")
	largura := flag.Int("largura", 58, "largura do papel em mm: 48, 58 (384 pontos) ou 80 (576 pontos)")
	saida := flag.String("saida", "bench-impressao.json", "arquivo com o resultado")
	flag.Parse()
	if *nome == "" {
		fmt.Fprintln(os.Stderr, "informe --impressora")
		os.Exit(2)
	}
	if *largura != 48 && *largura != 58 && *largura != 80 {
		fmt.Fprintln(os.Stderr, "--largura: 48, 58 ou 80")
		os.Exit(2)
	}
	pontos := 384
	if *largura == 80 {
		pontos = 576
	}
	ctx := context.Background()
	ent := bufio.NewReader(os.Stdin)
	var tudo []resultado
	vs := variantes(pontos)
	ordem := []string{"A texto nativo", "B híbrido", "C imagem inteira"}
	if *nv {
		fmt.Printf("\n== FS q / FS p (%d pontos): grava na flash da impressora\n", pontos)
		if err := impressora.Imprimir(ctx, *nome, testeNV()); err != nil {
			fmt.Fprintln(os.Stderr, "erro:", err)
			os.Exit(1)
		}
		saiu := *auto && *nvOk
		if !*auto {
			fmt.Print("  saíram 2 quadrados iguais acima do texto, sem letras estranhas? (s/n) ")
			resp, _ := ent.ReadString('\n')
			saiu = len(resp) > 0 && (resp[0] == 's' || resp[0] == 'S')
		}
		fmt.Printf("  memória da impressora (FS q): %v\n", map[bool]string{true: "FUNCIONA", false: "não confirmado (variante D não roda)"}[saiu])
		if saiu {
			if err := impressora.Imprimir(ctx, *nome, gravarNV(pontos)); err != nil {
				fmt.Fprintln(os.Stderr, "erro:", err)
				os.Exit(1)
			}
			ordem = append(ordem, "D híbrido FS p")
		}
	}
	for _, nomeV := range ordem {
		dados := vs[nomeV]
		r := resultado{Variante: nomeV, Bytes: len(dados)}
		fmt.Printf("\n== %s (%d bytes)\n", nomeV, len(dados))
		for i := 1; i <= *rodadas; i++ {
			t0 := time.Now()
			if err := impressora.Imprimir(ctx, *nome, dados); err != nil {
				fmt.Fprintln(os.Stderr, "erro:", err)
				os.Exit(1)
			}
			envio := time.Since(t0)
			r.EnvioMS = append(r.EnvioMS, envio.Milliseconds())
			if !*auto {
				fmt.Printf("  rodada %d: enviado em %d ms. Aperte Enter quando a palavra PRONTO terminar de sair... ", i, envio.Milliseconds())
				_, _ = ent.ReadString('\n')
				r.TotalS = append(r.TotalS, time.Since(t0).Seconds())
			} else {
				fmt.Printf("  rodada %d: enviado em %d ms\n", i, envio.Milliseconds())
				time.Sleep(3 * time.Second)
			}
		}
		tudo = append(tudo, r)
	}
	fmt.Println("\nResumo (mediana):")
	for _, r := range tudo {
		linha := fmt.Sprintf("  %-18s %6d bytes  envio %5d ms", r.Variante, r.Bytes, mediana(r.EnvioMS))
		if len(r.TotalS) > 0 {
			ts := append([]float64(nil), r.TotalS...)
			sort.Float64s(ts)
			linha += fmt.Sprintf("  total %.1f s", ts[len(ts)/2])
		}
		fmt.Println(linha)
	}
	if b, err := json.MarshalIndent(tudo, "", "  "); err == nil {
		_ = os.WriteFile(*saida, b, 0o644)
		fmt.Println("\nresultado salvo em", *saida)
	}
}

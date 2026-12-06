package agente

import (
	"strings"
	"testing"
	"time"
)

// O cabeçalho que o programa monta sozinho cabe em 32 colunas (48 e 58 mm) e,
// por tabela, em 80 mm (48 colunas).
func TestCabecalhoCabeNoPapelEstreito(t *testing.T) {
	b := string(CabecalhoReserva("Cozinha", "A impressora da cozinha ficou sem papel e sem resposta há mais de dois minutos", 58))
	for _, l := range strings.Split(b, "\n") {
		limpa := strings.Map(func(r rune) rune {
			if r < 0x20 || r > 0x7e {
				return -1
			}
			return r
		}, l)
		// tira os parâmetros dos comandos ESC/GS (bytes imprimíveis após 0x1b/0x1d)
		if len(limpa) > colunasMinimas+5 { // + as letras dos comandos (ESC E, GS B…) que sobram no filtro
			t.Errorf("linha passa de 32 colunas: %q (%d)", limpa, len(limpa))
		}
	}
	if got := motivoCurto(strings.Repeat("a", 50)); len(got) != colunasMinimas {
		t.Errorf("motivo curto: %d", len(got))
	}
	if len(strings.TrimSuffix(linhaTracos, "\n")) != colunasMinimas {
		t.Errorf("linha de traços deve ter 32 colunas")
	}
}

// texto do papel como a impressora o mostra: sem bytes de comando (ESC/GS e o parâmetro).
func textoDoPapel(b []byte) string {
	var o []byte
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == 0x1b && i+1 < len(b) && (b[i+1] == '@'):
			i++
		case b[i] == 0x1b || b[i] == 0x1d:
			i += 2
			if i-1 < len(b) && b[i-1] == 'V' {
				i += 1
			}
		case b[i] == '\n' || (b[i] >= 0x20 && b[i] < 0x7f):
			o = append(o, b[i])
		}
	}
	return string(o)
}

// O teste local tem o mesmo desenho do papelDeTeste da API: faixa TESTE, Área em caixa, data, largura, régua.
func TestPapelDeTesteLocalNoDesenhoNovo(t *testing.T) {
	agora := time.Date(2026, 12, 6, 20, 14, 0, 0, time.UTC)
	for _, c := range []struct{ mm, cols int }{{0, 32}, {58, 32}, {80, 48}} {
		b := PapelDeTesteLocal("Cozinha e Bar", c.mm, agora)
		txt := textoDoPapel(b)
		for _, quer := range []string{"TESTE", "COZINHA E BAR", "06/12 20:14", regua(c.cols), "colunas", "Esquerda", "Mesalvai"} {
			if !strings.Contains(txt, quer) {
				t.Errorf("%d mm: faltou %q em\n%s", c.mm, quer, txt)
			}
		}
		if !strings.Contains(txt, "+"+strings.Repeat("-", c.cols-2)+"+") {
			t.Errorf("%d mm: caixa com %d colunas", c.mm, c.cols)
		}
		if !strings.Contains(string(b), "\x1dB\x01") {
			t.Errorf("%d mm: sem faixa preta (GS B 1)", c.mm)
		}
		for _, l := range strings.Split(txt, "\n") {
			if len(l) > c.cols+1 { // +1: o "!" do GS ! que sobra no filtro
				t.Errorf("%d mm: linha passa de %d colunas: %q", c.mm, c.cols, l)
			}
		}
	}
}

func TestFaixaECaixaQuebramPalavras(t *testing.T) {
	if got := quebrar("A impressora da cozinha ficou sem papel", 28); len(got) != 2 || got[0] != "A impressora da cozinha" {
		t.Errorf("quebrar: %q", got)
	}
	if got := quebrar("supercalifragilisticoexpialidoso", 10); len(got) != 4 {
		t.Errorf("palavra comprida corta: %q", got)
	}
}

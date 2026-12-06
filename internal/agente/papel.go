package agente

import (
	"fmt"
	"strings"
	"time"
)

// Bytes ESC/POS que o programa monta sozinho (o resto vem pronto do servidor).
var (
	escInit      = []byte{0x1b, 0x40}       // ESC @
	escCentro    = []byte{0x1b, 0x61, 1}    // ESC a 1
	escNegrito   = []byte{0x1b, 0x45, 1}    // ESC E 1
	escSemNegr   = []byte{0x1b, 0x45, 0}    // ESC E 0
	gsInverso    = []byte{0x1d, 0x42, 1}    // GS B 1 (branco sobre preto)
	gsSemInverso = []byte{0x1d, 0x42, 0}    // GS B 0
	escEsquerda  = []byte{0x1b, 0x61, 0}    // ESC a 0
	gsDuplo      = []byte{0x1d, 0x21, 0x11} // GS ! 0x11 (largura e altura em dobro)
	gsNormal     = []byte{0x1d, 0x21, 0}    // GS ! 0
	linhaTracos  = "--------------------------------\n"
	semAcentoRep = strings.NewReplacer(
		"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A",
		"é", "e", "ê", "e", "è", "e", "ë", "e", "É", "E", "Ê", "E", "È", "E", "Ë", "E",
		"í", "i", "î", "i", "ì", "i", "ï", "i", "Í", "I", "Î", "I", "Ì", "I", "Ï", "I",
		"ó", "o", "ô", "o", "õ", "o", "ò", "o", "ö", "o", "Ó", "O", "Ô", "O", "Õ", "O", "Ò", "O", "Ö", "O",
		"ú", "u", "û", "u", "ù", "u", "ü", "u", "Ú", "U", "Û", "U", "Ù", "U", "Ü", "U",
		"ç", "c", "Ç", "C", "ñ", "n", "Ñ", "N", "º", "o", "ª", "a",
	)
)

// SemAcento tira acento e qualquer caractere fora do ASCII imprimível
// (impressora térmica sem code page certa imprime lixo).
func SemAcento(s string) string {
	s = semAcentoRep.Replace(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 0x20 && r < 0x7f {
			b.WriteRune(r)
		} else if r == '\n' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// colunasMinimas: o cabeçalho que o programa monta sozinho cabe no papel mais
// estreito (48/58 mm = 32 colunas na fonte A), sem quebrar no meio da palavra.
const colunasMinimas = 32

// colunasDe: 80 mm = 48 colunas; 48/58 mm (ou largura desconhecida) = 32.
func colunasDe(mm int) int {
	if mm >= 72 {
		return 48
	}
	return colunasMinimas
}

// quebrar parte o texto em linhas de até n letras, só entre palavras (palavra maior que n é cortada).
func quebrar(texto string, n int) []string {
	var out []string
	atual := ""
	for _, p := range strings.Fields(texto) {
		for len(p) > n {
			if atual != "" {
				out = append(out, atual)
				atual = ""
			}
			out = append(out, p[:n])
			p = p[n:]
		}
		switch {
		case atual == "":
			atual = p
		case len(atual)+1+len(p) <= n:
			atual += " " + p
		default:
			out = append(out, atual)
			atual = p
		}
	}
	if atual != "" || len(out) == 0 {
		out = append(out, atual)
	}
	return out
}

func centrada(l string, n int) string {
	sobra := n - len(l)
	if sobra <= 0 {
		return l
	}
	esq := sobra / 2
	return strings.Repeat(" ", esq) + l + strings.Repeat(" ", sobra-esq)
}

// Os blocos abaixo são os do papel do pedido da API (src/lib/impressao/modelos.ts, `Papel.faixa` e
// `Papel.caixa`): faixa preta de ponta a ponta com o texto branco e caixa vazada em ASCII. Mexeu lá, mexa aqui.

// faixaPreta: texto centralizado em faixa preta (GS B 1); `grande` = largura e altura em dobro (metade das colunas).
func faixaPreta(texto string, cols int, grande bool) []byte {
	c := cols
	gs := gsNormal
	if grande {
		c = cols / 2
		gs = gsDuplo
	}
	var b []byte
	b = append(b, escCentro...)
	b = append(b, escNegrito...)
	b = append(b, gs...)
	b = append(b, gsInverso...)
	for _, l := range quebrar(strings.ToUpper(SemAcento(strings.TrimSpace(texto))), c) {
		b = append(b, centrada(l, c)+"\n"...)
	}
	b = append(b, gsSemInverso...)
	b = append(b, gsNormal...)
	b = append(b, escSemNegr...)
	b = append(b, escEsquerda...)
	return b
}

// caixaVazada: moldura `+---+` / `| texto |`, linhas centralizadas, em negrito.
func caixaVazada(linhas []string, cols int) []byte {
	topo := "+" + strings.Repeat("-", cols-2) + "+\n"
	var b []byte
	b = append(b, escNegrito...)
	b = append(b, topo...)
	for _, bruto := range linhas {
		for _, l := range quebrar(SemAcento(bruto), cols-4) {
			b = append(b, "| "+centrada(l, cols-4)+" |\n"...)
		}
	}
	b = append(b, topo...)
	b = append(b, escSemNegr...)
	return b
}

func tracos(cols int) string { return strings.Repeat("-", cols) + "\n" }

// cabecalho: o cabeçalho de Área que vem ANTES do papel do servidor (reserva, setor sem impressora):
// faixa preta grande com o NOME DA ÁREA, caixa com o aviso e filete. Mesmo desenho do `cabecalhoDaArea` da API.
func cabecalho(area string, cols int, linhas ...string) []byte {
	b := append([]byte{}, escInit...)
	b = append(b, faixaPreta(area, cols, true)...)
	if len(linhas) > 0 {
		b = append(b, caixaVazada(linhas, cols)...)
	}
	b = append(b, tracos(cols)...)
	return b
}

// CabecalhoSetor: NOME DA ÁREA no topo (Área sem impressora própria que saiu na da frente).
// `mm` = largura do papel (0 = desconhecida = 32 colunas).
func CabecalhoSetor(setor string, mm int) []byte {
	return cabecalho(setor, colunasDe(mm))
}

// CabecalhoReserva: NOME DA ÁREA + "SAIU NA RESERVA" + o motivo curto.
func CabecalhoReserva(setor, motivo string, mm int) []byte {
	return cabecalho(setor, colunasDe(mm), "SAIU NA RESERVA", motivoCurto(motivo))
}

func motivoCurto(m string) string {
	m = strings.TrimSpace(SemAcento(m))
	if len(m) > colunasMinimas {
		m = m[:colunasMinimas-1] + "."
	}
	return m
}

func regua(cols int) string {
	var b strings.Builder
	for i := 1; i <= cols; i++ {
		if i%10 == 0 {
			fmt.Fprintf(&b, "%d", (i/10)%10)
		} else {
			fmt.Fprintf(&b, "%d", i%10)
		}
	}
	return b.String()
}

func zigue(cols int) string {
	return strings.Repeat("/\\", (cols+1)/2)[:cols] + "\n"
}

// PapelDeTesteLocal: o papel de teste de uma Área SEM depender do servidor, no mesmo desenho do `papelDeTeste`
// da API (variante sem o M raster): faixa TESTE, Área em caixa, loja/data, largura e colunas, régua, fecho.
// `mm` = largura do papel que o driver informa (0 = 32 colunas); `agora` = o instante impresso (dd/mm HH:MM).
func PapelDeTesteLocal(area string, mm int, agora time.Time) []byte {
	cols := colunasDe(mm)
	largura := mm
	if largura <= 0 {
		largura = 58
	}
	linha := func(txt string, centro bool) []byte {
		var b []byte
		if centro {
			b = append(b, escCentro...)
		}
		b = append(b, txt+"\n"...)
		if centro {
			b = append(b, escEsquerda...)
		}
		return b
	}
	b := append([]byte{}, escInit...)
	b = append(b, faixaPreta("TESTE", cols, true)...)
	b = append(b, caixaVazada([]string{strings.ToUpper(strings.TrimSpace(area))}, cols)...)
	b = append(b, linha("MESALVAI PRINTER - "+agora.Format("02/01 15:04"), true)...)
	b = append(b, escCentro...)
	b = append(b, zigue(cols)...)
	b = append(b, escNegrito...)
	b = append(b, linha(fmt.Sprintf("Papel %d mm - %d colunas", largura, cols), true)...)
	b = append(b, escSemNegr...)
	b = append(b, linha(regua(cols), false)...)
	for _, l := range quebrar("A regua tem que caber numa linha. Quebrou? Diminua as colunas.", cols) {
		b = append(b, l+"\n"...)
	}
	b = append(b, "Esquerda"+strings.Repeat(" ", cols-len("Esquerda")-len("Direita"))+"Direita\n"...)
	b = append(b, escNegrito...)
	b = append(b, "Acentos: acao, pao, cafe, voce\n"...)
	b = append(b, escSemNegr...)
	for _, l := range quebrar("Acentos desligados: sai sem acento (seguro).", cols) {
		b = append(b, l+"\n"...)
	}
	b = append(b, escCentro...)
	b = append(b, zigue(cols)...)
	b = append(b, escNegrito...)
	b = append(b, 0x1d, 0x21, 0x01)
	b = append(b, "Mesalvai\n"...)
	b = append(b, gsNormal...)
	b = append(b, escSemNegr...)
	b = append(b, escEsquerda...)
	b = append(b, tracos(cols)...)
	b = append(b, 0x1b, 0x64, 4, 0x1d, 0x56, 0x42, 0)
	return b
}

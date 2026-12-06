package agente

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/marconlabs/mesalvai-printer/internal/config"
	"github.com/marconlabs/mesalvai-printer/internal/fila"
	"github.com/marconlabs/mesalvai-printer/internal/impressora"
)

// "Acelerar impressão": o logo e o topo do papel ficam gravados na memória da
// impressora (FS q) e saem com um comando de 4 bytes (FS p) em vez de milhares
// de bytes de imagem por papel. Risco: impressora sem suporte imprime os bytes
// como texto-lixo e a memória é flash (desgaste). Por isso:
//   - só o botão da janela mexe (nunca o fluxo normal de pedido);
//   - grava UMA vez por impressora e só regrava se o hash do conteúdo mudar;
//   - a pessoa confirma "Saiu o logo certo?"; "Não" desliga pra sempre (até
//     apertar o botão de novo);
//   - o resultado vai ao servidor em saude.<setor>.nv, e é o servidor quem
//     decide mandar FS p só com nv.ok = true e o mesmo hash.

// PontosDe: pontos de largura do papel. 80 mm = 576; 48 e 58 mm = 384 (o
// padrão quando o driver não diz).
func PontosDe(mm int) int {
	if mm >= 72 {
		return 576
	}
	return 384
}

// MaxBytesNV: teto do que o programa grava na memória da impressora (as
// térmicas comuns têm 64 KB a 256 KB; passar disso pode apagar o que já tem).
const MaxBytesNV = 48 * 1024

// ConteudoNV é o que o teste manda: Gravar (FS q, vai uma vez por hash),
// Imprimir (FS p + texto da pergunta) e Hash (identifica o Gravar).
type ConteudoNV struct {
	Gravar   []byte
	Imprimir []byte
	Hash     string
}

// ConteudoNVTeste monta o teste mínimo em Go: uma imagem do tamanho do papel
// (borda e diagonal) e duas vias com FS p. O desenho do logo de verdade vem do
// servidor (ConteudoNV injetado em Opcoes); aqui só prova que a memória funciona.
func ConteudoNVTeste(pontos int) ConteudoNV {
	const alto = 32 // pontos (múltiplo de 8)
	larg := pontos / 8
	img := make([]byte, 0, larg*alto)
	for y := 0; y < alto; y++ {
		for x := 0; x < larg; x++ {
			switch {
			case y < 2 || y >= alto-2 || x == 0 || x == larg-1:
				img = append(img, 0xFF)
			case x == (y*larg)/alto:
				img = append(img, 0xF0)
			default:
				img = append(img, 0x00)
			}
		}
	}
	// FS q n xL xH yL yH d...  (x = pontos/8; y = pontos/8 na vertical)
	gravar := []byte{0x1b, '@', 0x1c, 'q', 1, byte(larg & 0xff), byte(larg >> 8), byte((alto / 8) & 0xff), byte((alto / 8) >> 8)}
	gravar = append(gravar, img...)
	imprimir := []byte{0x1b, '@', 0x1b, 'a', 1, 0x1c, 'p', 1, 0, '\n', 0x1c, 'p', 1, 0, '\n'}
	// Mesmo desenho do papel de teste (faixa TESTE, caixa, data, filete): quem lê já conhece o papel.
	cols := colunasDe(pontos / 8)
	imprimir = append(imprimir, faixaPreta("TESTE", cols, true)...)
	imprimir = append(imprimir, caixaVazada([]string{"ACELERAR IMPRESSAO", fmt.Sprintf("%d pontos", pontos)}, cols)...)
	imprimir = append(imprimir, escCentro...)
	imprimir = append(imprimir, []byte(time.Now().Format("02/01 15:04")+"\n")...)
	imprimir = append(imprimir, escEsquerda...)
	imprimir = append(imprimir, []byte("Sairam 2 quadros iguais acima?\nSe sairam letras estranhas, responda NAO.\n"+tracos(cols))...)
	imprimir = append(imprimir, 0x1b, 'd', 4, 0x1d, 'V', 'B', 0)
	sum := sha256.Sum256(gravar)
	return ConteudoNV{Gravar: gravar, Imprimir: imprimir, Hash: hex.EncodeToString(sum[:8])}
}

// nvPendente: teste NV impresso esperando "saiu o logo certo?".
type nvPendente struct {
	Impressora string
	Hash       string
	Largura    int
}

// conteudoNV pega os bytes do teste: o servidor (GET /api/entregas/printer-agent/nv, só na hora
// do botão) ou, se a rota não existe/falha, o teste mínimo em Go. O hash que
// vale é o do servidor.
func (a *Agente) conteudoNV(ctx context.Context, pontos int) ConteudoNV {
	if a.op.ConteudoNV != nil {
		return a.op.ConteudoNV(ctx, pontos)
	}
	if a.cfg.Get().Chave != "" {
		cn, err := a.baixarNV(ctx, pontos)
		if err == nil {
			return cn
		}
		a.op.Log.Warn("aceleração: conteúdo do servidor indisponível, uso o teste mínimo", "erro", err)
	}
	return ConteudoNVTeste(pontos)
}

func (a *Agente) baixarNV(ctx context.Context, pontos int) (ConteudoNV, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r, err := a.client().Nv(ctx, pontos)
	if err != nil {
		return ConteudoNV{}, err
	}
	g, err := base64.StdEncoding.DecodeString(r.GravarB64)
	if err != nil {
		return ConteudoNV{}, fmt.Errorf("gravar_b64: %w", err)
	}
	im, err := base64.StdEncoding.DecodeString(r.ImprimirB64)
	if err != nil {
		return ConteudoNV{}, fmt.Errorf("imprimir_b64: %w", err)
	}
	if r.Hash == "" || len(g) == 0 || len(g) > MaxBytesNV || !bytes.Contains(g, []byte{0x1c, 'q'}) || !bytes.Contains(im, []byte{0x1c, 'p'}) {
		return ConteudoNV{}, errors.New("resposta sem FS q/FS p válidos")
	}
	return ConteudoNV{Gravar: g, Imprimir: im, Hash: r.Hash}, nil
}

// nvConviteLocked (com a.mu preso): setores com impressora escolhida que nunca
// responderam o teste da aceleração (sem entrada em config.Nv), sem pergunta em
// aberto, e só com a fila vazia: no pico o convite não aparece. Só convida:
// imprimir/gravar continua dependendo do toque em "Acelerar impressão (testar)".
func (a *Agente) nvConviteLocked() []string {
	c := a.cfg.Get()
	if c.Chave == "" || a.fila.Tamanho() > 0 {
		return nil
	}
	var out []string
	for _, s := range c.Lista() {
		nome := c.Setor(s.Key).Impressora
		if nome == "" {
			continue
		}
		if _, testada := c.Nv[nome]; testada {
			continue
		}
		if _, perguntando := a.nvPend[s.Key]; perguntando {
			continue
		}
		out = append(out, s.Key)
	}
	return out
}

func (a *Agente) nvPerguntas() []string {
	var out []string
	for k := range a.nvPend {
		out = append(out, k)
	}
	return out
}

// AcelerarTestar imprime o papel de teste da aceleração no setor (botão
// "Acelerar impressão"). Grava na memória só se esta impressora nunca gravou
// este conteúdo; senão só imprime com FS p. Depois a janela pergunta
// "Saiu o logo certo?" e AcelerarResponder guarda a resposta.
func (a *Agente) AcelerarTestar(ctx context.Context, setor string) error {
	c := a.cfg.Get()
	nome, _, _ := destino(c, fila.Item{Target: setor})
	if nome == "" {
		return impressora.ErrSemImpressora
	}
	pontos := PontosDe(a.larguraDe(nome))
	cn := a.conteudoNV(ctx, pontos)
	if len(cn.Gravar) == 0 || len(cn.Gravar) > MaxBytesNV {
		return errors.New("a imagem da aceleração não cabe com segurança na memória da impressora")
	}
	ja, tem := c.Nv[nome]
	jaGravado := tem && ja.Ok && ja.Hash == cn.Hash && ja.Largura == pontos
	dados := cn.Imprimir
	if !jaGravado {
		dados = append(append([]byte(nil), cn.Gravar...), cn.Imprimir...)
	}
	if l := a.lerAgora(ctx, nome); l.Lido && (l.Situacao == impressora.SemPapel || l.Situacao == impressora.TampaAberta) {
		return l.Erro()
	}
	if err := a.op.Imprimir(ctx, nome, dados); err != nil {
		a.marcarFalha(nome, err)
		return err
	}
	a.marcarOk(nome)
	a.mu.Lock()
	if a.nvPend == nil {
		a.nvPend = map[string]nvPendente{}
	}
	a.nvPend[setor] = nvPendente{Impressora: nome, Hash: cn.Hash, Largura: pontos}
	a.mu.Unlock()
	a.mudar(func(e *Estado) { e.NvPergunta = a.nvPerguntas() })
	return nil
}

// AcelerarResponder guarda a resposta de "Saiu o logo certo?". Sim liga a
// aceleração pra impressora (com o hash gravado); Não desliga e o programa
// nunca mais tenta sozinho.
func (a *Agente) AcelerarResponder(ctx context.Context, setor string, saiu bool) error {
	a.mu.Lock()
	p, ok := a.nvPend[setor]
	if ok {
		delete(a.nvPend, setor)
	}
	a.mu.Unlock()
	if !ok {
		return errors.New("não há teste de aceleração esperando resposta")
	}
	_ = a.cfg.Update(func(c *config.Config) {
		if c.Nv == nil {
			c.Nv = map[string]config.Nv{}
		}
		c.Nv[p.Impressora] = config.Nv{Ok: saiu, Hash: p.Hash, Largura: p.Largura}
	})
	a.mudar(func(e *Estado) { e.NvPergunta = a.nvPerguntas() })
	a.recalcularSaude()
	_ = a.enviarStatus(ctx, nil, nil)
	return nil
}

// AcelerarDesligar ("Desligar aceleração"): marca nv.ok = false na impressora
// do setor, sem apagar nada da memória dela. O servidor volta a mandar imagem.
func (a *Agente) AcelerarDesligar(ctx context.Context, setor string) error {
	c := a.cfg.Get()
	nome, _, _ := destino(c, fila.Item{Target: setor})
	if nome == "" {
		return impressora.ErrSemImpressora
	}
	_ = a.cfg.Update(func(c *config.Config) {
		if c.Nv == nil {
			c.Nv = map[string]config.Nv{}
		}
		n := c.Nv[nome]
		n.Ok = false
		c.Nv[nome] = n
	})
	a.mu.Lock()
	delete(a.nvPend, setor)
	a.mu.Unlock()
	a.mudar(func(e *Estado) { e.NvPergunta = a.nvPerguntas() })
	a.recalcularSaude()
	_ = a.enviarStatus(ctx, nil, nil)
	return nil
}

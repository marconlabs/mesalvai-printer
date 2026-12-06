package agente

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/marconlabs/mesalvai-printer/internal/config"
)

func nvSaidas(imp *impressoraFalsa) (gravou, total int) {
	imp.mu.Lock()
	defer imp.mu.Unlock()
	for _, s := range imp.saidas {
		total++
		if strings.Contains(s, "\x1cq") {
			gravou++
		}
	}
	return
}

func TestAcelerarGravaUmaVezPerguntaEGuarda(t *testing.T) {
	srv := novoServidor(t)
	imp := &impressoraFalsa{}
	a, cfg := rodar(t, srv, imp, func(c *config.Config) {
		c.Setores = map[string]config.SetorLocal{"frente": {Impressora: "EPSON"}}
	})
	ctx := context.Background()
	if len(cfg.Get().Nv) != 0 {
		t.Fatal("nada testado ainda: sem nv")
	}
	if err := a.AcelerarTestar(ctx, "frente"); err != nil {
		t.Fatal(err)
	}
	if g, _ := nvSaidas(imp); g != 1 {
		t.Fatalf("1ª vez grava (FS q): %d", g)
	}
	if p := a.Estado().NvPergunta; len(p) != 1 || p[0] != "frente" {
		t.Fatalf("pergunta: %v", p)
	}
	if _, ok := cfg.Get().Nv["EPSON"]; ok {
		t.Fatal("sem resposta da pessoa não guarda nada")
	}
	if err := a.AcelerarResponder(ctx, "frente", true); err != nil {
		t.Fatal(err)
	}
	nv := cfg.Get().Nv["EPSON"]
	if !nv.Ok || nv.Hash == "" || nv.Largura != 384 {
		t.Fatalf("nv: %+v", nv)
	}
	if len(a.Estado().NvPergunta) != 0 {
		t.Fatal("pergunta tem que sumir")
	}
	ate(t, func() bool { s := saudeDe(a, "frente"); return s.Nv != nil && s.Nv.Ok }, "nv na saúde")
	// Mesmo conteúdo: não regrava (flash), só FS p.
	if err := a.AcelerarTestar(ctx, "frente"); err != nil {
		t.Fatal(err)
	}
	if g, tot := nvSaidas(imp); g != 1 || tot < 2 {
		t.Fatalf("não regrava com o mesmo hash: grava=%d total=%d", g, tot)
	}
	// Conteúdo mudou (hash novo): regrava.
	a.op.ConteudoNV = func(_ context.Context, p int) ConteudoNV {
		c := ConteudoNVTeste(p)
		c.Gravar = append(c.Gravar, 0x00)
		c.Hash = "novo"
		return c
	}
	_ = a.AcelerarTestar(ctx, "frente")
	if g, _ := nvSaidas(imp); g != 2 {
		t.Fatalf("hash novo regrava: %d", g)
	}
}

func TestAcelerarNaoDesligaEResponderSemTesteFalha(t *testing.T) {
	srv := novoServidor(t)
	imp := &impressoraFalsa{}
	a, cfg := rodar(t, srv, imp, func(c *config.Config) {
		c.Setores = map[string]config.SetorLocal{"frente": {Impressora: "EPSON"}}
		c.Nv = map[string]config.Nv{}
	})
	ctx := context.Background()
	if err := a.AcelerarResponder(ctx, "frente", true); err == nil {
		t.Fatal("responder sem teste impresso tem que falhar")
	}
	_ = a.AcelerarTestar(ctx, "frente")
	_ = a.AcelerarResponder(ctx, "frente", false)
	if n, ok := cfg.Get().Nv["EPSON"]; !ok || n.Ok {
		t.Fatalf("Não = ok false: %+v", n)
	}
	// Ligar de novo e desligar pelo botão.
	_ = a.AcelerarTestar(ctx, "frente")
	_ = a.AcelerarResponder(ctx, "frente", true)
	_ = a.AcelerarDesligar(ctx, "frente")
	if cfg.Get().Nv["EPSON"].Ok {
		t.Fatal("desligar tem que pôr ok=false")
	}
	ate(t, func() bool { s := saudeDe(a, "frente"); return s.Nv != nil && !s.Nv.Ok }, "nv desligado na saúde")
}

func TestPedidoNormalNuncaMandaFSq(t *testing.T) {
	srv := novoServidor(t)
	imp := &impressoraFalsa{}
	_, _ = rodar(t, srv, imp, func(c *config.Config) {
		c.Setores = map[string]config.SetorLocal{"frente": {Impressora: "EPSON"}}
	})
	srv.job("j1", "frente")
	ate(t, func() bool { return srv.temAck("j1:impresso") }, "ack")
	if g, _ := nvSaidas(imp); g != 0 {
		t.Fatal("fluxo de pedido nunca grava na memória")
	}
}

func TestConteudoNVLarguras(t *testing.T) {
	for _, c := range []struct{ mm, pontos int }{{0, 384}, {48, 384}, {58, 384}, {80, 576}} {
		if PontosDe(c.mm) != c.pontos {
			t.Fatalf("%d mm", c.mm)
		}
	}
	cn := ConteudoNVTeste(576)
	// FS q 1 xL xH yL yH: 72 bytes de largura, 4 de altura (32 pontos).
	if cn.Gravar[2] != 0x1c || cn.Gravar[3] != 'q' || cn.Gravar[5] != 72 || cn.Gravar[7] != 4 || len(cn.Gravar) != 9+72*32 || len(cn.Gravar) > MaxBytesNV {
		t.Fatalf("cabeçalho FS q: % x", cn.Gravar[:10])
	}
}

func TestAcelerarUsaConteudoDoServidor(t *testing.T) {
	srv := novoServidor(t)
	gravar := append([]byte{0x1b, '@', 0x1c, 'q', 1, 1, 0, 1, 0}, make([]byte, 8)...)
	imprimir := []byte{0x1b, '@', 0x1c, 'p', 1, 0, '\n', 0x1b, 'd', 3}
	srv.nv = `{"hash":"abcdef0123456789","gravar_b64":"` + base64.StdEncoding.EncodeToString(gravar) + `","imprimir_b64":"` + base64.StdEncoding.EncodeToString(imprimir) + `"}`
	imp := &impressoraFalsa{}
	a, cfg := rodar(t, srv, imp, func(c *config.Config) {
		c.Setores = map[string]config.SetorLocal{"frente": {Impressora: "EPSON", Reserva: ""}}
	})
	// Antes do botão o servidor nunca é chamado.
	srv.mu.Lock()
	antes := len(srv.nvPedidos)
	srv.mu.Unlock()
	if antes != 0 {
		t.Fatal("conteúdo NV só é baixado no botão")
	}
	if err := a.AcelerarTestar(context.Background(), "frente"); err != nil {
		t.Fatal(err)
	}
	srv.mu.Lock()
	ped := append([]string(nil), srv.nvPedidos...)
	srv.mu.Unlock()
	if len(ped) != 1 || ped[0] != "largura=384|Bearer mpk_teste" {
		t.Fatalf("pedido: %v", ped)
	}
	if g, _ := nvSaidas(imp); g != 1 {
		t.Fatalf("grava o do servidor: %d", g)
	}
	_ = a.AcelerarResponder(context.Background(), "frente", true)
	if nv := cfg.Get().Nv["EPSON"]; !nv.Ok || nv.Hash != "abcdef0123456789" {
		t.Fatalf("guarda o hash do servidor: %+v", nv)
	}
	// Resposta inválida (sem FS q): cai no teste mínimo.
	srv.mu.Lock()
	srv.nv = `{"hash":"x","gravar_b64":"AAAA","imprimir_b64":"AAAA"}`
	srv.mu.Unlock()
	if cn := a.conteudoNV(context.Background(), 576); cn.Hash == "x" || len(cn.Gravar) == 0 {
		t.Fatal("resposta ruim não pode ser usada")
	}
}

func TestConviteAceleracaoSoForaDoPicoESoUmaVez(t *testing.T) {
	srv := novoServidor(t)
	imp := &impressoraFalsa{}
	a, _ := rodar(t, srv, imp, func(c *config.Config) {
		c.Setores = map[string]config.SetorLocal{"frente": {Impressora: "EPSON"}}
	})
	ctx := context.Background()
	if c := a.Estado().NvConvite; len(c) != 1 || c[0] != "frente" {
		t.Fatalf("impressora nunca testada, fila vazia: convida: %v", c)
	}
	if g, total := nvSaidas(imp); g != 0 || total != 0 {
		t.Fatalf("convite não imprime nem grava nada: gravou=%d saidas=%d", g, total)
	}
	if err := a.AcelerarTestar(ctx, "frente"); err != nil {
		t.Fatal(err)
	}
	if c := a.Estado().NvConvite; len(c) != 0 {
		t.Fatalf("com pergunta em aberto não convida de novo: %v", c)
	}
	if err := a.AcelerarResponder(ctx, "frente", false); err != nil {
		t.Fatal(err)
	}
	if c := a.Estado().NvConvite; len(c) != 0 {
		t.Fatalf("já respondeu (até Não): nunca mais convida sozinho: %v", c)
	}
}

# Medir a impressora da loja (mesalvai-bench)

Compara 4 jeitos de montar o mesmo papel e diz quanto cada um demora na impressora real:

| | O quê |
|---|---|
| A | texto nativo (quase nenhum byte) |
| B | híbrido: topo e fecho em imagem, corpo em texto |
| C | imagem inteira (~1100 linhas) |
| D | híbrido com o topo e o fecho na memória da impressora (`FS p`) |

Cada papel sai de verdade: faça com a loja avisada, rolo novo e **sem pedido na fila**.

## Rodar
```bash
cd mesalvai-printer
# 1. impressora de rede (IP do Procurar impressoras)       2. impressora do sistema (nome do driver)
go run ./cmd/mesalvai-bench --impressora "tcp://192.168.0.50" --largura 58 --rodadas 3
go run ./cmd/mesalvai-bench --impressora "Elgin i9" --largura 80 --rodadas 3 --nv
```
- `--largura 48|58|80`: papel do rolo. 48 e 58 mm = 384 pontos; 80 mm = 576 pontos. Errar a largura corta ou encolhe o desenho.
- Sem `--auto` o programa pede Enter quando a palavra PRONTO termina de sair: o tempo total é o do cronômetro de quem está ao lado (o que importa; o "envio" só mede o computador mandando).
- `--auto`: não pergunta nada, mede só o envio (o tempo de saída fica de fora). Serve de conferência rápida.
- `--nv`: antes de A/B/C, grava na **flash** da impressora um teste de `FS q` e imprime 2 quadrados. Se a pessoa responder `s` (saíram 2 quadrados iguais, sem letras estranhas) grava as imagens da variante D e ela entra na medição. Responda `n` se sair lixo; D não roda. Com `--auto`, `--nv` só roda D se também vier `--nv-ok` (você já sabe que o modelo aceita).
- Resultado: tabela no terminal e `bench-impressao.json` (`--saida` muda o arquivo).

## Como ler
- Compare o **total** (segundos até acabar de sair) de A, B, C e D. Se D for bem menor que B, o "Acelerar impressão" vale a pena nesse modelo. Se D ≈ B, a memória não ajuda (o gargalo é a térmica, não o envio): não ligue.
- Anote: modelo da impressora, largura, USB/rede/spooler, e os 4 totais.

## Cuidados
- `--nv` grava na flash: rode uma vez por impressora, não em laço.
- Impressora sem suporte pode imprimir os bytes como lixo: é o teste que mostra isso (e o botão "Acelerar impressão" do programa pergunta a mesma coisa antes de ligar).

# Esqueleto do repositório `flagforge`

- **Card:** — (infra do fluxo; antecede os cards E1)
- **Data:** 2026-12-12
- **Branch:** `main` (esqueleto inicial)
- **PR:** — (push direto na main, sem PR)
- **Autor:** Wesley Campana

## Contexto

O board do Taskosaur já tinha os 28 cards do `flagforge` (fases E1–E5), mas o projeto
não tinha repositório: `gh repo view Cyber-Quest/flagforge` devolvia "Could not resolve
to a Repository", nada em `projects/` e nenhum repo `*flag*` na conta. Sem repo, `fluxo
iniciar` não cria branch e `fluxo pr` não tem destino.

O mesmo caminho já tinha sido aberto para o `copilot-kb`: criar o repo e subir o
esqueleto na `main` **sem PR**, validando o caminho Git antes de abrir o primeiro card.

## Decisão

Criar `Cyber-Quest/flagforge` (privado) com um esqueleto mínimo, executável e verde:

- `cmd/server`: servidor HTTP com `GET /healthz`, para o CI ter o que buildar.
- `internal/engine`: a fronteira do domínio — `engine.Context` e `engine.Decide`.
  O corpo de `Decide` é proposital e obviamente provisório: a semântica é o
  objeto dos cards FLAG-2..FLAG-4, não do esqueleto.
- `internal/engine/engine_test.go`: um único teste de determinismo, que é a
  propriedade que o épico FLAG-1 promete provar.
- CI mínimo (`.github/workflows/ci.yml`): `go vet`, `go build`, `go test -race`.

Alternativa descartada: subir só o `go.mod` e deixar o CI vermelho até o primeiro
card. Um CI que nasce verde é o que permite o teste vermelho do card ser significativo.

## Diagrama

```mermaid
flowchart LR
  A[Taskosaur: 28 cards FLAG-*] --> B[Repo Cyber-Quest/flagforge]
  B --> C[main: esqueleto + CI verde]
  C --> D[feat/FLAG-N da main]
  D --> E[teste vermelho -> código verde]
  E --> F[PR por card]
  F --> G[In Review -> Done]
```

## Mudanças

- `go.mod`: módulo `github.com/Cyber-Quest/flagforge`.
- `cmd/server/main.go`: servidor com `/healthz`.
- `internal/engine/engine.go`: `Context` e `Decide` (provisório por design).
- `internal/engine/engine_test.go`: teste de determinismo.
- `.github/workflows/ci.yml`: vet + build + test -race.
- `docs/updates/`: índice, template e esta doc.

## Trade-offs

- `Decide` sempre devolve `false` — de propósito. Qualquer semântica aqui seria
  decisão implícita, que é exatamente o que o FLAG-2 proíbe.
- Sem `store` ainda: a persistência só entra no FLAG-13 (E3.1).
- O `-race` no CI assume Linux; o índice de benchmark do FLAG-5 é sensível a
  plataforma e precisa registrar a máquina.

## Evidências

- `gh repo view Cyber-Quest/flagforge` → repositório privado criado.
- `go vet ./... && go build ./... && go test -race ./...` → verde local e no CI.

## Próximos passos

- FLAG-1 (épico E1): pendente de critério de aceite no card antes de iniciar.
- FLAG-2 (E1.1): tabela de casos de borda + testes de tabela.

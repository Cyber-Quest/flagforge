# flagforge

Feature flags com semântica de avaliação explícita: cada decisão de borda é um teste,
não uma suposição.

## Estado

Esqueleto. O avaliador (`internal/engine`) ainda não tem contrato fechado — os cards da
fase E1 (avaliação confiável) definem a semântica antes de qualquer código de produção.

## Uso

```bash
go test ./...
go run ./cmd/server       # GET /healthz em :8080 (ou $PORT)
```

## Estrutura

```
cmd/server/          # ponto de entrada HTTP
internal/engine/     # avaliador de flags (domínio)
.github/workflows/   # CI mínimo: vet, build, test -race
docs/updates/        # uma doc por atualização, com diagrama Mermaid
```

## Fluxo de trabalho

Branch por card (`feat/<CARD>-slug`), teste antes do código, doc em `docs/updates/`,
PR por card. Ver `docs/updates/README.md`.



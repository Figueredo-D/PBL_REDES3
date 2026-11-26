# Guia Completo da Blockchain do VaiJunto — Elementos, Gerenciamento no Código, Garantias e Limites

> **Modelo Adotado:** Blockchain Permissionada de Consórcio com Consenso **PBFT Simplificado** ($N = 4,\; f = 1,\; Q = 3$)  
> **Criptografia:** Ed25519 (assinaturas digitais) + SHA-256 (encadeamento e integridade) — 100% Go 1.22 `stdlib`  
> **Documentos Relacionados:** [Especificação Técnica e Structs](./arquitetura-blockchain.md) | [Contrato da API REST Interna (2PC)](./api-rest-consorcio.md)

---

## Sumário

1. [Visão Geral da Blockchain no Consórcio VaiJunto](#1-visão-geral-da-blockchain-no-consórcio-vaijunto)
2. [Anatomia da Blockchain: Todos os Elementos do Sistema](#2-anatomia-da-blockchain-todos-os-elementos-do-sistema)
3. [Onde Criamos e Gerenciamos Cada Pilar no Código](#3-onde-criamos-e-gerenciamos-cada-pilar-no-código)
   - [3.1. Carteiras (`Wallet`)](#31-onde-criamos-e-gerenciamos-as-carteiras-wallet)
   - [3.2. Chaves (Públicas, Privadas e Validadores)](#32-onde-criamos-e-gerenciamos-as-chaves-públicas-privadas-e-validadores)
   - [3.3. Transações (`Transaction`)](#33-onde-criamos-e-gerenciamos-as-transações-transaction)
   - [3.4. Histórico (Cadeia de Blocos, Estado Derivado, Auditoria e Auto-Cura)](#34-onde-criamos-e-gerenciamos-o-histórico-blocos-estado-auditoria-e-auto-cura)
4. [Fluxo Dinâmico de Funcionamento (Diagramas)](#4-fluxo-dinâmico-de-funcionamento-diagramas)
5. [Por que Escolhemos Este Modelo para o Projeto?](#5-por-que-escolhemos-este-modelo-para-o-projeto)
6. [Critérios de Garantia (Propriedades Formais e Invariantes)](#6-critérios-de-garantia-propriedades-formais-e-invariantes)
7. [Quando a Blockchain Funciona vs. Quando Ela NÃO Funciona](#7-quando-a-blockchain-funciona-vs-quando-ela-não-funciona)
8. [Limitações Conhecidas e Decisões de Escopo](#8-limitações-conhecidas-e-decisões-de-escopo)
9. [Matriz de Verificação Prática (Testes e Auditoria)](#9-matriz-de-verificação-prática-testes-e-auditoria)

---

## 1. Visão Geral da Blockchain no Consórcio VaiJunto

O **VaiJunto** é um consórcio descentralizado de caronas compartilhadas formado por **quatro empresas independentes** (`SERVER_A`, `SERVER_B`, `SERVER_C` e `SERVER_D`). Cada empresa mantém seu catálogo local de caronas e atende seus clientes via TCP, mas **não existe servidor central nem banco de dados compartilhado** para gerir créditos, pagamentos ou reputação.

Para garantir que viagens combinadas entre empresas tenham **pagamento atômico**, **regras automáticas de cancelamento/no-show** e **reputação portável e imutável**, acoplamos ao consórcio uma **blockchain permissionada de consórcio**.

```mermaid
flowchart TB
    subgraph Clientes["Clientes com Carteira Ed25519 Local"]
        P["Passageiro<br/>(data/wallets/*.json)<br/>Chave Pública = Identidade Global"]
        M["Motorista<br/>(data/wallets/*.json)<br/>Chave Pública = Identidade Global"]
        AUD["Auditor Independente<br/>(cmd/auditor)"]
    end

    subgraph Consorcio["Consórcio VaiJunto — Rede Permissionada PBFT (N=4, f=1, Quórum >= 3/4)"]
        SA["SERVER_A<br/>TCP :8080 | HTTP :9080<br/>blockchain.json + estado.json"]
        SB["SERVER_B<br/>TCP :8081 | HTTP :9081<br/>blockchain.json + estado.json"]
        SC["SERVER_C<br/>TCP :8082 | HTTP :9082<br/>blockchain.json + estado.json"]
        SD["SERVER_D<br/>TCP :8083 | HTTP :9083<br/>blockchain.json + estado.json"]

        SA <-->|"/p2p/* (PBFT) e /internal/* (2PC)"| SB
        SA <-->|"/p2p/* (PBFT) e /internal/* (2PC)"| SC
        SA <-->|"/p2p/* (PBFT) e /internal/* (2PC)"| SD
        SB <-->|"/p2p/* (PBFT) e /internal/* (2PC)"| SC
        SB <-->|"/p2p/* (PBFT) e /internal/* (2PC)"| SD
        SC <-->|"/p2p/* (PBFT) e /internal/* (2PC)"| SD
    end

    P -->|"TCP + Assinatura Ed25519"| SA
    M -->|"TCP + Assinatura Ed25519"| SB
    AUD -.->|"GET /p2p/status e /p2p/chain<br/>(Validação criptográfica independente)"| SC
    AUD -.->|"Validação cruzada"| SD
```

| Camada | O que Gerencia | Protocolo / Garantia | Persistência |
| :--- | :--- | :--- | :--- |
| **Operacional (Caronas e Assentos)** | Oferta de caronas, busca em grafo (BFS) e reserva atômica de vagas entre empresas | **2PC + Relógio de Lamport** (`/internal/*`) | `data/SERVER_X/estado.json` + `txlog.json` |
| **Livro-Razão (Blockchain)** | Créditos (`MINT`/`BURN`), bloqueio em `Escrow`, pagamentos atômicos (*split*), cancelamentos, *no-show* e reputação | **PBFT Simplificado** (`/p2p/*`) + **Ed25519** + **SHA-256** | `data/SERVER_X/blockchain.json` |

---

## 2. Anatomia da Blockchain: Todos os Elementos do Sistema

A nossa blockchain não é um bloco monolítico: ela é composta por **12 elementos bem definidos** que colaboram desde a criação da identidade do usuário até a auditoria independente dos blocos em disco.

```mermaid
flowchart LR
    E1["1. Carteira<br/>(Wallet)"] --> E2["2. Chaves Ed25519<br/>(Pub / Priv)"]
    E2 --> E3["3. Serialização Canônica<br/>+ SHA-256"]
    E3 --> E4["4. Transação Assinada<br/>(7 TxTypes + 5. Nonce)"]
    E4 --> E5["6. Bloco Candidato<br/>(7. Gênese -> Altura N)"]
    E5 --> E6["11. Motor PBFT<br/>(Propose / Prepare / Commit)"]
    E6 --> E7["8. Certificado Quórum<br/>(>= 3 CommitVotes)"]
    E7 --> E8["9. Cadeia Encadeada<br/>(blockchain.json)"]
    E8 --> E9["10. Estado Derivado<br/>(LedgerState)"]
    E8 -.-> E10["12. SyncAndHeal (5s)<br/>+ Auditor Independente"]
```

### Catálogo Completo dos 12 Elementos

| # | Elemento | O que É e Qual o Seu Papel | Onde Vive no Código |
| :---: | :--- | :--- | :--- |
| **1** | **Carteira (`Wallet`)** | Estrutura que agrupa rótulo (`ID`), papel (`VALIDATOR`, `PASSENGER`, `DRIVER`) e o par de chaves Ed25519. Funciona como a conta global e portável do participante em todo o consórcio. | `internal/crypto/keys.go` |
| **2** | **Chaves Ed25519 e `CONSORTIUM_SEED`** | **Chave pública** (32 bytes / 64 hex) = endereço global do usuário/empresa; **chave privada** (64 bytes / 128 hex) = prova criptográfica para assinar requisições, transações e votos. A `CONSORTIUM_SEED` deriva deterministicamente as identidades dos 4 validadores. | `internal/crypto/keys.go`, `cmd/server/main.go` |
| **3** | **Serialização Canônica + SHA-256** | `CanonicalSerialize` ordena recursivamente chaves JSON e remove espaços extras antes de aplicar `HashSHA256`, garantindo que todos os 4 nós produzam exatamente o mesmo hash para os mesmos dados. | `internal/crypto/keys.go` |
| **4** | **Transação (`Transaction`) e 7 Payloads** | Unidade atômica assinada que altera o ledger (`ID`, `Type`, `FromPubKey`, `Nonce`, `TimestampUnix`, `Payload`, `Signature`). Suporta 7 tipos: `MINT`, `BURN`, `RESERVE_ESCROW`, `COMPLETE_TRIP`, `CANCEL_TRIP`, `NO_SHOW` e `REPUTATION`. | `internal/blockchain/types.go` |
| **5** | **Nonce Monotônico (Dupla Barreira)** | Contador sequencial por conta. Validado na borda TCP (`req.Nonce > lastNonce`) contra *replay attacks* e na máquina de estados (`tx.Nonce == state.Nonces[from] + 1`) contra gasto duplo e reordenação. | `internal/server/auth.go`, `internal/blockchain/state.go` |
| **6** | **Bloco (`Block`) e Cabeçalho Canônico** | Contêiner imutável com `Height`, `View`, `TimestampUnix`, `PrevHash`, `TxRootHash`, `ProposerID`, `Transactions`, `Hash` (SHA-256 do cabeçalho) e `CommitVotes`. | `internal/blockchain/types.go` |
| **7** | **Bloco Gênese Determinístico (`Height = 0`)** | Raiz fixa idêntica em todos os nós (`PrevHash = 64 zeros`, `TimestampUnix = 1700000000`, `ProposerID = "GENESIS"`). Garante que toda a rede parte do mesmo ponto. | `internal/blockchain/chain.go`, `rules.go` |
| **8** | **Votos PBFT (`Vote`) e Certificado `CommitVotes`** | Assinaturas Ed25519 emitidas pelos validadores nas fases `PREPARE` e `COMMIT`. Todo bloco finalizado carrega $\ge 3$ `CommitVotes` de validadores distintos e autorizados, provando consenso. | `internal/blockchain/types.go`, `chain.go` |
| **9** | **Cadeia Encadeada (`Blockchain`) e `blockchain.json`** | Lista ordenada de blocos encadeados por `PrevHash`, protegida por `sync.RWMutex` e persistida atomicamente em disco (`.tmp` + `os.Rename`) em `data/SERVER_X/blockchain.json`. | `internal/blockchain/chain.go` |
| **10** | **Máquina de Estados (`LedgerState`)** | Estado derivado 100% por *replay* determinístico dos blocos: `Balances` (`int64` em centavos), `Nonces`, `Escrows` (`LOCKED`/`COMPLETED`/`CANCELLED`/`NO_SHOW`), `Reputations` (*append-only*), `SubmittedReps`, `Validators`, `TotalMinted` e `TotalBurned`. | `internal/blockchain/state.go`, `rules.go` |
| **11** | **Motor de Consenso PBFT (`PBFTNode`)** | Coordena eleição determinística de líder (`(height + view) % 4`), 3 fases (`PROPOSE`/`PREPARE`/`COMMIT`), quórum $\ge 3/4$, *view-change* automático (`view++`) e endpoints `/p2p/*`. | `internal/consensus/pbft.go`, `p2p_client.go` |
| **12** | **Anti-Entropia (`SyncAndHeal`) e Auditoria** | Rotina periódica (5s) que verifica integridade do disco, detecta adulterações/atrasos e substitui a cadeia pela canônica da supermaioria; somada ao binário `cmd/auditor` e handlers `AUDIT_*`. | `internal/consensus/sync.go`, `internal/server/recovery.go`, `cmd/auditor/main.go` |

---

## 3. Onde Criamos e Gerenciamos Cada Pilar no Código

Esta seção mapeia **exatamente em quais arquivos e funções** cada um dos quatro pilares da blockchain (Carteiras, Chaves, Transações e Histórico) nasce, é validado, armazenado e consultado.

### 3.1. Onde Criamos e Gerenciamos as Carteiras (`Wallet`)

As carteiras têm dois ciclos de vida distintos: **usuários finais** (passageiros e motoristas, com arquivo local em disco) e **empresas validadoras** (derivadas no boot do servidor e mantidas apenas na memória do servidor).

| Operação | Onde Acontece (Arquivo e Função) | Como Funciona |
| :--- | :--- | :--- |
| **Definição da estrutura `Wallet`** | `internal/crypto/keys.go` (`type Wallet struct`) | Armazena `id`, `role` (`VALIDATOR` / `PASSENGER` / `DRIVER`), `public_key` e `private_key`. |
| **Criação / Carga da carteira do Motorista** | `cmd/driver-client/main.go` (L230–235 → `crypto.LoadOrCreateWallet`) | Carrega ou cria automaticamente `data/wallets/<nome>.json` com papel `RoleDriver`. |
| **Criação / Carga da carteira do Passageiro** | `cmd/passenger-client/main.go` (L229–234 → `crypto.LoadOrCreateWallet`) | Carrega ou cria automaticamente `data/wallets/<nome>.json` com papel `RolePassenger`. |
| **Criação da carteira do Servidor Validador** | `cmd/server/main.go` (L195–211 → `crypto.GenerateDeterministicWallet`) | Deriva a carteira da empresa (`SERVER_A..D`) com papel `RoleValidator` e injeta no servidor via `srv.SetValidatorWallet(localWallet)` (L231). **Nunca é exposta aos clientes.** |
| **Persistência segura em disco** | `internal/crypto/keys.go` (`SaveWallet` e `LoadWallet`) | Valida integridade do par de chaves (`validateWalletKeys`) e grava atomicamente (`.tmp` + `os.Rename`) com permissão restrita `0600`. |

---

### 3.2. Onde Criamos e Gerenciamos as Chaves (Públicas, Privadas e Validadores)

| Operação | Onde Acontece (Arquivo e Função) | Como Funciona |
| :--- | :--- | :--- |
| **Geração aleatória de chaves (Usuários)** | `internal/crypto/keys.go` → `GenerateWallet` | Usa `ed25519.GenerateKey(rand.Reader)` da biblioteca padrão do Go e codifica em hexadecimal (`PublicKey` = 64 hex; `PrivateKey` = 128 hex). |
| **Derivação determinística (Validadores)** | `internal/crypto/keys.go` → `GenerateDeterministicWallet`<br/>chamado em `cmd/server/main.go` (L195–207) | Calcula `SHA-256(CONSORTIUM_SEED + ":" + nodeID)` e gera o par com `ed25519.NewKeyFromSeed`, permitindo que `SERVER_A..D` conheçam mutuamente suas chaves públicas em 4 máquinas distintas sem cópia manual. |
| **Assinatura e verificação criptográfica** | `internal/crypto/keys.go` → `SignPayload`, `VerifySignature`, `ValidatePublicKeyHex`, `validateWalletKeys` | Verifica comprimento exato das chaves/assinaturas, confere se a chave pública corresponde à privada e executa `ed25519.Sign` / `ed25519.Verify`. |
| **Assinatura de requisições TCP** | `internal/protocol/messages.go` (`SignRequest`, `VerifyRequestSignature`)<br/>usado em `Client.Send` nos clientes | Assina o envelope TCP (`action`, `data`, `sender_pub_key`, `nonce`, `timestamp`) com a chave privada da carteira do usuário. |
| **Gerenciamento da lista de chaves validadoras autorizadas** | 1. `cmd/server/main.go` (`validatorsPubMap` → `srv.RegisterValidator`)<br/>2. `internal/server/auth.go` (`RequestValidator.authorizedValidators`)<br/>3. `internal/blockchain/state.go` (`LedgerState.Validators`)<br/>4. `internal/consensus/pbft.go` (`PBFTNode.validators`)<br/>5. `cmd/auditor/main.go` (L36–41) | Mantém o mapa `pubKeyHex -> validatorID`. É esse mapa que autoriza `TX_MINT` e valida os votos `PREPARE` / `COMMIT` no PBFT e na auditoria externa. |

---

### 3.3. Onde Criamos e Gerenciamos as Transações (`Transaction`)

Uma transação percorre **5 estágios** bem definidos no código — da criação/assinatura até a efetivação definitiva no estado:

```mermaid
flowchart LR
    T1["1. Criação e Assinatura<br/>NewSignedTransaction<br/>(Clientes ou Server p/ MINT)"] --> T2["2. Validação na Borda TCP<br/>RequestValidator (auth.go)<br/>+ parseAndVerifySignedTx"]
    T2 --> T3["3. Submissão ao Consenso<br/>PBFTNode.SubmitTransaction<br/>(pbft.go)"]
    T3 --> T4["4. Votação PBFT (>= 3/4)<br/>Propose -> Prepare -> Commit<br/>(/p2p/propose e /p2p/vote)"]
    T4 --> T5["5. Aplicação Determinística<br/>LedgerState.ValidateAndApplyTx<br/>(state.go) + VerifyConservation"]
```

| Estágio | Onde Acontece (Arquivo e Função) | Detalhes |
| :--- | :--- | :--- |
| **Construtor e assinatura da `Transaction`** | `internal/blockchain/types.go` → `NewSignedTransaction`, `CanonicalBytes`, `ComputeID`, `VerifySignature` | Canonicaliza o `Payload`, calcula o `ID` (SHA-256) e assina os bytes canônicos com Ed25519. |
| **Criação nos clientes (Passageiro)** | `cmd/passenger-client/main.go` | Cria e assina localmente: `TxReserveEscrow` (L447), `TxCancelTrip` (L512), `TxCompleteTrip` (L553), `TxReputation` (L653) e `TxNoShow` (L693). |
| **Criação nos clientes (Motorista)** | `cmd/driver-client/main.go` | Cria e assina localmente: `TxCancelTrip` (L474), `TxBurn` (L544) e `TxNoShow` (L578). |
| **Criação no servidor (Emissão `TX_MINT`)** | `internal/server/ledger_handlers.go` → `handleRequestDeposit` (L99) e `handleMintCredits` (L153) | O cliente envia `REQUEST_DEPOSIT` assinado; o servidor valida e assina `TxMint` com sua chave validadora `s.wallet`. |
| **Recepção e validação de entrada** | `internal/server/auth.go` (`ValidateAndAccept`)<br/>`internal/server/ledger_handlers.go` (`parseAndVerifySignedTx`)<br/>`internal/server/listener.go` (`handleBook`, `handleCancelBooking`) | Rejeita requisições sem assinatura, com 1 byte adulterado, *replay* de nonce, *impersonation* ou `MINT` não autorizado antes de chegar ao PBFT. |
| **Orquestração e consenso** | `internal/consensus/pbft.go` → `SubmitTransaction`, `proposeAsLeader`, `HandlePropose`, `HandleVote` | Encaminha ao líder (`/p2p/tx`), monta bloco candidato e coordena as 3 fases até obter $\ge 3$ votos `COMMIT`. |
| **Regras de negócio e transição de estado** | `internal/blockchain/state.go` → `ValidateAndApplyTx` (`applyMint`, `applyBurn`, `applyReserveEscrow`, `applyCompleteTrip`, `applyCancelTrip`, `applyNoShow`, `applyReputation`) + `internal/blockchain/rules.go` | Executa as regras determinísticas (sem `time.Now()`), atualiza `Nonces`, e valida a conservação de valor (`VerifyConservation`) após **cada** transação. |

#### Resumo dos 7 Tipos de Transação (`TxType`)

| Tipo (`TxType`) | Quem Assina | Efeito Determinístico no `LedgerState` |
| :--- | :--- | :--- |
| `MINT` | **Apenas Validador Autorizado** (`SERVER_A..D`) | Credita `AmountCents` na conta alvo e incrementa `TotalMinted`. |
| `BURN` | Titular da conta | Exige `Balances[from] >= AmountCents`; debita do saldo e incrementa `TotalBurned`. |
| `RESERVE_ESCROW` | Passageiro titular | Verifica soma exata dos trechos (`sum == TotalCents`) e saldo livre; debita do passageiro e cria `EscrowRecord` em estado `LOCKED`. |
| `COMPLETE_TRIP` | Passageiro titular ou Validador | Em **uma única operação atômica** (*split*), marca escrow como `COMPLETED` e credita cada `seg.AmountCents` ao respectivo motorista. |
| `CANCEL_TRIP` | Passageiro titular ou Motorista do itinerário | Passageiro $\ge 2\text{h}$: 100% reembolso. Passageiro $< 2\text{h}$: 30% motoristas + 70% passageiro + `LATE_CANCEL`. Motorista: 100% passageiro + `DRIVER_CANCEL`. |
| `NO_SHOW` | Contraparte ou Validador | Passageiro ausente: 100% aos motoristas + `NO_SHOW_PASSENGER`. Motorista ausente: 100% ao passageiro + `NO_SHOW_DRIVER`. |
| `REPUTATION` | Participante real do `booking_id` | Registra `RATING` (1..5, apenas após `COMPLETED`) ou `COMPLAINT` (score 0) de forma *append-only*, bloqueando duplicatas. |

---

### 3.4. Onde Criamos e Gerenciamos o Histórico (Blocos, Estado, Auditoria e Auto-Cura)

O histórico imutável do consórcio é a cadeia de blocos certificada em `data/SERVER_X/blockchain.json`. O estado em memória (`LedgerState`) é **sempre reconstruído** a partir desse histórico.

| Operação sobre o Histórico | Onde Acontece (Arquivo e Função) | Como Funciona |
| :--- | :--- | :--- |
| **Criação do Bloco Gênese e carga inicial** | `internal/blockchain/chain.go` → `NewGenesisBlock`, `LoadOrCreateBlockchain`<br/>chamado em `cmd/server/main.go` (L240) | Se `blockchain.json` não existe, cria o Bloco #0 e salva; se existe, valida a cadeia inteira desde o Gênese. Se estiver adulterado, marca `corrupted = true` para acionar auto-cura. |
| **Criação e validação de blocos novos** | `internal/blockchain/chain.go` → `BuildCandidateBlock`, `ValidateCandidateBlock`, `VerifyCommitQuorum` | Monta bloco com `PrevHash`, `TxRootHash` e `Hash`, simula as txs em `state.Clone()` e exige $\ge 3$ votos `COMMIT` distintos para certificação. |
| **Gravação definitiva no histórico em disco** | `internal/blockchain/chain.go` → `AppendCommittedBlock` → `saveLocked()` | Anexa o bloco certificado à slice `bc.blocks`, atualiza `bc.state` e persiste em `data/SERVER_X/blockchain.json` de forma atômica (`.tmp` + `os.Rename`). |
| **Validação completa e replay do estado** | `internal/blockchain/chain.go` → `ValidateFullChain`<br/>`internal/blockchain/state.go` → `NewLedgerState`, `VerifyConservation` | Percorre do Bloco #0 até o topo conferindo `PrevHash`, `TxRootHash`, `Hash`, `CommitVotes`, assinaturas das txs e conservação exata de valor. |
| **Leitura de histórico, saldos e auditoria interna** | `internal/blockchain/chain.go` (`BlocksFrom`, `StateSnapshot`, `Tip`, `Height`)<br/>`internal/server/ledger_handlers.go` (`handleGetBalance`, `handleGetReputation`, `handleAuditItinerary`, `handleAuditAccount`, `handleAuditUser`) | Permite consultar saldo, escrow bloqueado, ficha de reputação e extrato completo filtrado por `booking_id` ou `pub_key` diretamente dos blocos confirmados. |
| **Exposição do histórico na rede P2P** | `internal/consensus/pbft.go` → `GET /p2p/status` e `GET /p2p/chain?from=<h>` | Expõe o topo da cadeia (`Height`, `TipHash`, `Corrupted`) e os blocos completos com seus `CommitVotes` para sincronização e auditoria externa. |
| **Auditoria independente (fora dos servidores)** | `cmd/auditor/main.go` | Conecta-se aos 4 nós via HTTP `/p2p/status` e `/p2p/chain`, executa `ValidateFullChain` independentemente e audita o estado global, itinerários (`-booking`), contas (`-account`) ou usuários (`-user`). |
| **Detecção de adulteração e auto-cura** | `internal/blockchain/chain.go` (`VerifyLocalIntegrity`, `ReplaceChain`)<br/>`internal/consensus/sync.go` (`SyncAndHeal`)<br/>`internal/server/recovery.go` (`StartRecovery` → `syncBlockchain` a cada `5s`) | Re-lê `blockchain.json` do disco, compara com a supermaioria via `/p2p/status`, baixa a cadeia canônica via `/p2p/chain?from=0`, valida tudo criptograficamente e substitui o disco atomicamente. |

---

## 4. Fluxo Dinâmico de Funcionamento (Diagramas)

### 4.1. Encadeamento Criptográfico dos Blocos

```mermaid
flowchart LR
    subgraph B0["Bloco #0 (Gênese Determinístico)"]
        B0H["Height: 0 | View: 0<br/>PrevHash: 0000...0000<br/>TxRootHash: SHA256([])<br/>Hash: H0"]
    end

    subgraph B1["Bloco #1 (Certificado)"]
        B1H["Height: 1 | Proposer: SERVER_B<br/>PrevHash: H0<br/>TxRootHash: SHA256(Txs #1)<br/>Hash: H1"]
        B1T["Transações Assinadas<br/>(ex.: TX_MINT)"]
        B1V["Certificado CommitVotes<br/>>= 3 Assinaturas Ed25519<br/>(SERVER_A, SERVER_B, SERVER_C)"]
        B1H --- B1T
        B1H --- B1V
    end

    subgraph B2["Bloco #2 (Certificado)"]
        B2H["Height: 2 | Proposer: SERVER_C<br/>PrevHash: H1<br/>TxRootHash: SHA256(Txs #2)<br/>Hash: H2"]
        B2T["Transações Assinadas<br/>(ex.: TX_RESERVE_ESCROW)"]
        B2V["Certificado CommitVotes<br/>>= 3 Assinaturas Ed25519<br/>(SERVER_A, SERVER_C, SERVER_D)"]
        B2H --- B2T
        B2H --- B2V
    end

    B0H -->|"Encadeamento SHA-256<br/>(PrevHash = H0)"| B1H
    B1H -->|"Encadeamento SHA-256<br/>(PrevHash = H1)"| B2H
```

> **Efeito Dominó:** Alterar **1 único byte** no Bloco #1 quebra a assinatura Ed25519 da transação, altera `TxRootHash`, altera `H1`, rompe o `PrevHash` do Bloco #2 e invalida os `CommitVotes` do Bloco #1 em diante.

### 4.2. Rodada de Consenso PBFT em 3 Fases (`PROPOSE` → `PREPARE` → `COMMIT`)

O líder da rodada é eleito deterministicamente por $\text{leaderIndex} = (\text{nextHeight} + \text{view}) \bmod 4$ sobre `["SERVER_A", "SERVER_B", "SERVER_C", "SERVER_D"]`. Se o líder cair ou exceder `roundTimeout` (`5s`), ocorre *view-change* automático (`view++`).

```mermaid
sequenceDiagram
    autonumber
    actor C as Cliente (Ed25519)
    participant SC as SERVER_C (Seguidor)
    participant SA as SERVER_A (Líder da View)
    participant SB as SERVER_B (Validador)
    participant SD as SERVER_D (Validador)

    C->>SC: Transação Assinada (ex.: RESERVE_ESCROW)
    Note over SC: Pré-valida assinatura, nonce e saldo.<br/>Calcula líder = (height + view) % 4 -> SERVER_A
    SC->>SA: POST /p2p/tx (Transaction)

    rect rgba(232, 244, 255, 0.89)
        Note over SA, SD: FASE 1: PROPOSE (Proposta de Bloco Candidato)
        Note over SA: BuildCandidateBlock + valida em clone do LedgerState
        SA->>SB: POST /p2p/propose (Block)
        SA->>SC: POST /p2p/propose (Block)
        SA->>SD: POST /p2p/propose (Block)
    end

    rect rgb(255, 247, 230)
        Note over SA, SD: FASE 2: PREPARE (Validação Independente e Votação)
        Note over SA, SD: Cada nó valida PrevHash, TxRootHash, Hash,<br/>assinaturas Ed25519 e regras de negócio.
        SA-->>SB: POST /p2p/vote (PREPARE assinado)
        SA-->>SC: POST /p2p/vote (PREPARE assinado)
        SA-->>SD: POST /p2p/vote (PREPARE assinado)
        SB-->>SA: POST /p2p/vote (PREPARE assinado)
        SC-->>SA: POST /p2p/vote (PREPARE assinado)
        SD-->>SA: POST /p2p/vote (PREPARE assinado)
        Note over SA, SD: Quórum PREPARE atingido (>= 3/4 votos distintos)!
    end

    rect rgb(232, 252, 238)
        Note over SA, SD: FASE 3: COMMIT (Certificação e Finalidade Determinística)
        SA-->>SB: POST /p2p/vote (COMMIT assinado)
        SA-->>SC: POST /p2p/vote (COMMIT assinado)
        SA-->>SD: POST /p2p/vote (COMMIT assinado)
        SB-->>SA: POST /p2p/vote (COMMIT assinado)
        SC-->>SA: POST /p2p/vote (COMMIT assinado)
        SD-->>SA: POST /p2p/vote (COMMIT assinado)
        Note over SA, SD: Quórum COMMIT atingido (>= 3/4)!<br/>Anexa CommitVotes, aplica LedgerState e grava blockchain.json (.tmp + rename)
    end

    SA-->>SC: 200 OK (Bloco Certificado com >= 3 CommitVotes)
    SC-->>C: Confirmação definitiva (Height + BlockHash)
```

### 4.3. Ciclo de Vida do Escrow e Integração Atômica com o 2PC

```mermaid
stateDiagram-v2
    [*] --> LOCKED : TX_RESERVE_ESCROW (debita saldo livre)

    LOCKED --> COMPLETED : TX_COMPLETE_TRIP (split atômico 100% aos motoristas)

    LOCKED --> CANCELLED : TX_CANCEL_TRIP Passageiro >= 2h (100% reembolso)
    LOCKED --> CANCELLED : TX_CANCEL_TRIP Passageiro < 2h (70/30 + LATE_CANCEL)
    LOCKED --> CANCELLED : TX_CANCEL_TRIP Motorista (100% reembolso + DRIVER_CANCEL)

    LOCKED --> NO_SHOW : TX_NO_SHOW Passageiro (100% motoristas + NO_SHOW_PASSENGER)
    LOCKED --> NO_SHOW : TX_NO_SHOW Motorista (100% passageiro + NO_SHOW_DRIVER)

    COMPLETED --> [*] : Permite RATING (1..5) e COMPLAINT
    CANCELLED --> [*] : Permite apenas COMPLAINT
    NO_SHOW --> [*] : Permite apenas COMPLAINT
```

Na reserva (`handleBook` em `internal/server/listener.go`), a atomicidade entre assentos e créditos segue a sequência estrita:
1. Pré-validação no ledger (assinatura, nonce e saldo livre) **antes** de tocar assentos.
2. **2PC Fase 1 (`PREPARE` com Precedência de Lamport):** trava vagas nas empresas dos trechos.
3. Checagem de não-preempção Lamport.
4. **Consenso PBFT (`TX_RESERVE_ESCROW`):** grava o escrow com quórum $\ge 3/4$. Se falhar (ex.: gasto duplo), dispara `2PC ABORT` devolvendo todas as vagas.
5. **2PC Fase 2 (`COMMIT`):** somente após o bloco certificado, grava `DecisionCommit` em `txlog.json` e efetiva os assentos.

---

## 5. Por que Escolhemos Este Modelo para o Projeto?

As quatro empresas do VaiJunto precisam **cooperar operacionalmente** (vender trechos combinados e dividir pagamentos), mas **não confiam cegamente umas nas outras** (uma empresa poderia editar saldos locais ou apagar avaliações negativas de seus motoristas).

| Critério | Banco Centralizado | Blockchain Pública (PoW — ex.: Bitcoin) | Consenso *Crash-Fault* (Raft / Paxos) | Proof-of-Authority (PoA simples) | **Nossa Escolha: Consórcio Permissionado + PBFT ($N=4$)** |
| :--- | :---: | :---: | :---: | :---: | :---: |
| **Sem Ponto Único de Confiança** | Não | Sim | Parcial (confia nos nós) | Parcial (1 assinante/bloco) | **Sim (quórum $\ge 3/4$)** |
| **Resistência a Nó Malicioso / Adulteração (Bizantino)** | Não | Sim ($<51\%$ poder) | **Não** (só tolera queda) | Fraca (líder malicioso forja bloco) | **Sim (até $f=1$ nó bizantino)** |
| **Finalidade Imediata (Zero *Forks*)** | Sim | **Não** (probabilística) | Sim | Depende da variante | **Sim (determinística no Commit)** |
| **Latência Compatível com Reserva em Tempo Real** | Alta (ms) | **Muito Baixa** (segundos/min) | Alta (ms) | Alta (ms) | **Alta (ms em rede local)** |
| **Custo Computacional / Energético** | Baixo | **Altíssimo** (mineração) | Baixo | Baixo | **Baixo (apenas hashes + Ed25519)** |
| **Controle de Emissão (`TX_MINT`) e Governança** | Total | Difícil (rede aberta) | Total | Total | **Total (apenas validadores autorizados)** |

### Cinco Razões Decisivas

1. **Blockchain em vez de Banco Centralizado:** elimina ponto único de falha/confiança; nenhuma empresa consegue alterar saldos ou apagar histórico sem 3 assinaturas Ed25519.
2. **Permissionada de Consórcio em vez de Pública:** identidades das 4 empresas são conhecidas, sem taxas voláteis (*gas*), sem mineração e com controle estrito sobre `TX_MINT`.
3. **PBFT em vez de Proof-of-Work (PoW):** o escrow está acoplado ao 2PC de assentos em tempo real — precisamos de **finalidade imediata e determinística** (zero *forks* temporários) e latência em milissegundos.
4. **PBFT em vez de Raft/Paxos:** Raft tolera apenas quedas (*crash-stop*); PBFT tolera também **falhas bizantinas** (adulteração manual de `blockchain.json` ou propostas forjadas).
5. **Exatamente $N = 4$ Validadores:** pelo teorema de consenso bizantino (Lamport–Shostak–Pease):
   $$N \ge 3f + 1$$
   Com $N = 3$, temos $f = 0$ (não tolera 1 nó bizantino). **$N = 4$ é o menor tamanho que tolera $f = 1$ falha bizantina**, com quórum $Q = 2f + 1 = 3$ votos ($\ge \frac{2}{3}$).

---

## 6. Critérios de Garantia (Propriedades Formais e Invariantes)

Estes são os **8 critérios objetivos** que comprovam que a blockchain está funcionando corretamente:

1. **Segurança (*Safety*) e Zero *Forks*:** para qualquer dois quóruns $Q_1, Q_2$ de tamanho 3 em $N = 4$, a interseção é:
   $$|Q_1 \cap Q_2| \ge Q_1 + Q_2 - N = 3 + 3 - 4 = 2 \text{ validadores}$$
   Sob $f \le 1$, pelo menos **1 validador honesto** está em ambos os quóruns e nunca assina dois blocos conflitantes na mesma altura/view (`sentPrepare` / `sentCommit`).
2. **Vivacidade (*Liveness*) com 1 Nó Offline:** mesmo que 1 seguidor ou o próprio líder caia, os 3 nós ativos formam quórum `3/4` e o *view-change* (`view++`) rotaciona o líder automaticamente.
3. **Imutabilidade e Auto-Cura contra Adulteração (3 Linhas de Defesa):**

```mermaid
flowchart TD
    A["Empresa X edita data/SERVER_X/blockchain.json<br/>(ex.: altera saldo de R$ 50 para R$ 999 ou apaga avaliação)"] --> B

    B["Linha de Defesa 1: Verificação Local<br/>LoadOrCreateBlockchain / VerifyLocalIntegrity"]
    B -->|"Recalcula hashes, assinaturas e >= 3 CommitVotes"| C{"Cadeia local válida?"}
    C -->|"NÃO (ErrChainCorrupted)"| D["Marca nó como corrupted = true<br/>Bloqueia validação local de novas txs"]

    A -.->|"Mesmo se X tentar propagar<br/>bloco adulterado na rede"| E["Linha de Defesa 2: Rejeição pela Supermaioria<br/>HandlePropose / HandleVote nos 3 nós honestos"]
    E -->|"PrevHash diverge ou CommitVotes inválidos"| F["Peers honestos retornam HTTP 409<br/>e continuam finalizando blocos com quórum 3/4"]

    D --> G["Linha de Defesa 3: Auto-Cura Automática<br/>SyncAndHeal (a cada 5s via recovery.go)"]
    F --> G
    G --> H["Consulta GET /p2p/status nos peers<br/>e identifica maioria concordante em (Height, TipHash)"]
    H --> I["Baixa cadeia completa via GET /p2p/chain?from=0"]
    I --> J["ValidateFullChain desde o Bloco #0<br/>(Hashes + Assinaturas + >= 3 CommitVotes + Conservação)"]
    J -->|"Cadeia 100% válida"| K["Substitui blockchain.json atomicamente (.tmp + os.Rename)<br/>e reconstrói LedgerState em memória"]
```

4. **Autenticidade, Integridade e Não-Repúdio:** validação Ed25519 dupla (`RequestValidator` na borda + `Transaction.VerifySignature()` no ledger). 1 byte adulterado invalida a assinatura; `Token != SenderPubKey` retorna `IMPERSONATION_DETECTED`; `MINT` por conta comum retorna `UNAUTHORIZED_VALIDATOR`.
5. **Impossibilidade de Gasto Duplo e Anti-Replay:** dupla barreira de `Nonce` (`auth.go` + `state.go`) combinada com a ordem total única do PBFT.
6. **Conservação Exata de Valor (Invariante Contábil):** valores inteiros `int64` em centavos e checagem obrigatória após cada transação via `VerifyConservation()`:
   $$\sum \text{MINT} - \sum \text{BURN} = \sum_{u} \text{Balances}[u] + \sum_{e \in \text{LOCKED}} e.\text{TotalCents}$$
   No cancelamento tardio (30%/70%), `refund = TotalCents - totalRetained` garante zero perda de centavos por divisão inteira.
7. **Reputação Imutável (*Append-Only*) e Portável:** vinculada à `TargetPubKey` (nunca à empresa), sem comandos de edição/exclusão, exigindo participação real no `booking_id` e bloqueando duplicatas em `SubmittedReps`.
8. **Auditabilidade Independente (*Trustless*):** `cmd/auditor` baixa `/p2p/chain?from=0` e revalida hashes, quórum $\ge 3/4$ e conservação sem confiar em nenhuma empresa isolada.

---

## 7. Quando a Blockchain Funciona vs. Quando Ela NÃO Funciona

Para $N = 4,\; f = 1,\; Q = 3$, o comportamento do sistema divide-se em **três zonas matemáticas exatas**:

```mermaid
flowchart LR
    subgraph Z1["ZONA 1: Operacional Plena (0 ou 1 nó falho/malicioso)"]
        direction TB
        S1["4/4 ou 3/4 nós honestos online<br/>Quórum >= 3/4 ATINGIDO"]
        G1["Safety: GARANTIDA (zero forks)<br/>Liveness: GARANTIDA (blocos finalizados)<br/>Auto-cura: ATIVA ao retorno/detecção"]
        S1 --> G1
    end

    subgraph Z2["ZONA 2: Parada Segura — Fail-Safe (2 nós offline ou partição 2x2)"]
        direction TB
        S2["Apenas <= 2/4 nós alcançáveis<br/>Quórum >= 3/4 IMPOSSÍVEL"]
        G2["Safety: PRESERVADA (nenhum dado corrompido)<br/>Liveness: PAUSADA (escritas retornam timeout)<br/>Leituras/Auditoria: CONTINUAM nos nós ativos"]
        S2 --> G2
    end

    subgraph Z3["ZONA 3: Quebra de Premissa Bizantina (>= 2 nós maliciosos)"]
        direction TB
        S3["f >= 2 viola N >= 3f + 1<br/>(2 maliciosos bloqueiam; >= 3 forjam quórum)"]
        G3["Com 2 maliciosos: podem travar a rede (DoS)<br/>Com >= 3 maliciosos: podem assinar blocos arbitrários<br/>(mas ainda não forjam assinaturas de usuários)"]
        S3 --> G3
    end

    Z1 -->|"Cai o 2º nó"| Z2
    Z2 -->|"2+ nós agem em conluio"| Z3
```

### 7.1. Cenários em que FUNCIONA (Garantias 100% Preservadas)

| Cenário | Comportamento do Sistema | Resultado |
| :--- | :--- | :--- |
| **Operação Normal (4/4 nós online)** | Líder propõe bloco, 4 nós votam `PREPARE`/`COMMIT`, bloco é finalizado em milissegundos e replicado em todos. | **Funciona plenamente** |
| **Queda de 1 nó seguidor (ex.: `SERVER_D`)** | Os 3 nós ativos formam quórum `3/4` e continuam finalizando blocos. No retorno, `SyncAndHeal` sincroniza desde o Bloco #0. | **Funciona plenamente** |
| **Queda do nó líder atual** | Timeout/erro dispara *view-change* (`view++`) e transfere a proposta ao próximo líder. | **Funciona plenamente** |
| **1 empresa adultera `blockchain.json` em disco** | `VerifyLocalIntegrity` detecta, peers rejeitam blocos adulterados (HTTP 409) e `SyncAndHeal` restaura a cadeia canônica. | **Funciona plenamente (auto-cura)** |
| **Ataques de cliente** (sem assinatura, 1 byte adulterado, *replay*, gasto duplo, *impersonation*, `MINT` não autorizado, avaliação falsa/duplicada) | Bloqueados em `auth.go`, `ledger_handlers.go` e `state.go`. | **Bloqueado com segurança** |
| **Queda de nó durante 2PC de assentos** | `recovery.go` reconcilia via `GET /internal/transactions/decision`; falha no PBFT dispara `2PC ABORT`. | **Atomicidade preservada** |

### 7.2. Cenários em que NÃO FUNCIONA (Limites do Modelo)

| Cenário de Falha | O que Acontece na Prática | Safety (Integridade) | Liveness (Progresso) | Como Recuperar |
| :--- | :--- | :---: | :---: | :--- |
| **2 ou mais nós offline ($\le 2/4$ ativos)** | Impossível atingir 3 votos `PREPARE`/`COMMIT`. Novas escritas falham com `timeout aguardando quórum PBFT (>= 3/4)`. | **Preservada** (zero corrupção / zero fork) | **Parada** | Religar pelo menos 1 nó para voltar a $\ge 3/4$. |
| **Partição de rede (*Split-Brain* 2 vs. 2)** | Nenhum lado atinge 3 votos. O sistema escolhe **Consistência em vez de Disponibilidade (CP no Teorema CAP)**. | **Preservada** (impede gasto duplo entre partições) | **Parada** nos dois lados | Restabelecer conectividade entre $\ge 3$ nós. |
| **Conluio de 2 validadores maliciosos ($f = 2$)** | Viola $N \ge 3f + 1$. Podem travar o consenso (DoS) ou emitir votos contraditórios. | **Comprometida em cenários adversariais** | **Bloqueada** | Governança do consórcio: substituir nós comprometidos. |
| **Conluio de 3 ou 4 validadores maliciosos ($\ge 3/4$)** | Possuem $\ge 3$ chaves validadoras para assinar `CommitVotes` arbitrários (ex.: `TX_MINT` indevido). *Ainda assim, não conseguem forjar assinaturas Ed25519 de usuários.* | **Quebrada** | Controlada pelos atacantes | Auditoria externa (`cmd/auditor`) expõe os assinantes responsáveis. |
| **Perda ou roubo da chave privada de um usuário (`data/wallets/`)** | Não há recuperação de senha; quem detém a chave privada assina transações válidas em nome da carteira. | Protocolo íntegro, conta comprometida | Normal | Proteção operacional da carteira (`0600` + backup seguro). |
| **Vazamento da `CONSORTIUM_SEED` compartilhada** | Em laboratório, derivaria as 4 chaves privadas dos validadores. | **Quebrada** | Normal | Em produção real, gerar cada chave em HSM/cofre isolado e trocar apenas chaves públicas. |

---

## 8. Limitações Conhecidas e Decisões de Escopo

1. **Complexidade $O(N^2)$ de mensagens:** excelente para consórcios de 4 a ~20 empresas, mas não escala para milhares de nós públicos.
2. **Conjunto estático de validadores ($N = 4$):** inclusão de uma 5ª empresa exige reconfiguração coordenada (sem governança dinâmica on-chain).
3. **1 transação por bloco no fluxo síncrono:** privilegia latência baixa e acoplamento direto ao 2PC, sem *mempool* com *batching* massivo.
4. **Histórico completo em JSON sem *Pruning*/Merkle SPV:** facilita auditoria humana e testes de adulteração em laboratório; `TxRootHash` é SHA-256 da lista ordenada de transações.
5. **Confiança no `TimestampUnix` assinado na origem:** garante determinismo absoluto sem relógios sincronizados; em produção, seria ideal validar contra mediana de timestamps dos validadores.
6. **HTTP interno sem TLS/mTLS:** Ed25519 garante integridade e autenticidade dos payloads/votos, mas o transporte em laboratório não usa mTLS para confidencialidade em trânsito.

---

## 9. Matriz de Verificação Prática (Testes e Auditoria)

| Garantia / Elemento | Implementação Principal | Comando de Verificação |
| :--- | :--- | :--- |
| **Carteiras, Chaves Ed25519 e Canonicalização** | `internal/crypto/keys.go` | `go test -v ./internal/crypto/...` |
| **Anti-replay, *impersonation* e restrição de `MINT`** | `internal/server/auth.go` | `go test -v ./internal/server -run TestAuth` |
| **Transações, Escrow, Regras de 2h, *No-Show*, Reputação e Conservação** | `internal/blockchain/state.go`, `chain.go` | `go test -v ./internal/blockchain/...` |
| **Consenso PBFT (4 nós, 1 nó offline + sync, adulteração + auto-cura)** | `internal/consensus/pbft.go`, `sync.go` | `go test -v ./internal/consensus/...` |
| **Integração E2E (2PC + Escrow + PBFT nos 4 servidores)** | `internal/server/listener.go`, `ledger_handlers.go` | `go test -v ./internal/server/...` |
| **Bateria completa da apresentação (26 verificações)** | `cmd/simulator/main.go` | `go run cmd/simulator/main.go` |
| **Auditoria criptográfica independente** | `cmd/auditor/main.go` | `go run cmd/auditor/main.go` |

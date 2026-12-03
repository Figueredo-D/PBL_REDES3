package cliui

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Figueredo-D/PBL_REDES/internal/blockchain"
	"github.com/Figueredo-D/PBL_REDES/internal/domain"
)

// RenderServerSelector exibe a tabela elegante de seleção de servidor do consórcio.
func RenderServerSelector(addrA, addrB, addrC, addrD string) {
	PrintSection("SELECIONE A EMPRESA DO CONSÓRCIO", Cyan)
	rows := [][]string{
		{BrightGrn + Bold + "[1]" + Reset, "Empresa A", "SERVER_A", Dim + addrA + Reset},
		{Blue + Bold + "[2]" + Reset, "Empresa B", "SERVER_B", Dim + addrB + Reset},
		{BrightYel + Bold + "[3]" + Reset, "Empresa C", "SERVER_C", Dim + addrC + Reset},
		{BrightCyn + Bold + "[4]" + Reset, "Empresa D", "SERVER_D", Dim + addrD + Reset},
		{White + Bold + "[5]" + Reset, "Servidor Remoto", "CUSTOM", Dim + "Informar IP:Porta (ex.: 172.16.201.XX:8080)" + Reset},
	}
	PrintTable(
		[]string{"Op.", "Empresa", "Validador", "Endereço"},
		rows,
		[]bool{false, false, false, false},
		Cyan,
	)
}

// RenderItineraries exibe a tabela resumo de itinerários e o detalhamento tabelado de cada opção.
func RenderItineraries(itins []domain.ItineraryResult) {
	PrintSection(fmt.Sprintf("ITINERÁRIOS ENCONTRADOS (%d)", len(itins)), Green)

	summaryRows := make([][]string, 0, len(itins))
	for i, it := range itins {
		route := "-"
		if len(it.Segments) > 0 {
			cities := make([]string, 0, len(it.Segments)+1)
			cities = append(cities, it.Segments[0].From)
			for _, seg := range it.Segments {
				cities = append(cities, seg.To)
			}
			route = strings.Join(cities, " → ")
		}
		conex := "Direto"
		if len(it.Segments) > 1 {
			conex = fmt.Sprintf("%d trechos", len(it.Segments))
		}
		summaryRows = append(summaryRows, []string{
			BrightGrn + Bold + fmt.Sprintf("[%d]", i+1) + Reset,
			Bold + White + route + Reset,
			conex,
			it.DepartureTime,
			fmt.Sprintf("%d", it.AvailableSeats),
			BrightGrn + Bold + FormatMoneyFloat(it.TotalPrice) + Reset,
		})
	}
	PrintTable(
		[]string{"#", "Rota", "Conexão", "Saída", "Vagas", "Total"},
		summaryRows,
		[]bool{false, false, false, false, true, true},
		Green,
	)

	// Detalhamento em tabela por opção (trechos, empresas, motoristas e reputação)
	for i, it := range itins {
		fmt.Printf("\n %s▸ Opção [%d]%s  %sTotal:%s %s  %s|%s  %sSaída:%s %s  %s|%s  %sVagas:%s %d\n",
			BrightCyn+Bold, i+1, Reset,
			Dim, Reset, BrightGrn+Bold+FormatMoneyFloat(it.TotalPrice)+Reset,
			Dim, Reset,
			Dim, Reset, it.DepartureTime,
			Dim, Reset,
			Dim, Reset, it.AvailableSeats)

		segRows := make([][]string, 0, len(it.Segments))
		for _, seg := range it.Segments {
			rep := it.DriverReputations[seg.DriverToken]
			alertas := Dim + "0 den. / 0 faltas" + Reset
			if rep.Complaints > 0 || rep.NoShows > 0 {
				alertas = fmt.Sprintf("%s%d den. / %d faltas%s", BrightRed, rep.Complaints, rep.NoShows, Reset)
			}
			segRows = append(segRows, []string{
				seg.From + " → " + seg.To,
				Cyan + seg.CompanyID + Reset,
				seg.DepartureTime,
				BrightGrn + FormatMoneyFloat(seg.Price) + Reset,
				Dim + ShortKey(seg.DriverToken) + Reset,
				FormatRating(rep.AverageRating, rep.TotalRatings),
				alertas,
			})
		}
		PrintTable(
			[]string{"Trecho", "Empresa", "Hora", "Preço", "Motorista", "Avaliação", "Ocorrências"},
			segRows,
			[]bool{false, false, false, true, false, false, false},
			Cyan,
		)
	}
}

// RenderAccountAudit exibe a auditoria completa de conta (card + tabela de extrato).
func RenderAccountAudit(rawJSON, pubKey string) {
	var data struct {
		BalanceCents   int64  `json:"balance_cents"`
		EscrowCents    int64  `json:"escrow_cents"`
		Nonce          uint64 `json:"nonce"`
		TotalMinted    int64  `json:"total_minted"`
		TotalBurned    int64  `json:"total_burned"`
		ChainHeight    uint64 `json:"chain_height"`
		ConservationOK bool   `json:"conservation_ok"`
		Transactions   []struct {
			BlockHeight uint64                 `json:"block_height"`
			BlockHash   string                 `json:"block_hash"`
			Tx          blockchain.Transaction `json:"tx"`
		} `json:"transactions"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &data); err != nil {
		PrintError("PARSE", "Não foi possível interpretar dados da auditoria de conta.")
		return
	}

	cons := BrightGrn + Bold + "✔ ÍNTEGRA" + Reset
	if !data.ConservationOK {
		cons = BrightRed + Bold + "✖ VIOLADA" + Reset
	}

	PrintKeyValueCard("AUDITORIA DE CONTA • BLOCKCHAIN", Green, [][2]string{
		{"Chave Pública", Cyan + pubKey + Reset},
		{"Saldo Disponível", BrightGrn + Bold + FormatMoneyCents(data.BalanceCents) + Reset + fmt.Sprintf(" %s(%d centavos)%s", Dim, data.BalanceCents, Reset)},
		{"Preso em Escrow", BrightCyn + FormatMoneyCents(data.EscrowCents) + Reset},
		{"Nonce Confirmado", fmt.Sprintf("%d", data.Nonce)},
		{"Altura da Cadeia", fmt.Sprintf("#%d", data.ChainHeight)},
		{"Conservação Global", cons},
	})

	if len(data.Transactions) == 0 {
		PrintInfo("Nenhuma transação registrada para esta carteira até o momento.")
		return
	}

	rows := make([][]string, 0, len(data.Transactions))
	for _, t := range data.Transactions {
		rows = append(rows, []string{
			fmt.Sprintf("#%d", t.BlockHeight),
			Bold + string(t.Tx.Type) + Reset,
			fmt.Sprintf("%d", t.Tx.Nonce),
			FormatUnix(t.Tx.TimestampUnix),
			Dim + ShortKey(t.Tx.ID) + Reset,
		})
	}
	fmt.Printf("\n %sExtrato On-Chain (%d transação(ões)):%s\n", Bold+White, len(data.Transactions), Reset)
	PrintTable(
		[]string{"Bloco", "Tipo", "Nonce", "Data/Hora", "Tx ID"},
		rows,
		[]bool{true, false, true, false, false},
		Green,
	)
}

// RenderItineraryAudit exibe o estado do Escrow, transações e reputações de um booking_id.
func RenderItineraryAudit(rawJSON string) {
	var data struct {
		BookingID      string                     `json:"booking_id"`
		Escrow         *blockchain.EscrowRecord   `json:"escrow"`
		ChainHeight    uint64                     `json:"chain_height"`
		ConservationOK bool                       `json:"conservation_ok"`
		Reputations    []blockchain.ReputationEntry `json:"reputations"`
		Transactions   []struct {
			BlockHeight uint64                 `json:"block_height"`
			BlockHash   string                 `json:"block_hash"`
			Tx          blockchain.Transaction `json:"tx"`
		} `json:"transactions"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &data); err != nil {
		PrintError("PARSE", "Não foi possível interpretar dados da auditoria do itinerário.")
		return
	}

	cons := BrightGrn + Bold + "✔ OK" + Reset
	if !data.ConservationOK {
		cons = BrightRed + Bold + "✖ FALHA" + Reset
	}

	cardRows := [][2]string{
		{"Booking ID", Bold + White + data.BookingID + Reset},
		{"Altura da Cadeia", fmt.Sprintf("#%d", data.ChainHeight)},
		{"Conservação Global", cons},
	}
	if data.Escrow != nil {
		cardRows = append(cardRows,
			[2]string{"Status do Escrow", StatusBadge(string(data.Escrow.Status))},
			[2]string{"Valor Total", BrightGrn + Bold + FormatMoneyCents(data.Escrow.TotalCents) + Reset},
			[2]string{"Passageiro", Dim + ShortKey(data.Escrow.PassengerPubKey) + Reset},
		)
		if data.Escrow.ResolutionNote != "" {
			cardRows = append(cardRows, [2]string{"Resolução", Cyan + data.Escrow.ResolutionNote + Reset})
		}
	} else {
		cardRows = append(cardRows, [2]string{"Status do Escrow", Dim + "Não encontrado na blockchain" + Reset})
	}
	PrintKeyValueCard("AUDITORIA DE ITINERÁRIO", Blue, cardRows)

	if len(data.Transactions) > 0 {
		txRows := make([][]string, 0, len(data.Transactions))
		for _, t := range data.Transactions {
			txRows = append(txRows, []string{
				fmt.Sprintf("#%d", t.BlockHeight),
				Bold + string(t.Tx.Type) + Reset,
				Dim + ShortKey(t.Tx.FromPubKey) + Reset,
				FormatUnix(t.Tx.TimestampUnix),
				Dim + ShortKey(t.Tx.ID) + Reset,
			})
		}
		fmt.Printf("\n %sTransações do Itinerário (%d):%s\n", Bold+White, len(data.Transactions), Reset)
		PrintTable([]string{"Bloco", "Tipo", "Autor", "Data/Hora", "Tx ID"}, txRows, []bool{true, false, false, false, false}, Blue)
	}

	if len(data.Reputations) > 0 {
		repRows := make([][]string, 0, len(data.Reputations))
		for _, r := range data.Reputations {
			nota := "-"
			if r.Score > 0 {
				nota = fmt.Sprintf("★ %d", r.Score)
			}
			repRows = append(repRows, []string{
				fmt.Sprintf("#%d", r.BlockHeight),
				string(r.Category),
				nota,
				Dim + ShortKey(r.TargetPubKey) + Reset,
				Truncate(r.Comment, 36),
			})
		}
		fmt.Printf("\n %sOcorrências / Reputação Vinculadas (%d):%s\n", Bold+White, len(data.Reputations), Reset)
		PrintTable([]string{"Bloco", "Categoria", "Nota", "Alvo", "Comentário"}, repRows, []bool{true, false, false, false, false}, Yellow)
	}
}

// RenderReputationAudit exibe a ficha de reputação portável de um usuário (card + tabela).
func RenderReputationAudit(rawJSON string) {
	var data struct {
		Summary domain.DriverReputationSummary `json:"summary"`
		Entries []blockchain.ReputationEntry   `json:"entries"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &data); err != nil {
		PrintError("PARSE", "Não foi possível interpretar dados de reputação.")
		return
	}

	PrintKeyValueCard("FICHA DE REPUTAÇÃO PORTÁVEL (ON-CHAIN)", Cyan, [][2]string{
		{"Chave Pública", Cyan + data.Summary.DriverPubKey + Reset},
		{"Nota Média", FormatRating(data.Summary.AverageRating, data.Summary.TotalRatings)},
		{"Denúncias", fmt.Sprintf("%d", data.Summary.Complaints)},
		{"Faltas (No-Show)", fmt.Sprintf("%d", data.Summary.NoShows)},
		{"Cancel. Motorista", fmt.Sprintf("%d", data.Summary.DriverCancels)},
		{"Total de Registros", fmt.Sprintf("%d", len(data.Entries))},
	})

	if len(data.Entries) == 0 {
		PrintInfo("Nenhum registro de reputação encontrado para esta chave pública.")
		return
	}

	rows := make([][]string, 0, len(data.Entries))
	for _, e := range data.Entries {
		nota := "-"
		if e.Score > 0 {
			nota = fmt.Sprintf("%s★ %d%s", BrightYel+Bold, e.Score, Reset)
		}
		comment := e.Comment
		if comment == "" {
			comment = Dim + "-" + Reset
		} else {
			comment = Truncate(comment, 34)
		}
		rows = append(rows, []string{
			fmt.Sprintf("#%d", e.BlockHeight),
			Bold + string(e.Category) + Reset,
			nota,
			Dim + Truncate(e.BookingID, 22) + Reset,
			FormatUnix(e.TimestampUnix),
			comment,
		})
	}
	PrintTable(
		[]string{"Bloco", "Categoria", "Nota", "Booking ID", "Data/Hora", "Comentário"},
		rows,
		[]bool{true, false, false, false, false, false},
		Cyan,
	)
}

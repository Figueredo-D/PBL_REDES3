package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Figueredo-D/PBL_REDES/internal/blockchain"
	"github.com/Figueredo-D/PBL_REDES/internal/cliui"
	"github.com/Figueredo-D/PBL_REDES/internal/crypto"
	"github.com/Figueredo-D/PBL_REDES/internal/domain"
	"github.com/Figueredo-D/PBL_REDES/internal/protocol"
)

type Client struct {
	address string
	conn    net.Conn
	reader  *bufio.Reader
	reqSeq  uint64
}

func NewClient(address string) (*Client, error) {
	c := &Client{address: address}
	if err := c.connect(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Client) connect() error {
	if c.conn != nil {
		_ = c.conn.Close()
	}
	conn, err := net.DialTimeout("tcp", c.address, 3*time.Second)
	if err != nil {
		return err
	}
	c.conn = conn
	c.reader = bufio.NewReader(conn)
	return nil
}

func (c *Client) roundTrip(reqBytes []byte) (*protocol.Response, error) {
	_ = c.conn.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := c.conn.Write(reqBytes); err != nil {
		return nil, err
	}
	respBytes, err := c.reader.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var resp protocol.Response
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *Client) Send(action string, wallet *crypto.Wallet, sign bool, payload interface{}) (*protocol.Response, error) {
	var payloadString string
	if payload != nil {
		b, _ := json.Marshal(payload)
		payloadString = string(b)
	}

	req := protocol.Request{
		Action: action,
		Token:  wallet.PublicKey,
		Data:   payloadString,
	}
	if sign {
		c.reqSeq++
		req.SenderPubKey = wallet.PublicKey
		req.Nonce = uint64(time.Now().UnixNano()) + c.reqSeq
		req.Timestamp = time.Now().Unix()
		if err := protocol.SignRequest(&req, wallet.PrivateKey); err != nil {
			return nil, fmt.Errorf("falha ao assinar requisição: %w", err)
		}
	}

	reqBytes, _ := json.Marshal(req)
	reqBytes = append(reqBytes, '\n')

	resp, err := c.roundTrip(reqBytes)
	if err == nil {
		return resp, nil
	}
	if cerr := c.connect(); cerr != nil {
		return nil, fmt.Errorf("servidor indisponível: %w", cerr)
	}
	return c.roundTrip(reqBytes)
}

func (c *Client) Close() {
	if c.conn != nil {
		_ = c.conn.Close()
	}
}

func resolveServerAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ""
	}
	if !strings.Contains(addr, ":") {
		return addr + ":8080"
	}
	return addr
}

func defaultNodeAddr(envKey, localFallback string) string {
	if val := strings.TrimSpace(os.Getenv(envKey)); val != "" {
		return resolveServerAddr(val)
	}
	return localFallback
}

func selectAndConnect(scanner *bufio.Scanner, initialAddr string) (*Client, string, string) {
	addrA := defaultNodeAddr("SERVER_A_ADDR", "localhost:8080")
	addrB := defaultNodeAddr("SERVER_B_ADDR", "localhost:8081")
	addrC := defaultNodeAddr("SERVER_C_ADDR", "localhost:8082")
	addrD := defaultNodeAddr("SERVER_D_ADDR", "localhost:8083")

	serverAddr := initialAddr
	nodeLabel := "REMOTO"

	for {
		if serverAddr == "" {
			cliui.RenderServerSelector(addrA, addrB, addrC, addrD)
			cliui.Prompt("Escolha o servidor (1-5) [padrão: 1]: ")

			if !scanner.Scan() {
				os.Exit(0)
			}
			switch strings.TrimSpace(scanner.Text()) {
			case "2":
				serverAddr, nodeLabel = addrB, "SERVER_B"
			case "3":
				serverAddr, nodeLabel = addrC, "SERVER_C"
			case "4":
				serverAddr, nodeLabel = addrD, "SERVER_D"
			case "5":
				cliui.Prompt("Endereço do servidor (ex.: 172.16.201.XX:8080): ")
				if !scanner.Scan() {
					os.Exit(0)
				}
				customAddr := resolveServerAddr(scanner.Text())
				if customAddr == "" {
					serverAddr, nodeLabel = addrA, "SERVER_A"
				} else {
					serverAddr, nodeLabel = customAddr, "REMOTO"
				}
			default:
				serverAddr, nodeLabel = addrA, "SERVER_A"
			}
		} else {
			switch serverAddr {
			case addrA, "localhost:8080":
				nodeLabel = "SERVER_A"
			case addrB, "localhost:8081":
				nodeLabel = "SERVER_B"
			case addrC, "localhost:8082":
				nodeLabel = "SERVER_C"
			case addrD, "localhost:8083":
				nodeLabel = "SERVER_D"
			default:
				nodeLabel = "REMOTO"
			}
		}

		client, err := NewClient(serverAddr)
		if err == nil {
			return client, serverAddr, nodeLabel
		}
		cliui.PrintError("CONEXÃO", fmt.Sprintf("Não foi possível conectar em %s: %v", serverAddr, err))
		serverAddr = ""
	}
}

func loadPassengerWallet(scanner *bufio.Scanner, currentName string) (*crypto.Wallet, string) {
	fmt.Println()
	if currentName != "" {
		cliui.Prompt(fmt.Sprintf("Nome do Passageiro (Enter para manter [%s]): ", currentName))
	} else {
		cliui.Prompt("Nome/identificador do Passageiro (carteira Ed25519): ")
	}
	if !scanner.Scan() {
		os.Exit(0)
	}
	name := strings.TrimSpace(scanner.Text())
	if name == "" {
		if currentName != "" {
			name = currentName
		} else {
			name = "passageiro_default"
		}
	}

	walletDir := strings.TrimSpace(os.Getenv("WALLET_DIR"))
	if walletDir == "" {
		walletDir = filepath.Join("data", "wallets")
	}
	safeName := strings.ReplaceAll(strings.ToLower(name), " ", "_")
	walletPath := filepath.Join(walletDir, "passenger_"+safeName+".json")

	w, err := crypto.LoadOrCreateWallet(walletPath, name, crypto.RolePassenger)
	if err != nil {
		cliui.PrintError("CARTEIRA", fmt.Sprintf("Falha ao inicializar carteira: %v", err))
		os.Exit(1)
	}
	return w, name
}

func printMainMenu(name string, wallet *crypto.Wallet, nodeLabel, serverAddr string) {
	meta := []string{
		fmt.Sprintf("%sPassageiro:%s %s%s%s  %s|%s  %sCarteira:%s %s%s%s",
			cliui.Dim, cliui.Reset, cliui.Bold+cliui.White, name, cliui.Reset,
			cliui.Dim, cliui.Reset,
			cliui.Dim, cliui.Reset, cliui.Cyan, cliui.ShortKey(wallet.PublicKey), cliui.Reset),
		fmt.Sprintf("%sEmpresa:%s    %s%s%s  %s(%s)%s",
			cliui.Dim, cliui.Reset, cliui.BrightGrn+cliui.Bold, nodeLabel, cliui.Reset,
			cliui.Dim, serverAddr, cliui.Reset),
	}

	groups := []cliui.MenuGroup{
		{
			Title: "VIAGENS & RESERVAS",
			Items: []cliui.MenuItem{
				{Key: "1", Color: cliui.BrightGrn + cliui.Bold, Label: "Buscar e Reservar Itinerários (BFS + 2PC + Escrow)"},
				{Key: "2", Color: cliui.BrightCyn + cliui.Bold, Label: "Minhas Reservas Efetuadas"},
				{Key: "3", Color: cliui.BrightYel + cliui.Bold, Label: "Cancelar Reserva (Regras 2h na Blockchain)"},
				{Key: "4", Color: cliui.BrightGrn + cliui.Bold, Label: "Concluir Viagem e Liberar Pagamento (Split Atômico)"},
			},
		},
		{
			Title: "FINANCEIRO & REPUTAÇÃO (BLOCKCHAIN)",
			Items: []cliui.MenuItem{
				{Key: "5", Color: cliui.Blue + cliui.Bold, Label: "Saldo & Recarga de Créditos (TX_MINT via Empresa)"},
				{Key: "6", Color: cliui.BrightCyn + cliui.Bold, Label: "Avaliar ou Denunciar Motorista (TX_REPUTATION)"},
				{Key: "7", Color: cliui.BrightYel + cliui.Bold, Label: "Registrar Ausência de Motorista (TX_NO_SHOW)"},
			},
		},
		{
			Title: "AUDITORIA & SESSÃO",
			Items: []cliui.MenuItem{
				{Key: "8", Color: cliui.Blue + cliui.Bold, Label: "Auditoria Independente (Conta / Itinerário / Usuário)"},
				{Key: "9", Color: cliui.White + cliui.Bold, Label: "Trocar de Servidor / Trocar Passageiro"},
				{Key: "0", Color: cliui.BrightRed + cliui.Bold, Label: "Encerrar Sessão"},
			},
		},
	}

	cliui.PrintMenuBox("PAINEL DO PASSAGEIRO", meta, groups, cliui.Cyan)
	cliui.Prompt("Escolha uma opção (0-9): ")
}

func fetchLedgerNonce(client *Client, wallet *crypto.Wallet) uint64 {
	resp, err := client.Send(protocol.ActionGetBalance, wallet, false, nil)
	if err != nil || resp.Status != "SUCCESS" {
		return 0
	}
	var data struct {
		Nonce uint64 `json:"nonce"`
	}
	_ = json.Unmarshal([]byte(resp.Data), &data)
	return data.Nonce
}

func findBooking(client *Client, wallet *crypto.Wallet, bookingID string) (*domain.Booking, error) {
	resp, err := client.Send(protocol.ActionListBookings, wallet, false, nil)
	if err != nil {
		return nil, err
	}
	if resp.Status != "SUCCESS" {
		return nil, fmt.Errorf("%s", resp.Message)
	}
	var bookings []*domain.Booking
	if err := json.Unmarshal([]byte(resp.Data), &bookings); err != nil {
		return nil, err
	}
	for _, b := range bookings {
		if b.ID == bookingID {
			return b, nil
		}
	}
	return nil, fmt.Errorf("reserva %s não encontrada nesta empresa", bookingID)
}

// resolveDriverKey descobre a chave pública do motorista a partir da reserva.
// Se a reserva tiver mais de um motorista (itinerário com várias caronas),
// pede para escolher o trecho. Se não achar, cai no prompt manual.
func resolveDriverKey(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet, bookingID string) (string, bool) {
	b, err := findBooking(client, wallet, bookingID)
	if err == nil {
		var keys, labels []string
		seen := map[string]bool{}
		for _, seg := range b.Itinerary.Segments {
			if seg.DriverToken == "" || seen[seg.DriverToken] {
				continue
			}
			seen[seg.DriverToken] = true
			keys = append(keys, seg.DriverToken)
			labels = append(labels, fmt.Sprintf("%s → %s", seg.From, seg.To))
		}
		switch len(keys) {
		case 1:
			return keys[0], true
		case 0:
			// segue para o fallback
		default:
			cliui.PrintInfo("Esta reserva tem mais de um motorista:")
			for i, l := range labels {
				fmt.Printf("  [%d] %s (%s)\n", i+1, l, cliui.ShortKey(keys[i]))
			}
			cliui.Prompt("Escolha o motorista (#): ")
			if !scanner.Scan() {
				return "", false
			}
			idx, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
			if err != nil || idx < 1 || idx > len(keys) {
				cliui.PrintError("ESCOLHA", "Opção inválida.")
				return "", false
			}
			return keys[idx-1], true
		}
	}

	cliui.PrintWarn("Não foi possível obter o motorista pela reserva; informe a chave manualmente.")
	cliui.Prompt("Chave pública do motorista: ")
	if !scanner.Scan() {
		return "", false
	}
	key := strings.TrimSpace(scanner.Text())
	return key, key != ""
}

func main() {
	scanner := bufio.NewScanner(os.Stdin)

	cliui.PrintBanner("PORTAL DO PASSAGEIRO", "Blockchain Permissionada PBFT • Carteira Ed25519", cliui.Cyan)
	wallet, passengerName := loadPassengerWallet(scanner, "")

	var initialAddr string
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		initialAddr = resolveServerAddr(os.Args[1])
	} else if env := strings.TrimSpace(os.Getenv("SERVER_HOST")); env != "" {
		initialAddr = resolveServerAddr(env)
	} else if env := strings.TrimSpace(os.Getenv("SERVER_ADDR")); env != "" {
		initialAddr = resolveServerAddr(env)
	}

	client, serverAddr, nodeLabel := selectAndConnect(scanner, initialAddr)
	defer func() {
		if client != nil {
			client.Close()
		}
	}()

	cliui.PrintSuccess(fmt.Sprintf("Conectado como %s (%s) em %s", passengerName, cliui.ShortKey(wallet.PublicKey), nodeLabel))

	for {
		printMainMenu(passengerName, wallet, nodeLabel, serverAddr)
		if !scanner.Scan() {
			return
		}

		switch strings.TrimSpace(scanner.Text()) {
		case "1":
			handleSearchAndBook(client, scanner, wallet, nodeLabel)
			cliui.WaitContinue(scanner)
		case "2":
			handleListBookings(client, wallet)
			cliui.WaitContinue(scanner)
		case "3":
			handleCancelBooking(client, scanner, wallet)
			cliui.WaitContinue(scanner)
		case "4":
			handleCompleteTrip(client, scanner, wallet)
			cliui.WaitContinue(scanner)
		case "5":
			handleBalanceAndMint(client, scanner, wallet, nodeLabel)
			cliui.WaitContinue(scanner)
		case "6":
			handleSubmitReputation(client, scanner, wallet)
			cliui.WaitContinue(scanner)
		case "7":
			handleReportDriverNoShow(client, scanner, wallet)
			cliui.WaitContinue(scanner)
		case "8":
			handleAuditMenu(client, scanner, wallet)
			cliui.WaitContinue(scanner)
		case "9":
			wallet, passengerName = loadPassengerWallet(scanner, passengerName)
			client.Close()
			client, serverAddr, nodeLabel = selectAndConnect(scanner, "")
		case "0":
			cliui.PrintInfo("Sessão do passageiro encerrada com segurança. Boa viagem!")
			fmt.Println()
			return
		default:
			cliui.PrintWarn("Opção inválida. Digite um número entre 0 e 9.")
		}
	}
}

func parseDepartureUnix(dateStr, timeStr string) int64 {
	t, err := time.ParseInLocation("2006-01-02 15:04", dateStr+" "+timeStr, time.Local)
	if err != nil {
		return time.Now().Add(4 * time.Hour).Unix()
	}
	return t.Unix()
}

func handleSearchAndBook(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet, nodeLabel string) {
	cliui.PrintSection("BUSCAR E RESERVAR ITINERÁRIOS", cliui.Green)
	cliui.Prompt("Origem: ")
	if !scanner.Scan() {
		return
	}
	origin := strings.TrimSpace(scanner.Text())

	cliui.Prompt("Destino: ")
	if !scanner.Scan() {
		return
	}
	dest := strings.TrimSpace(scanner.Text())

	cliui.Prompt("Data (AAAA-MM-DD): ")
	if !scanner.Scan() {
		return
	}
	date := strings.TrimSpace(scanner.Text())

	resp, err := client.Send(protocol.ActionSearchItinerary, wallet, false, protocol.SearchItineraryData{
		Origin: origin, Destination: dest, Date: date,
	})
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return
	}
	if resp.Status != "SUCCESS" {
		printServerResponse(resp)
		return
	}

	var itins []domain.ItineraryResult
	_ = json.Unmarshal([]byte(resp.Data), &itins)
	if len(itins) == 0 {
		cliui.PrintWarn("Nenhum itinerário encontrado para os filtros informados.")
		return
	}

	cliui.RenderItineraries(itins)

	fmt.Println()
	cliui.Prompt("Escolha o número do itinerário para reservar (Enter para cancelar): ")
	if !scanner.Scan() {
		return
	}
	idx, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
	if err != nil || idx < 1 || idx > len(itins) {
		return
	}
	chosen := itins[idx-1]

	// Monta e assina a TX_RESERVE_ESCROW para ser integrada atomicamente ao 2PC
	bookingID := fmt.Sprintf("%s_BOOK_%d", nodeLabel, time.Now().UnixNano())
	var escrowSegs []blockchain.EscrowSegment
	var totalCents int64
	for _, seg := range chosen.Segments {
		c := int64(math.Round(seg.Price * 100))
		totalCents += c
		escrowSegs = append(escrowSegs, blockchain.EscrowSegment{
			RideID:       seg.RideID,
			CompanyID:    seg.CompanyID,
			DriverPubKey: seg.DriverToken,
			From:         seg.From,
			To:           seg.To,
			AmountCents:  c,
		})
	}

	nextNonce := fetchLedgerNonce(client, wallet) + 1
	escrowTx, err := blockchain.NewSignedTransaction(wallet, blockchain.TxReserveEscrow, nextNonce, time.Now().Unix(), blockchain.ReserveEscrowPayload{
		BookingID:     bookingID,
		DepartureUnix: parseDepartureUnix(date, chosen.DepartureTime),
		TotalCents:    totalCents,
		Segments:      escrowSegs,
	})
	if err != nil {
		cliui.PrintError("ASSINATURA", fmt.Sprintf("Falha ao assinar escrow: %v", err))
		return
	}

	bookPayload := map[string]any{
		"itinerary": chosen,
		"signed_tx": escrowTx,
	}
	respBook, err := client.Send(protocol.ActionBookItinerary, wallet, true, bookPayload)
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return
	}
	printServerResponse(respBook)
}

func handleListBookings(client *Client, wallet *crypto.Wallet) []*domain.Booking {
	resp, err := client.Send(protocol.ActionListBookings, wallet, false, nil)
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return nil
	}
	var bookings []*domain.Booking
	_ = json.Unmarshal([]byte(resp.Data), &bookings)

	cliui.PrintSection(fmt.Sprintf("MINHAS RESERVAS (%d)", len(bookings)), cliui.Cyan)
	if len(bookings) == 0 {
		cliui.PrintInfo("Nenhuma reserva registrada nesta empresa.")
		return nil
	}

	rows := make([][]string, 0, len(bookings))
	for i, b := range bookings {
		route := "-"
		companies := make([]string, 0, len(b.Itinerary.Segments))
		compSet := make(map[string]bool)
		if len(b.Itinerary.Segments) > 0 {
			cities := []string{b.Itinerary.Segments[0].From}
			for _, seg := range b.Itinerary.Segments {
				cities = append(cities, seg.To)
				if !compSet[seg.CompanyID] {
					compSet[seg.CompanyID] = true
					companies = append(companies, seg.CompanyID)
				}
			}
			route = strings.Join(cities, " → ")
		}
		rows = append(rows, []string{
			cliui.BrightCyn + cliui.Bold + fmt.Sprintf("[%d]", i+1) + cliui.Reset,
			cliui.Bold + b.ID + cliui.Reset,
			cliui.StatusBadge(b.Status),
			route,
			cliui.Dim + strings.Join(companies, ", ") + cliui.Reset,
			cliui.BrightGrn + cliui.Bold + cliui.FormatMoneyFloat(b.Itinerary.TotalPrice) + cliui.Reset,
		})
	}
	cliui.PrintTable(
		[]string{"#", "Booking ID", "Status", "Rota", "Empresas", "Total"},
		rows,
		[]bool{false, false, false, false, false, true},
		cliui.Cyan,
	)
	return bookings
}

func handleCancelBooking(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet) {
	bookings := handleListBookings(client, wallet)
	if len(bookings) == 0 {
		return
	}
	fmt.Println()
	cliui.Prompt("Número (#) ou booking_id para cancelar (Enter para voltar): ")
	if !scanner.Scan() {
		return
	}
	in := strings.TrimSpace(scanner.Text())
	if in == "" {
		return
	}
	bookingID := in
	if idx, err := strconv.Atoi(in); err == nil && idx >= 1 && idx <= len(bookings) {
		bookingID = bookings[idx-1].ID
	}

	nextNonce := fetchLedgerNonce(client, wallet) + 1
	tx, err := blockchain.NewSignedTransaction(wallet, blockchain.TxCancelTrip, nextNonce, time.Now().Unix(), blockchain.CancelTripPayload{
		BookingID: bookingID,
		ActorRole: "PASSENGER",
		Reason:    "Cancelamento solicitado pelo passageiro",
	})
	if err != nil {
		cliui.PrintError("ASSINATURA", err.Error())
		return
	}
	rawTx, _ := json.Marshal(tx)

	resp, err := client.Send(protocol.ActionCancelBooking, wallet, true, protocol.CancelBookingData{
		BookingID: bookingID,
		SignedTx:  string(rawTx),
	})
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return
	}
	printServerResponse(resp)
}

func handleCompleteTrip(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet) {
	bookings := handleListBookings(client, wallet)
	if len(bookings) == 0 {
		return
	}
	fmt.Println()
	cliui.Prompt("Número (#) ou booking_id da viagem concluída (Enter para voltar): ")
	if !scanner.Scan() {
		return
	}
	in := strings.TrimSpace(scanner.Text())
	if in == "" {
		return
	}
	bookingID := in
	if idx, err := strconv.Atoi(in); err == nil && idx >= 1 && idx <= len(bookings) {
		bookingID = bookings[idx-1].ID
	}

	nextNonce := fetchLedgerNonce(client, wallet) + 1
	tx, err := blockchain.NewSignedTransaction(wallet, blockchain.TxCompleteTrip, nextNonce, time.Now().Unix(), blockchain.CompleteTripPayload{
		BookingID: bookingID,
	})
	if err != nil {
		cliui.PrintError("ASSINATURA", err.Error())
		return
	}
	resp, err := client.Send(protocol.ActionCompleteTrip, wallet, true, tx)
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return
	}
	printServerResponse(resp)
}

func handleBalanceAndMint(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet, nodeLabel string) {
	resp, err := client.Send(protocol.ActionGetBalance, wallet, false, nil)
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return
	}
	var bal struct {
		BalanceCents int64  `json:"balance_cents"`
		EscrowCents  int64  `json:"escrow_cents"`
		Nonce        uint64 `json:"nonce"`
		BlockHeight  uint64 `json:"block_height"`
	}
	_ = json.Unmarshal([]byte(resp.Data), &bal)

	cliui.PrintKeyValueCard("SALDO & RECARGA (TX_MINT)", cliui.Blue, [][2]string{
		{"Saldo Livre", cliui.BrightGrn + cliui.Bold + cliui.FormatMoneyCents(bal.BalanceCents) + cliui.Reset},
		{"Preso em Escrow", cliui.BrightCyn + cliui.FormatMoneyCents(bal.EscrowCents) + cliui.Reset},
		{"Nonce Confirmado", fmt.Sprintf("%d", bal.Nonce)},
		{"Altura Blockchain", fmt.Sprintf("#%d", bal.BlockHeight)},
	})

	fmt.Println()
	cliui.Prompt(fmt.Sprintf("Deseja solicitar recarga (R$) pela empresa %s? (Enter para voltar): ", nodeLabel))
	if !scanner.Scan() {
		return
	}
	raw := strings.TrimSpace(scanner.Text())
	if raw == "" {
		return
	}
	val, err := strconv.ParseFloat(strings.ReplaceAll(raw, ",", "."), 64)
	if err != nil || val <= 0 {
		cliui.PrintError("VALOR", "Valor inválido.")
		return
	}

	// Envia pedido assinado com a carteira do próprio passageiro;
	// o servidor da empresa (detentor da chave validadora) valida o depósito e assina a TX_MINT no PBFT.
	mintResp, err := client.Send(protocol.ActionRequestDeposit, wallet, true, protocol.MintCreditsData{
		TargetPubKey: wallet.PublicKey,
		AmountCents:  int64(math.Round(val * 100)),
		CompanyID:    nodeLabel,
		ReferenceID:  fmt.Sprintf("PIX_%d", time.Now().Unix()),
	})
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return
	}
	printServerResponse(mintResp)
}

func handleSubmitReputation(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet) {
	cliui.PrintSection("AVALIAR OU DENUNCIAR MOTORISTA (TX_REPUTATION)", cliui.Cyan)
	cliui.Prompt("ID da reserva (booking_id): ")
	if !scanner.Scan() {
		return
	}
	bookingID := strings.TrimSpace(scanner.Text())

	//trocando solicitação de chave pública do motorista para função que resolve automaticamente
	targetPub, ok := resolveDriverKey(client, scanner, wallet, bookingID)
	if !ok {
		return
	}

	cliui.Prompt("Tipo ([1] Avaliação 1-5 | [2] Denúncia): ")
	if !scanner.Scan() {
		return
	}
	cat := blockchain.RepRating
	score := 0
	if strings.TrimSpace(scanner.Text()) == "2" {
		cat = blockchain.RepComplaint
	} else {
		cliui.Prompt("Nota (1 a 5): ")
		if !scanner.Scan() {
			return
		}
		score, _ = strconv.Atoi(strings.TrimSpace(scanner.Text()))
	}

	cliui.Prompt("Comentário: ")
	if !scanner.Scan() {
		return
	}
	comment := strings.TrimSpace(scanner.Text())

	nextNonce := fetchLedgerNonce(client, wallet) + 1
	tx, err := blockchain.NewSignedTransaction(wallet, blockchain.TxReputation, nextNonce, time.Now().Unix(), blockchain.ReputationPayload{
		BookingID:    bookingID,
		TargetPubKey: targetPub,
		Category:     cat,
		Score:        score,
		Comment:      comment,
	})
	if err != nil {
		cliui.PrintError("ASSINATURA", err.Error())
		return
	}
	resp, err := client.Send(protocol.ActionSubmitReputation, wallet, true, tx)
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return
	}
	printServerResponse(resp)
}

func handleReportDriverNoShow(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet) {
	cliui.PrintSection("REGISTRAR AUSÊNCIA DE MOTORISTA (TX_NO_SHOW)", cliui.Yellow)
	cliui.Prompt("ID da reserva (booking_id): ")
	if !scanner.Scan() {
		return
	}
	bookingID := strings.TrimSpace(scanner.Text())

	//trocando solicitação de chave pública do motorista para função que resolve automaticamente
	absentPub, ok := resolveDriverKey(client, scanner, wallet, bookingID)
	if !ok {
		return
	}

	cliui.Prompt("Motivo: ")
	if !scanner.Scan() {
		return
	}
	reason := strings.TrimSpace(scanner.Text())

	nextNonce := fetchLedgerNonce(client, wallet) + 1
	tx, err := blockchain.NewSignedTransaction(wallet, blockchain.TxNoShow, nextNonce, time.Now().Unix(), blockchain.NoShowPayload{
		BookingID:    bookingID,
		AbsentRole:   "DRIVER",
		AbsentPubKey: absentPub,
		Reason:       reason,
	})
	if err != nil {
		cliui.PrintError("ASSINATURA", err.Error())
		return
	}
	resp, err := client.Send(protocol.ActionReportNoShow, wallet, true, tx)
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return
	}
	printServerResponse(resp)
}

func handleAuditMenu(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet) {
	cliui.PrintSection("AUDITORIA INDEPENDENTE DA BLOCKCHAIN", cliui.Blue)
	cliui.PrintTable(
		[]string{"Op.", "Consulta"},
		[][]string{
			{cliui.BrightGrn + cliui.Bold + "[1]" + cliui.Reset, "Auditar minha conta (saldo, escrow, extrato e conservação)"},
			{cliui.BrightCyn + cliui.Bold + "[2]" + cliui.Reset, "Auditar um itinerário específico (booking_id)"},
			{cliui.BrightYel + cliui.Bold + "[3]" + cliui.Reset, "Auditar reputação de qualquer usuário (chave pública)"},
		},
		[]bool{false, false},
		cliui.Blue,
	)
	cliui.Prompt("Opção: ")
	if !scanner.Scan() {
		return
	}
	switch strings.TrimSpace(scanner.Text()) {
	case "1":
		resp, err := client.Send(protocol.ActionAuditAccount, wallet, false, map[string]string{"pub_key": wallet.PublicKey})
		if err != nil {
			cliui.PrintError("REDE", err.Error())
			return
		}
		if resp.Status != "SUCCESS" {
			printServerResponse(resp)
			return
		}
		cliui.RenderAccountAudit(resp.Data, wallet.PublicKey)
	case "2":
		cliui.Prompt("booking_id: ")
		if scanner.Scan() {
			resp, err := client.Send(protocol.ActionAuditItinerary, wallet, false, map[string]string{"booking_id": strings.TrimSpace(scanner.Text())})
			if err != nil {
				cliui.PrintError("REDE", err.Error())
				return
			}
			if resp.Status != "SUCCESS" {
				printServerResponse(resp)
				return
			}
			cliui.RenderItineraryAudit(resp.Data)
		}
	case "3":
		cliui.Prompt("Chave pública do usuário: ")
		if scanner.Scan() {
			resp, err := client.Send(protocol.ActionAuditUser, wallet, false, map[string]string{"target_pub_key": strings.TrimSpace(scanner.Text())})
			if err != nil {
				cliui.PrintError("REDE", err.Error())
				return
			}
			if resp.Status != "SUCCESS" {
				printServerResponse(resp)
				return
			}
			cliui.RenderReputationAudit(resp.Data)
		}
	default:
		cliui.PrintWarn("Opção inválida.")
	}
}

func printServerResponse(resp *protocol.Response) {
	if resp == nil {
		return
	}
	if resp.Status == "SUCCESS" {
		cliui.PrintSuccess(resp.Message)
	} else {
		cliui.PrintError(resp.Code, resp.Message)
	}
}

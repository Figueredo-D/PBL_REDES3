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

// Send envia uma requisição TCP; se wallet != nil e sign == true, assina com Ed25519 + Nonce + Timestamp.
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

func loadDriverWallet(scanner *bufio.Scanner, currentName string) (*crypto.Wallet, string) {
	fmt.Println()
	if currentName != "" {
		cliui.Prompt(fmt.Sprintf("Nome do Motorista (Enter para manter [%s]): ", currentName))
	} else {
		cliui.Prompt("Nome/identificador do Motorista (carteira Ed25519): ")
	}
	if !scanner.Scan() {
		os.Exit(0)
	}
	name := strings.TrimSpace(scanner.Text())
	if name == "" {
		if currentName != "" {
			name = currentName
		} else {
			name = "motorista_default"
		}
	}

	walletDir := strings.TrimSpace(os.Getenv("WALLET_DIR"))
	if walletDir == "" {
		walletDir = filepath.Join("data", "wallets")
	}
	safeName := strings.ReplaceAll(strings.ToLower(name), " ", "_")
	walletPath := filepath.Join(walletDir, "driver_"+safeName+".json")

	w, err := crypto.LoadOrCreateWallet(walletPath, name, crypto.RoleDriver)
	if err != nil {
		cliui.PrintError("CARTEIRA", fmt.Sprintf("Falha ao inicializar carteira: %v", err))
		os.Exit(1)
	}
	return w, name
}

func printMainMenu(name string, wallet *crypto.Wallet, nodeLabel, serverAddr string) {
	meta := []string{
		fmt.Sprintf("%sMotorista:%s %s%s%s  %s|%s  %sCarteira:%s %s%s%s",
			cliui.Dim, cliui.Reset, cliui.Bold+cliui.White, name, cliui.Reset,
			cliui.Dim, cliui.Reset,
			cliui.Dim, cliui.Reset, cliui.Cyan, cliui.ShortKey(wallet.PublicKey), cliui.Reset),
		fmt.Sprintf("%sEmpresa:%s   %s%s%s  %s(%s)%s",
			cliui.Dim, cliui.Reset, cliui.BrightGrn+cliui.Bold, nodeLabel, cliui.Reset,
			cliui.Dim, serverAddr, cliui.Reset),
	}

	groups := []cliui.MenuGroup{
		{
			Title: "CARONAS",
			Items: []cliui.MenuItem{
				{Key: "1", Color: cliui.BrightGrn + cliui.Bold, Label: "Ofertar Nova Carona"},
				{Key: "2", Color: cliui.BrightCyn + cliui.Bold, Label: "Minhas Caronas Cadastradas"},
				{Key: "3", Color: cliui.BrightYel + cliui.Bold, Label: "Cancelar uma Carona"},
			},
		},
		{
			Title: "FINANCEIRO (BLOCKCHAIN)",
			Items: []cliui.MenuItem{
				{Key: "4", Color: cliui.BrightGrn + cliui.Bold, Label: "Consultar Saldo & Extrato On-Chain"},
				{Key: "5", Color: cliui.Blue + cliui.Bold, Label: "Resgatar Créditos (TX_BURN)"},
				{Key: "6", Color: cliui.BrightYel + cliui.Bold, Label: "Registrar Ausência de Passageiro (TX_NO_SHOW)"},
			},
		},
		{
			Title: "REPUTAÇÃO, AUDITORIA & SESSÃO",
			Items: []cliui.MenuItem{
				{Key: "7", Color: cliui.BrightCyn + cliui.Bold, Label: "Minha Reputação & Auditoria Independente"},
				{Key: "8", Color: cliui.Blue + cliui.Bold, Label: "Trocar de Servidor / Trocar Motorista"},
				{Key: "0", Color: cliui.BrightRed + cliui.Bold, Label: "Encerrar Sessão"},
			},
		},
	}

	cliui.PrintMenuBox("PAINEL DO MOTORISTA", meta, groups, cliui.Cyan)
	cliui.Prompt("Escolha uma opção (0-8): ")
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

func main() {
	scanner := bufio.NewScanner(os.Stdin)

	cliui.PrintBanner("PORTAL DO MOTORISTA", "Blockchain Permissionada PBFT • Carteira Ed25519", cliui.Cyan)
	wallet, driverName := loadDriverWallet(scanner, "")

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

	cliui.PrintSuccess(fmt.Sprintf("Conectado como %s (%s) em %s", driverName, cliui.ShortKey(wallet.PublicKey), nodeLabel))

	for {
		printMainMenu(driverName, wallet, nodeLabel, serverAddr)
		if !scanner.Scan() {
			return
		}

		switch strings.TrimSpace(scanner.Text()) {
		case "1":
			handleOfferRide(client, scanner, wallet)
			cliui.WaitContinue(scanner)
		case "2":
			handleListRides(client, wallet)
			cliui.WaitContinue(scanner)
		case "3":
			handleCancelRide(client, scanner, wallet)
			cliui.WaitContinue(scanner)
		case "4":
			handleBalanceAndAudit(client, wallet)
			cliui.WaitContinue(scanner)
		case "5":
			handleBurnCredits(client, scanner, wallet, nodeLabel)
			cliui.WaitContinue(scanner)
		case "6":
			handleReportPassengerNoShow(client, scanner, wallet)
			cliui.WaitContinue(scanner)
		case "7":
			handleReputationAndAudit(client, scanner, wallet)
			cliui.WaitContinue(scanner)
		case "8":
			wallet, driverName = loadDriverWallet(scanner, driverName)
			client.Close()
			client, serverAddr, nodeLabel = selectAndConnect(scanner, "")
		case "0":
			cliui.PrintInfo("Sessão do motorista encerrada com segurança. Até logo!")
			fmt.Println()
			return
		default:
			cliui.PrintWarn("Opção inválida. Digite um número entre 0 e 8.")
		}
	}
}

func handleOfferRide(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet) {
	cliui.PrintSection("OFERTAR NOVA CARONA", cliui.Green)
	cliui.Prompt("Cidades da rota separadas por vírgula (ex.: Salvador, Feira): ")
	if !scanner.Scan() {
		return
	}
	rawCities := strings.Split(scanner.Text(), ",")
	var route []string
	for _, c := range rawCities {
		if trimmed := strings.TrimSpace(c); trimmed != "" {
			route = append(route, trimmed)
		}
	}
	if len(route) < 2 {
		cliui.PrintError("ROTA", "Informe ao menos 2 cidades.")
		return
	}

	cliui.Prompt("Data da viagem (AAAA-MM-DD): ")
	if !scanner.Scan() {
		return
	}
	date := strings.TrimSpace(scanner.Text())

	cliui.Prompt("Horário de partida (HH:MM): ")
	if !scanner.Scan() {
		return
	}
	timeStr := strings.TrimSpace(scanner.Text())

	cliui.Prompt("Quantidade de assentos: ")
	if !scanner.Scan() {
		return
	}
	seats, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
	if err != nil || seats <= 0 {
		cliui.PrintError("ASSENTOS", "Quantidade de assentos inválida.")
		return
	}

	prices := make([]float64, len(route)-1)
	for i := 0; i < len(route)-1; i++ {
		cliui.Prompt(fmt.Sprintf("Preço do trecho %s → %s (R$): ", route[i], route[i+1]))
		if !scanner.Scan() {
			return
		}
		p, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(scanner.Text()), ",", "."), 64)
		if err != nil || p <= 0 {
			cliui.PrintError("PREÇO", "Preço inválido.")
			return
		}
		prices[i] = p
	}

	resp, err := client.Send(protocol.ActionOfferRide, wallet, true, protocol.OfferRideData{
		Route:         route,
		Date:          date,
		Time:          timeStr,
		TotalSeats:    seats,
		SegmentPrices: prices,
	})
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return
	}
	printServerResponse(resp)
}

func handleListRides(client *Client, wallet *crypto.Wallet) []*domain.Ride {
	resp, err := client.Send(protocol.ActionListRides, wallet, false, nil)
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return nil
	}
	var rides []*domain.Ride
	_ = json.Unmarshal([]byte(resp.Data), &rides)

	cliui.PrintSection(fmt.Sprintf("MINHAS CARONAS CADASTRADAS (%d)", len(rides)), cliui.Cyan)
	if len(rides) == 0 {
		cliui.PrintInfo("Nenhuma carona cadastrada nesta empresa.")
		return nil
	}

	rows := make([][]string, 0, len(rides))
	for i, r := range rides {
		segSummary := make([]string, 0, len(r.Segments))
		minAvail := r.TotalSeats
		for _, seg := range r.Segments {
			segSummary = append(segSummary, fmt.Sprintf("%s→%s (%s)", seg.From, seg.To, cliui.FormatMoneyFloat(seg.Price)))
			if seg.AvailableSeats < minAvail {
				minAvail = seg.AvailableSeats
			}
		}
		rows = append(rows, []string{
			cliui.BrightCyn + cliui.Bold + fmt.Sprintf("[%d]", i+1) + cliui.Reset,
			cliui.Bold + r.ID + cliui.Reset,
			strings.Join(r.Route, " → "),
			r.Date,
			r.Time,
			fmt.Sprintf("%d/%d", minAvail, r.TotalSeats),
			cliui.Dim + cliui.Truncate(strings.Join(segSummary, " | "), 42) + cliui.Reset,
		})
	}
	cliui.PrintTable(
		[]string{"#", "Carona ID", "Rota", "Data", "Hora", "Vagas", "Trechos / Preços"},
		rows,
		[]bool{false, false, false, false, false, true, false},
		cliui.Cyan,
	)
	return rides
}

func handleCancelRide(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet) {
	rides := handleListRides(client, wallet)
	if len(rides) == 0 {
		return
	}
	fmt.Println()
	cliui.Prompt("Número (#) ou ID da carona a cancelar (Enter para voltar): ")
	if !scanner.Scan() {
		return
	}
	in := strings.TrimSpace(scanner.Text())
	if in == "" {
		return
	}
	rideID := in
	if idx, err := strconv.Atoi(in); err == nil && idx >= 1 && idx <= len(rides) {
		rideID = rides[idx-1].ID
	}

	cliui.Prompt("Se houver reserva (booking_id) ativa afetada, informe o ID para reembolso on-chain (ou Enter para pular): ")
	var cancelTxs []string
	if scanner.Scan() {
		if bid := strings.TrimSpace(scanner.Text()); bid != "" {
			nextNonce := fetchLedgerNonce(client, wallet) + 1
			tx, err := blockchain.NewSignedTransaction(wallet, blockchain.TxCancelTrip, nextNonce, time.Now().Unix(), blockchain.CancelTripPayload{
				BookingID: bid,
				ActorRole: "DRIVER",
				Reason:    "Carona cancelada pelo motorista",
			})
			if err == nil {
				raw, _ := json.Marshal(tx)
				cancelTxs = append(cancelTxs, string(raw))
			}
		}
	}

	resp, err := client.Send(protocol.ActionCancelRide, wallet, true, protocol.CancelRideData{
		RideID:    rideID,
		CancelTxs: cancelTxs,
	})
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return
	}
	printServerResponse(resp)
}

func handleBalanceAndAudit(client *Client, wallet *crypto.Wallet) {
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
}

func handleBurnCredits(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet, nodeLabel string) {
	cliui.PrintSection("RESGATE DE CRÉDITOS (TX_BURN)", cliui.Blue)
	cliui.Prompt("Valor a resgatar em R$ (ex.: 50.00): ")
	if !scanner.Scan() {
		return
	}
	val, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(scanner.Text()), ",", "."), 64)
	if err != nil || val <= 0 {
		cliui.PrintError("VALOR", "Valor inválido.")
		return
	}
	cents := int64(math.Round(val * 100))
	nextNonce := fetchLedgerNonce(client, wallet) + 1

	tx, err := blockchain.NewSignedTransaction(wallet, blockchain.TxBurn, nextNonce, time.Now().Unix(), blockchain.BurnPayload{
		AmountCents: cents,
		CompanyID:   nodeLabel,
	})
	if err != nil {
		cliui.PrintError("ASSINATURA", err.Error())
		return
	}

	resp, err := client.Send(protocol.ActionBurnCredits, wallet, true, tx)
	if err != nil {
		cliui.PrintError("REDE", err.Error())
		return
	}
	printServerResponse(resp)
}

func handleReportPassengerNoShow(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet) {
	cliui.PrintSection("REGISTRAR AUSÊNCIA DE PASSAGEIRO (TX_NO_SHOW)", cliui.Yellow)
	cliui.Prompt("ID da reserva (booking_id): ")
	if !scanner.Scan() {
		return
	}
	bookingID := strings.TrimSpace(scanner.Text())
	if bookingID == "" {
		return
	}
	cliui.Prompt("Motivo/Observação: ")
	if !scanner.Scan() {
		return
	}
	reason := strings.TrimSpace(scanner.Text())

	nextNonce := fetchLedgerNonce(client, wallet) + 1
	tx, err := blockchain.NewSignedTransaction(wallet, blockchain.TxNoShow, nextNonce, time.Now().Unix(), blockchain.NoShowPayload{
		BookingID:  bookingID,
		AbsentRole: "PASSENGER",
		Reason:     reason,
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

func handleReputationAndAudit(client *Client, scanner *bufio.Scanner, wallet *crypto.Wallet) {
	cliui.PrintSection("REPUTAÇÃO & AUDITORIA INDEPENDENTE", cliui.Cyan)
	cliui.PrintTable(
		[]string{"Op.", "Ação"},
		[][]string{
			{cliui.BrightCyn + cliui.Bold + "[1]" + cliui.Reset, "Consultar minha reputação (portável entre empresas)"},
			{cliui.Blue + cliui.Bold + "[2]" + cliui.Reset, "Auditar um itinerário específico (booking_id)"},
		},
		[]bool{false, false},
		cliui.Cyan,
	)
	cliui.Prompt("Opção: ")
	if !scanner.Scan() {
		return
	}
	switch strings.TrimSpace(scanner.Text()) {
	case "1":
		resp, err := client.Send(protocol.ActionGetReputation, wallet, false, map[string]string{"target_pub_key": wallet.PublicKey})
		if err != nil {
			cliui.PrintError("REDE", err.Error())
			return
		}
		if resp.Status != "SUCCESS" {
			printServerResponse(resp)
			return
		}
		cliui.RenderReputationAudit(resp.Data)
	case "2":
		cliui.Prompt("Digite o booking_id: ")
		if !scanner.Scan() {
			return
		}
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

package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	appconfig "github.com/liambeeton/go-grpc-over-mtls/internal/config"
	"github.com/liambeeton/go-grpc-over-mtls/internal/money"
	"github.com/liambeeton/go-grpc-over-mtls/internal/transport"
	"github.com/liambeeton/go-grpc-over-mtls/pb/message"
	"github.com/liambeeton/go-grpc-over-mtls/pb/service"

	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	log.SetFlags(0)

	// Load config
	conf, err := appconfig.ParseClient()
	if err != nil {
		log.Fatalf("Failed to load config %v", err)
	}

	// Dial the gRPC server with the given credentials
	connectTimeout := 10 * time.Second
	connectCtx, connectCancel := context.WithTimeout(context.Background(), connectTimeout)
	conn, err := transport.DialContext(connectCtx, conf.Address(), conf)
	connectCancel()
	if err != nil {
		log.Fatalf("Unable to connect gRPC channel %v", err)
	}

	// Close the listener when containing function terminates
	defer func() {
		err = conn.Close()
		if err != nil {
			log.Printf("Unable to close gRPC channel %v", err)
		}
	}()

	// Create the gRPC client
	c := service.NewBankServiceClient(conn)
	healthClient := healthpb.NewHealthClient(conn)

	rpcTimeout := 5 * time.Second

	ctx, cancel := context.WithTimeout(context.Background(), rpcTimeout)
	healthResp, err := healthClient.Check(ctx, &healthpb.HealthCheckRequest{
		Service: service.BankService_ServiceDesc.ServiceName,
	})
	cancel()
	if err != nil {
		log.Fatalf("gRPC health check failed %v", err)
	}
	if healthResp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		log.Fatalf("gRPC server is not ready: %s", healthResp.GetStatus())
	}

	accountID := newDemoAccountID()
	statementLines := []statementLine{
		{
			description: "Opening balance",
			balance:     0,
		},
	}

	// Create account
	ctx, cancel = context.WithTimeout(context.Background(), rpcTimeout)
	createResp, err := c.CreateAccount(ctx, &message.CreateAccountRequest{AccountId: accountID})
	cancel()
	if err != nil {
		log.Fatalf("Could not create account %v", err)
	}

	// Deposit
	ctx, cancel = context.WithTimeout(context.Background(), rpcTimeout)
	depositResp, err := c.Deposit(ctx, &message.DepositRequest{AccountId: accountID, AmountCents: 10000})
	cancel()
	if err != nil {
		log.Fatalf("Could not deposit %v", err)
	}
	statementLines = append(statementLines, statementLine{
		description: "Deposit",
		amount:      money.Cents(10000),
		showAmount:  true,
		balance:     money.Cents(depositResp.GetNewBalanceCents()),
	})

	// Withdraw
	ctx, cancel = context.WithTimeout(context.Background(), rpcTimeout)
	withdrawResp, err := c.Withdraw(ctx, &message.WithdrawRequest{AccountId: accountID, AmountCents: 5000})
	cancel()
	if err != nil {
		log.Fatalf("Could not withdraw %v", err)
	}
	statementLines = append(statementLines, statementLine{
		description: "Withdrawal",
		amount:      -money.Cents(5000),
		showAmount:  true,
		balance:     money.Cents(withdrawResp.GetNewBalanceCents()),
	})

	// Get balance
	ctx, cancel = context.WithTimeout(context.Background(), rpcTimeout)
	balanceResp, err := c.GetBalance(ctx, &message.GetBalanceRequest{AccountId: accountID})
	cancel()
	if err != nil {
		log.Fatalf("Could not get balance %v", err)
	}

	printStatement(createResp.GetAccountId(), statementLines, money.Cents(balanceResp.GetBalanceCents()))
}

func formatDollars(cents int64) string {
	return fmt.Sprintf("$%.2f", money.Cents(cents).Float64())
}

func formatSignedDollars(amount money.Cents) string {
	sign := "+"
	if amount < 0 {
		sign = "-"
		amount = -amount
	}

	return fmt.Sprintf("%s%s", sign, formatDollars(int64(amount)))
}

func newDemoAccountID() string {
	return fmt.Sprintf("demo-%d", time.Now().UTC().UnixNano())
}

type statementLine struct {
	description string
	amount      money.Cents
	showAmount  bool
	balance     money.Cents
}

func printStatement(accountID string, lines []statementLine, closingBalance money.Cents) {
	const statementWidth = 54

	fmt.Println("mBank Statement")
	fmt.Printf("Generated: %s\n", time.Now().Format("2006-01-02 15:04:05 MST"))
	fmt.Printf("Account:   %s\n", accountID)
	fmt.Println("Currency:  USD")
	fmt.Println()

	fmt.Printf("%-24s %12s %14s\n", "Description", "Amount", "Balance")
	fmt.Println(strings.Repeat("-", statementWidth))

	for _, line := range lines {
		amount := ""
		if line.showAmount {
			amount = formatSignedDollars(line.amount)
		}

		fmt.Printf("%-24s %12s %14s\n", line.description, amount, formatDollars(int64(line.balance)))
	}

	fmt.Println(strings.Repeat("-", statementWidth))
	fmt.Printf("%-24s %12s %14s\n", "Closing balance", "", formatDollars(int64(closingBalance)))
}

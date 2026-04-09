package bank

import (
	"context"
	"testing"

	"github.com/liambeeton/go-grpc-over-mtls/internal/money"
	"github.com/liambeeton/go-grpc-over-mtls/pb/message"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCreateAccountRejectsDuplicateIDs(t *testing.T) {
	s := NewService()

	if _, err := s.CreateAccount(context.Background(), &message.CreateAccountRequest{AccountId: "12345"}); err != nil {
		t.Fatalf("CreateAccount() first call returned error: %v", err)
	}

	_, err := s.CreateAccount(context.Background(), &message.CreateAccountRequest{AccountId: "12345"})
	if got, want := status.Code(err), codes.AlreadyExists; got != want {
		t.Fatalf("CreateAccount() duplicate code = %v, want %v", got, want)
	}
}

func TestCreateAccountRejectsBlankIDs(t *testing.T) {
	s := NewService()

	_, err := s.CreateAccount(context.Background(), &message.CreateAccountRequest{AccountId: "  "})
	if got, want := status.Code(err), codes.InvalidArgument; got != want {
		t.Fatalf("CreateAccount() blank ID code = %v, want %v", got, want)
	}
}

func TestDepositRejectsInvalidAmount(t *testing.T) {
	s := NewService()
	s.accounts["12345"] = 0

	_, err := s.Deposit(context.Background(), &message.DepositRequest{AccountId: "12345", AmountCents: -1})
	if got, want := status.Code(err), codes.InvalidArgument; got != want {
		t.Fatalf("Deposit() invalid amount code = %v, want %v", got, want)
	}
}

func TestWithdrawRejectsInsufficientFunds(t *testing.T) {
	s := NewService()
	s.accounts["12345"] = 1000

	_, err := s.Withdraw(context.Background(), &message.WithdrawRequest{AccountId: "12345", AmountCents: 2000})
	if got, want := status.Code(err), codes.FailedPrecondition; got != want {
		t.Fatalf("Withdraw() insufficient funds code = %v, want %v", got, want)
	}
}

func TestDepositAndWithdrawUpdateBalance(t *testing.T) {
	s := NewService()
	s.accounts["12345"] = 0

	if _, err := s.Deposit(context.Background(), &message.DepositRequest{AccountId: "12345", AmountCents: 10000}); err != nil {
		t.Fatalf("Deposit() returned error: %v", err)
	}

	resp, err := s.Withdraw(context.Background(), &message.WithdrawRequest{AccountId: "12345", AmountCents: 4000})
	if err != nil {
		t.Fatalf("Withdraw() returned error: %v", err)
	}
	if got, want := resp.GetNewBalanceCents(), int64(6000); got != want {
		t.Fatalf("Withdraw() balance = %v, want %v", got, want)
	}
}

func TestDepositRejectsZeroAmount(t *testing.T) {
	s := NewService()
	s.accounts["12345"] = 0

	_, err := s.Deposit(context.Background(), &message.DepositRequest{AccountId: "12345", AmountCents: 0})
	if got, want := status.Code(err), codes.InvalidArgument; got != want {
		t.Fatalf("Deposit() zero amount code = %v, want %v", got, want)
	}
}

func TestDepositUsesCentBasedArithmetic(t *testing.T) {
	s := NewService()
	s.accounts["12345"] = 0

	if _, err := s.Deposit(context.Background(), &message.DepositRequest{AccountId: "12345", AmountCents: 10}); err != nil {
		t.Fatalf("Deposit() first call returned error: %v", err)
	}
	if _, err := s.Deposit(context.Background(), &message.DepositRequest{AccountId: "12345", AmountCents: 20}); err != nil {
		t.Fatalf("Deposit() second call returned error: %v", err)
	}

	if got, want := s.accounts["12345"], money.Cents(30); got != want {
		t.Fatalf("stored balance = %v, want %v", got, want)
	}
}

package bank

import (
	"context"
	"strings"
	"sync"

	"github.com/liambeeton/go-grpc-over-mtls/internal/money"
	"github.com/liambeeton/go-grpc-over-mtls/pb/message"
	pbservice "github.com/liambeeton/go-grpc-over-mtls/pb/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Service struct {
	pbservice.UnimplementedBankServiceServer
	mu       sync.RWMutex
	accounts map[string]money.Cents
}

func NewService() *Service {
	return &Service{accounts: make(map[string]money.Cents)}
}

func (s *Service) CreateAccount(_ context.Context, req *message.CreateAccountRequest) (*message.CreateAccountResponse, error) {
	accountID, err := validateAccountID(req.GetAccountId())
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.accounts[accountID]; exists {
		return nil, status.Error(codes.AlreadyExists, "account already exists")
	}

	s.accounts[accountID] = 0
	return &message.CreateAccountResponse{AccountId: accountID}, nil
}

func (s *Service) GetBalance(_ context.Context, req *message.GetBalanceRequest) (*message.GetBalanceResponse, error) {
	accountID, err := validateAccountID(req.GetAccountId())
	if err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	balance, exists := s.accounts[accountID]
	if !exists {
		return nil, status.Error(codes.NotFound, "Account not found")
	}

	return &message.GetBalanceResponse{
		AccountId:    accountID,
		BalanceCents: int64(balance),
	}, nil
}

func (s *Service) Deposit(_ context.Context, req *message.DepositRequest) (*message.DepositResponse, error) {
	accountID, err := validateAccountID(req.GetAccountId())
	if err != nil {
		return nil, err
	}

	amount, err := parseAmount(req.GetAmountCents())
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.accounts[accountID]; !exists {
		return nil, status.Error(codes.NotFound, "Account not found")
	}

	s.accounts[accountID] += amount
	return &message.DepositResponse{NewBalanceCents: int64(s.accounts[accountID])}, nil
}

func (s *Service) Withdraw(_ context.Context, req *message.WithdrawRequest) (*message.WithdrawResponse, error) {
	accountID, err := validateAccountID(req.GetAccountId())
	if err != nil {
		return nil, err
	}

	amount, err := parseAmount(req.GetAmountCents())
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	balance, exists := s.accounts[accountID]
	if !exists {
		return nil, status.Error(codes.NotFound, "Account not found")
	}
	if balance < amount {
		return nil, status.Error(codes.FailedPrecondition, "Insufficient funds")
	}

	s.accounts[accountID] -= amount
	return &message.WithdrawResponse{NewBalanceCents: int64(s.accounts[accountID])}, nil
}

func validateAccountID(accountID string) (string, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return "", status.Error(codes.InvalidArgument, "account_id is required")
	}

	return accountID, nil
}

func parseAmount(amountCents int64) (money.Cents, error) {
	cents, err := money.ParseCents(amountCents)
	if err != nil {
		return 0, status.Error(codes.InvalidArgument, err.Error())
	}

	return cents, nil
}

package observability

import (
	"testing"
	"time"

	"google.golang.org/grpc/codes"
)

func TestMetricsSnapshot(t *testing.T) {
	metrics := NewMetrics()

	metrics.Start("/bank.service.v1.BankService/CreateAccount")
	metrics.Finish("/bank.service.v1.BankService/CreateAccount", codes.OK, 10*time.Millisecond)

	metrics.Start("/bank.service.v1.BankService/CreateAccount")
	metrics.Finish("/bank.service.v1.BankService/CreateAccount", codes.InvalidArgument, 5*time.Millisecond)

	snapshot := metrics.Snapshot()
	method, ok := snapshot.Methods["/bank.service.v1.BankService/CreateAccount"]
	if !ok {
		t.Fatal("Snapshot() missing method metrics")
	}
	if got, want := method.Started, int64(2); got != want {
		t.Fatalf("Started = %d, want %d", got, want)
	}
	if got, want := method.Completed, int64(2); got != want {
		t.Fatalf("Completed = %d, want %d", got, want)
	}
	if got, want := method.InFlight, int64(0); got != want {
		t.Fatalf("InFlight = %d, want %d", got, want)
	}
	if got, want := method.ByCode[codes.OK.String()], int64(1); got != want {
		t.Fatalf("OK count = %d, want %d", got, want)
	}
	if got, want := method.ByCode[codes.InvalidArgument.String()], int64(1); got != want {
		t.Fatalf("InvalidArgument count = %d, want %d", got, want)
	}
	if method.TotalLatency < 15*time.Millisecond {
		t.Fatalf("TotalLatency = %v, want at least %v", method.TotalLatency, 15*time.Millisecond)
	}
}

package money

import (
	"fmt"
)

type Cents int64

const scale = 100

func ParseCents(amount int64) (Cents, error) {
	if amount <= 0 {
		return 0, fmt.Errorf("amount must be greater than zero")
	}

	return Cents(amount), nil
}

func (c Cents) Float64() float64 {
	return float64(c) / scale
}
